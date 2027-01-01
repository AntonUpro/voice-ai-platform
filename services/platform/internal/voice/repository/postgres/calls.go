package postgres

import (
	"context"
	"errors"

	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/dbscope"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/voice/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/voice/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct{ db *pgxpool.Pool }

func New(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

func (p *Repository) Update(ctx context.Context, k application.Lookup, change func(*domain.Call) error) error {
	err := dbscope.Organization(ctx, p.db, k.Organization, func(tx pgx.Tx) error {
		const query = `
            SELECT call_id, scenario_version, expires_at, revoked,
                   coalesce(session_id,''), coalesce(owner_id,''), coalesce(pinned_version,''),
                   coalesce(intent,''), coalesce(reason,''), coalesce(model_failed,false),
                   coalesce(dialogue_outcome,''), coalesce(terminal_node,'')
            FROM voice_calls WHERE organization_id=$1 AND `
		var row pgx.Row
		if k.Session == "" {
			// Serialize Open with deletion. Already opened sessions can still finish.
			row = tx.QueryRow(ctx, query+`admission=$2 AND EXISTS (
                SELECT FROM organizations WHERE id=$1 AND status='active' FOR SHARE
            ) FOR UPDATE`, k.Organization, k.Admission)
		} else {
			row = tx.QueryRow(ctx, query+"session_id=$2 FOR UPDATE", k.Organization, k.Session)
		}
		var c domain.Call
		err := row.Scan(&c.CallID, &c.Version, &c.Expires, &c.Revoked,
			&c.Session, &c.Owner, &c.Pinned,
			&c.Outcome.Intent, &c.Outcome.Reason, &c.Outcome.ModelFailed,
			&c.Outcome.DialogueOutcome, &c.Outcome.TerminalNode)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrDenied
		}
		if err != nil {
			return err
		}

		// Load the pinned graph for Open and the first terminal-node check.
		if k.LoadScenario && c.Outcome.Reason == "" {
			err := tx.QueryRow(ctx, `
                SELECT coalesce(v.graph,''), c.scenario_variables
                FROM voice_calls c LEFT JOIN voice_scenario_versions v
                  ON (v.organization_id, v.version) = (c.organization_id, c.graph_version)
                WHERE c.organization_id=$1 AND c.call_id=$2`, k.Organization, c.CallID).Scan(&c.Graph, &c.Variables)
			if err != nil {
				return err
			}
		}

		// A separate statement after acquiring the lock observes the previous
		// transaction's commit. The primary key supports both replay and gap checks.
		if k.Sequence > 0 {
			err := tx.QueryRow(ctx, `
                SELECT sequence, speaker, body FROM voice_turns
                WHERE organization_id=$1 AND session_id=$2 AND sequence <= $3
                ORDER BY sequence DESC LIMIT 1`, k.Organization, k.Session, k.Sequence).Scan(&c.Sequence, &c.Turn.Speaker, &c.Turn.Text)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		before := c
		if err := change(&c); err != nil {
			return err
		}
		switch {
		case c.Session != before.Session:
			_, err = tx.Exec(ctx, `
                UPDATE voice_calls SET session_id=$3, owner_id=$4,
                    pinned_version=$5, opened_at=clock_timestamp()
                WHERE organization_id=$1 AND call_id=$2`,
				k.Organization, c.CallID, c.Session, c.Owner, c.Pinned)
		case c.Sequence != before.Sequence:
			_, err = tx.Exec(ctx, `
                INSERT INTO voice_turns (organization_id,session_id,sequence,speaker,body)
                VALUES ($1,$2,$3,$4,$5)`, k.Organization, c.Session, c.Sequence, c.Turn.Speaker, c.Turn.Text)
		case c.Outcome != before.Outcome:
			var code, name *string
			if c.Result != nil {
				code, name = &c.Result.Code, &c.Result.Name
			}
			_, err = tx.Exec(ctx, `
                UPDATE voice_calls SET finished_at=clock_timestamp(), intent=$3,
                    reason=$4, model_failed=$5,
                    dialogue_outcome=nullif($6,''), terminal_node=nullif($7,''),
                    result_code=$8, result_name=$9
                WHERE organization_id=$1 AND session_id=$2`,
				k.Organization, c.Session, c.Outcome.Intent, c.Outcome.Reason, c.Outcome.ModelFailed,
				c.Outcome.DialogueOutcome, c.Outcome.TerminalNode, code, name)
		}
		return err
	})
	switch err {
	case nil, domain.ErrDenied, domain.ErrInvalid, domain.ErrConflict, domain.ErrClosed, domain.ErrOutOfOrder:
		return err
	default:
		return application.ErrUnavailable
	}
}
