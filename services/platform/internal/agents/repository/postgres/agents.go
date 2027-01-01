package postgres

import (
	"context"
	"errors"
	"time"

	app "github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/dbscope"
	identity "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
	identitypg "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/repository/postgres"
	"github.com/jackc/pgx/v5"
)

type Repository struct {
	Sessions identitypg.Sessions
	Now      func() time.Time
}

func (r Repository) Check(ctx context.Context) error {
	var ready bool
	err := r.Sessions.DB.QueryRow(ctx, `SELECT row_security_active('agents') AND row_security_active('agent_drafts')
 AND row_security_active('testing_limits') AND row_security_active('testing_model_usage')
 AND 5 = (SELECT count(*) FROM pg_attribute
 WHERE attrelid='agent_drafts'::regclass AND attname IN ('speech','allow_interruption','response_timeout_seconds','max_duration_minutes','classification_context') AND NOT attisdropped)`).Scan(&ready)
	if err != nil || !ready {
		return errors.New("agents require migration 018 and active row security")
	}
	return nil
}

func (r Repository) WithOrganization(ctx context.Context, token, org string, write bool, fn func(domain.Role, app.Drafts) error) error {
	return r.Sessions.WithOrganization(ctx, token, org, write, r.Now, func(tx pgx.Tx, o identity.Organization, user string) error {
		return fn(o.Role, drafts{tx, o.ID, user})
	})
}

type drafts struct {
	tx        pgx.Tx
	org, user string
}

const selectAgents = `SELECT a.id::text,a.title,d.name,a.description,d.revision,d.speech,
 d.allow_interruption,d.response_timeout_seconds,d.max_duration_minutes,d.classification_context,d.updated_at,coalesce(author.name,'')
 FROM agents a JOIN agent_drafts d ON (d.organization_id,d.agent_id)=(a.organization_id,a.id)
 LEFT JOIN organization_members() author ON author.user_id=d.updated_by
 WHERE a.organization_id=$1`

func (d drafts) List(ctx context.Context) ([]app.Agent, error) {
	rows, err := d.tx.Query(ctx, selectAgents+" ORDER BY a.title,a.id", d.org)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[app.Agent])
}

func (d drafts) Get(ctx context.Context, id string) (app.Agent, error) {
	var a app.Agent
	err := d.tx.QueryRow(ctx, selectAgents+" AND a.id=$2", d.org, id).Scan(&a.ID, &a.Title, &a.Name, &a.Description, &a.Revision, &a.Speech,
		&a.AllowInterruption, &a.ResponseTimeoutSeconds, &a.MaxDurationMinutes, &a.ClassificationContext, &a.UpdatedAt, &a.UpdatedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, app.ErrNotFound
	}
	return a, err
}

func (d drafts) CreateWithAudit(ctx context.Context, a app.Agent) (app.Agent, error) {
	err := d.tx.QueryRow(ctx, `WITH created AS (
 INSERT INTO agents(organization_id,title,description) VALUES ($1,$2,$3) RETURNING organization_id,id
 ), logged AS (
 INSERT INTO organization_events(organization_id,actor_id,action,object_type,object_id,occurred_at,success)
 SELECT organization_id,$4,'create_agent','agent',id,now(),true FROM created
 )
 INSERT INTO agent_drafts(organization_id,agent_id,updated_by,name,speech,
 allow_interruption,response_timeout_seconds,max_duration_minutes,classification_context)
 SELECT organization_id,id,$4,$5,$6,COALESCE($7,true),COALESCE($8,15),COALESCE($9,5),COALESCE($10,'')
 FROM created RETURNING agent_id::text,revision,allow_interruption,response_timeout_seconds,max_duration_minutes,classification_context,updated_at,coalesce((SELECT name FROM users WHERE id=updated_by),'')`, d.org, a.Title, a.Description, d.user, a.Name, a.Speech,
		a.AllowInterruption, a.ResponseTimeoutSeconds, a.MaxDurationMinutes, a.ClassificationContext).Scan(&a.ID, &a.Revision,
		&a.AllowInterruption, &a.ResponseTimeoutSeconds, &a.MaxDurationMinutes, &a.ClassificationContext, &a.UpdatedAt, &a.UpdatedBy)
	return a, err
}

func (d drafts) Update(ctx context.Context, a app.Agent) (app.Agent, error) {
	err := d.tx.QueryRow(ctx, `UPDATE agent_drafts SET name=$3,speech=COALESCE($6,speech),
 allow_interruption=COALESCE($7,allow_interruption),response_timeout_seconds=COALESCE($8,response_timeout_seconds),
 max_duration_minutes=COALESCE($9,max_duration_minutes),classification_context=COALESCE($10,classification_context),
 updated_by=$4,updated_at=clock_timestamp(),revision=revision+1
 WHERE organization_id=$1 AND agent_id=$2 AND revision=$5 RETURNING revision,speech,
 allow_interruption,response_timeout_seconds,max_duration_minutes,classification_context,updated_at,coalesce((SELECT name FROM users WHERE id=updated_by),'')`,
		d.org, a.ID, a.Name, d.user, a.Revision, a.Speech,
		a.AllowInterruption, a.ResponseTimeoutSeconds, a.MaxDurationMinutes, a.ClassificationContext).Scan(&a.Revision, &a.Speech,
		&a.AllowInterruption, &a.ResponseTimeoutSeconds, &a.MaxDurationMinutes, &a.ClassificationContext, &a.UpdatedAt, &a.UpdatedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		if _, err = d.Get(ctx, a.ID); err != nil {
			return a, err
		}
		return a, app.ErrConflict
	}
	if err != nil {
		return a, err
	}
	_, err = d.tx.Exec(ctx, "UPDATE agents SET title=$3,description=$4 WHERE organization_id=$1 AND id=$2", d.org, a.ID, a.Title, a.Description)
	return a, err
}

// WithOrganization holds the organization row lock until the reservation commits.
func (d drafts) ReservePreview(ctx context.Context, model, unit string, quantity int) (string, error) {
	var id string
	err := d.tx.QueryRow(ctx, `INSERT INTO testing_model_usage(organization_id,purpose,model,unit,quantity,reserved_until)
 SELECT $1,'voice_preview',$2,$3,$4,clock_timestamp()+interval '1 minute'
 WHERE NOT EXISTS (
 SELECT FROM testing_limits l WHERE l.organization_id=$1 AND l.unit=$3
 AND l.max_units < $4::integer + (SELECT COALESCE(sum(quantity),0) FROM testing_model_usage
 WHERE organization_id=$1 AND unit=$3 AND (reserved_until IS NULL OR reserved_until>clock_timestamp())))
 RETURNING id::text`, d.org, model, unit, quantity).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", app.ErrLimit
	}
	return id, err
}

func (r Repository) FinishPreview(ctx context.Context, org, id string, used bool) error {
	return dbscope.Organization(ctx, r.Sessions.DB, org, func(tx pgx.Tx) error {
		query := "DELETE FROM testing_model_usage"
		if used {
			query = "UPDATE testing_model_usage SET reserved_until=NULL"
		}
		result, err := tx.Exec(ctx, query+" WHERE organization_id=$1 AND id=$2 AND reserved_until IS NOT NULL", org, id)
		if err == nil && result.RowsAffected() != 1 {
			return errors.New("missing preview reservation")
		}
		return err
	})
}
