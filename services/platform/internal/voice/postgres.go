package voice

import (
	"context"
	"errors"

	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/dbscope"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type postgres struct{ db *pgxpool.Pool }

func (p postgres) update(ctx context.Context, k lookup, change func(*record) error) error {
	err := dbscope.Organization(ctx, p.db, k.org, func(tx pgx.Tx) error {
		const query = `
            SELECT call_id, scenario_version, expires_at, revoked,
                   coalesce(session_id,''), coalesce(owner_id,''), coalesce(pinned_version,''),
                   coalesce(intent,''), coalesce(reason,''), coalesce(model_failed,false),
                   coalesce(dialogue_outcome,''), coalesce(terminal_node,'')
            FROM voice_calls WHERE organization_id=$1 AND `
		var row pgx.Row
		if k.session == "" {
			row = tx.QueryRow(ctx, query+"admission=$2 FOR UPDATE", k.org, k.admission)
		} else {
			row = tx.QueryRow(ctx, query+"session_id=$2 FOR UPDATE", k.org, k.session)
		}
		var c record
		err := row.Scan(&c.callID, &c.version, &c.expires, &c.revoked,
			&c.session, &c.owner, &c.pinned,
			&c.outcome.intent, &c.outcome.reason, &c.outcome.modelFailed,
			&c.outcome.dialogueOutcome, &c.outcome.terminalNode)
		if errors.Is(err, pgx.ErrNoRows) {
			return denied
		}
		if err != nil {
			return err
		}

		// Load the pinned graph for Open and the first terminal-node check.
		if k.loadScenario && c.outcome.reason == "" {
			err := tx.QueryRow(ctx, `
                SELECT coalesce(v.graph,''), c.scenario_variables
                FROM voice_calls c LEFT JOIN voice_scenario_versions v
                  ON (v.organization_id, v.version) = (c.organization_id, c.graph_version)
                WHERE c.organization_id=$1 AND c.call_id=$2`, k.org, c.callID).Scan(&c.graph, &c.variables)
			if err != nil {
				return err
			}
		}

		// A separate statement after acquiring the lock observes the previous
		// transaction's commit. The primary key supports both replay and gap checks.
		if k.sequence > 0 {
			err := tx.QueryRow(ctx, `
                SELECT sequence, speaker, body FROM voice_turns
                WHERE organization_id=$1 AND session_id=$2 AND sequence <= $3
                ORDER BY sequence DESC LIMIT 1`, k.org, k.session, k.sequence).Scan(&c.sequence, &c.turn.speaker, &c.turn.text)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		before := c
		if err := change(&c); err != nil {
			return err
		}
		switch {
		case c.session != before.session:
			_, err = tx.Exec(ctx, `
                UPDATE voice_calls SET session_id=$3, owner_id=$4,
                    pinned_version=$5, opened_at=clock_timestamp()
                WHERE organization_id=$1 AND call_id=$2`,
				k.org, c.callID, c.session, c.owner, c.pinned)
		case c.sequence != before.sequence:
			_, err = tx.Exec(ctx, `
                INSERT INTO voice_turns (organization_id,session_id,sequence,speaker,body)
                VALUES ($1,$2,$3,$4,$5)`, k.org, c.session, c.sequence, c.turn.speaker, c.turn.text)
		case c.outcome != before.outcome:
			_, err = tx.Exec(ctx, `
                UPDATE voice_calls SET finished_at=clock_timestamp(), intent=$3,
                    reason=$4, model_failed=$5,
                    dialogue_outcome=nullif($6,''), terminal_node=nullif($7,'')
                WHERE organization_id=$1 AND session_id=$2`,
				k.org, c.session, c.outcome.intent, c.outcome.reason, c.outcome.modelFailed,
				c.outcome.dialogueOutcome, c.outcome.terminalNode)
		}
		return err
	})
	if err != nil && status.Code(err) == codes.Unknown {
		// Never forward SQL errors or parameter values to the gateway.
		return status.Error(codes.Unavailable, "voice storage unavailable")
	}
	return err
}
