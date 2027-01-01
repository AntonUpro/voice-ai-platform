package postgres

import (
	"context"
	"errors"
	"time"

	identity "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
	identitypg "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/repository/postgres"
	app "github.com/AntonUpro/voice-ai-platform/services/platform/internal/scenarios/application"
	"github.com/jackc/pgx/v5"
)

type Repository struct {
	Sessions identitypg.Sessions
	Now      func() time.Time
}

func (r Repository) Check(ctx context.Context) error {
	var ready bool
	err := r.Sessions.DB.QueryRow(ctx, `SELECT row_security_active('scenarios') AND row_security_active('scenario_drafts') AND EXISTS (SELECT FROM pg_attribute WHERE attrelid='scenario_drafts'::regclass AND attname='variables')`).Scan(&ready)
	if err != nil || !ready {
		return errors.New("scenarios require migration 020 and active row security")
	}
	return nil
}

func (r Repository) WithOrganization(ctx context.Context, token, org string, write bool, fn func(domain.Role, app.Drafts) error) error {
	return r.Sessions.WithOrganization(ctx, token, org, write, r.Now, func(tx pgx.Tx, o identity.Organization, user string) error {
		return fn(o.Role, drafts{tx, o.ID, user, o.Name})
	})
}

type drafts struct {
	tx                 pgx.Tx
	org, user, orgName string
}

func (d drafts) CreateWithAudit(ctx context.Context, a app.Draft) (app.Draft, error) {
	err := d.tx.QueryRow(ctx, `WITH created AS (
 INSERT INTO scenarios(organization_id,title,template_id) VALUES ($1,$2,$3) RETURNING organization_id,id
 ), logged AS (
 INSERT INTO organization_events(organization_id,actor_id,action,object_type,object_id,occurred_at,success)
 SELECT organization_id,$4,'create_scenario','scenario',id,now(),true FROM created
 )
 INSERT INTO scenario_drafts(organization_id,scenario_id,updated_by,graph)
 SELECT organization_id,id,$4,$5 FROM created RETURNING scenario_id::text,revision`, d.org, a.Title, a.TemplateID, d.user, a.Graph).Scan(&a.ID, &a.Revision)
	return a, err
}

const selectScenarios = ` FROM scenarios s JOIN scenario_drafts d
 ON (s.organization_id,s.id)=(d.organization_id,d.scenario_id)
 WHERE s.organization_id=$1`

func (d drafts) List(ctx context.Context) ([]app.Summary, error) {
	rows, err := d.tx.Query(ctx, `SELECT s.id::text,s.title,s.template_id,d.graph->>'mode',d.revision`+selectScenarios+" ORDER BY s.title,s.id", d.org)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[app.Summary])
}

func (d drafts) Get(ctx context.Context, id string) (app.Draft, error) {
	var a app.Draft
	err := d.tx.QueryRow(ctx, `SELECT s.id::text,s.title,s.template_id,d.revision,d.graph,d.variables`+selectScenarios+" AND s.id=$2", d.org, id).Scan(&a.ID, &a.Title, &a.TemplateID, &a.Revision, &a.Graph, &a.Variables)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, app.ErrNotFound
	}
	if err == nil && !a.Graph.HasOrderFields() {
		return a, errors.New("missing order template fields")
	}
	a.OrganizationName = d.orgName
	a.Mode = a.Graph.Mode
	return a, err
}

func (d drafts) Update(ctx context.Context, a app.Draft) (app.Draft, error) {
	err := d.tx.QueryRow(ctx, `WITH saved AS (
 UPDATE scenario_drafts SET graph=$3,variables=$7,revision=revision+1,updated_at=clock_timestamp(),updated_by=$4
 WHERE organization_id=$1 AND scenario_id=$2 AND revision=$5 RETURNING revision
 )
 UPDATE scenarios SET title=$6 FROM saved WHERE organization_id=$1 AND id=$2 RETURNING saved.revision`,
		d.org, a.ID, a.Graph, d.user, a.Revision, a.Title, a.Variables).Scan(&a.Revision)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, app.ErrConflict
	}
	return a, err
}

func (d drafts) AgentName(ctx context.Context, id string) (string, error) {
	var name string
	err := d.tx.QueryRow(ctx, `SELECT name FROM agent_drafts WHERE organization_id=$1 AND agent_id=$2`, d.org, id).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", app.ErrNotFound
	}
	return name, err
}
