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
	err := r.Sessions.DB.QueryRow(ctx, `SELECT EXISTS (SELECT FROM pg_attribute WHERE attrelid='scenarios'::regclass AND attname='archived' AND NOT attisdropped) AND row_security_active('scenario_links') AND row_security_active('scenarios') AND row_security_active('scenario_drafts') AND row_security_active('scenario_versions') AND row_security_active('simulations') AND to_regprocedure('next_expired_simulation(timestamptz)') IS NOT NULL AND (SELECT count(*) FROM pg_attribute WHERE attrelid='scenario_drafts'::regclass AND attname IN ('variables','source','editor'))=3`).Scan(&ready)
	if err != nil || !ready {
		return errors.New("scenarios require migration 028 and active row security")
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
 INSERT INTO scenarios(organization_id,title,template_id) SELECT $1,$2,$3
 WHERE (SELECT count(*) FROM scenarios WHERE organization_id=$1)<testing_limit($1,'scenario') RETURNING organization_id,id
 ), logged AS (
 INSERT INTO organization_events(organization_id,actor_id,action,object_type,object_id,occurred_at,success)
 SELECT organization_id,$4,'create_scenario','scenario',id,now(),true FROM created
 )
 INSERT INTO scenario_drafts(organization_id,scenario_id,updated_by,graph,editor,source,variables)
 SELECT organization_id,id,$4,$5,$6,$7,$8 FROM created RETURNING scenario_id::text,revision,updated_at,coalesce((SELECT name FROM users WHERE id=updated_by),''),`+mode,
		d.org, a.Title, a.TemplateID, d.user, a.Graph, a.Editor, a.Source, a.Variables).Scan(&a.ID, &a.Revision, &a.UpdatedAt, &a.UpdatedBy, &a.Mode)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, app.ErrScenarioLimit
	}
	return a, err
}

const mode = `coalesce(graph->>'mode','scripted')`

const agentCount = `(SELECT count(*) FROM scenario_links l JOIN agents a ON (a.organization_id,a.id)=(l.organization_id,l.agent_id)
 WHERE (l.organization_id,l.scenario_id)=(s.organization_id,s.id) AND NOT a.archived)`

const selectScenarios = ` FROM scenarios s JOIN scenario_drafts d
 ON (s.organization_id,s.id)=(d.organization_id,d.scenario_id)
 WHERE s.organization_id=$1`

const publishedVersion = `coalesce(s.published_number,0),(SELECT v.configuration || jsonb_build_object('Number',v.number,'GraphID',v.graph_id,'Comment',v.comment,'PublishedAt',v.published_at,'Author',v.author_name)
 FROM scenario_versions v WHERE (v.organization_id,v.scenario_id,v.number)=(s.organization_id,s.id,s.published_number))`

func (d drafts) List(ctx context.Context, archived bool) ([]app.Summary, error) {
	rows, err := d.tx.Query(ctx, `SELECT s.id::text,s.title,s.template_id,coalesce(d.graph->>'mode','scripted'),d.revision,coalesce(s.published_number,0),s.archived,
 EXISTS (SELECT FROM scenario_versions v
 WHERE (v.organization_id,v.scenario_id,v.number)=(s.organization_id,s.id,s.published_number)
 AND (d.source IS NOT NULL OR d.graph IS DISTINCT FROM v.configuration->'Graph'
 OR d.variables IS DISTINCT FROM v.configuration->'Variables')),`+agentCount+selectScenarios+" AND s.archived=$2 ORDER BY s.title,s.id", d.org, archived)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[app.Summary])
}

func (d drafts) Get(ctx context.Context, id string) (app.Draft, error) {
	var a app.Draft
	err := d.tx.QueryRow(ctx, `SELECT s.id::text,s.title,s.template_id,d.revision,d.updated_at,coalesce((SELECT name FROM organization_members() WHERE user_id=d.updated_by),''),d.graph,d.editor,d.source,d.variables,coalesce(d.graph->>'mode','scripted'),`+publishedVersion+",s.archived,"+agentCount+selectScenarios+" AND s.id=$2", d.org, id).
		Scan(&a.ID, &a.Title, &a.TemplateID, &a.Revision, &a.UpdatedAt, &a.UpdatedBy, &a.Graph, &a.Editor, &a.Source, &a.Variables, &a.Mode, &a.Version, &a.Published, &a.Archived, &a.AgentCount)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, app.ErrNotFound
	}
	a.OrganizationName = d.orgName
	return a, err
}

func (d drafts) Update(ctx context.Context, a app.Draft) (app.Draft, error) {
	err := d.tx.QueryRow(ctx, `WITH saved AS (
 UPDATE scenario_drafts SET graph=$3,variables=$7,editor=$8,source=$9,revision=revision+1,updated_at=clock_timestamp(),updated_by=$4
 WHERE organization_id=$1 AND scenario_id=$2 AND revision=$5 RETURNING revision,graph,updated_at,updated_by
 )
 UPDATE scenarios SET title=$6 FROM saved WHERE organization_id=$1 AND id=$2 RETURNING saved.revision,saved.updated_at,coalesce((SELECT name FROM users WHERE id=saved.updated_by),''),coalesce(saved.graph->>'mode','scripted')`,
		d.org, a.ID, a.Graph, d.user, a.Revision, a.Title, a.Variables, a.Editor, a.Source).Scan(&a.Revision, &a.UpdatedAt, &a.UpdatedBy, &a.Mode)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, app.ErrConflict
	}
	return a, err
}

// PublishWithAudit writes the version, the graph the voice path reads, the
// current publication and the audit event in one statement.
func (d drafts) PublishWithAudit(ctx context.Context, a app.Draft, c app.Configuration, comment string) (app.Draft, error) {
	_, err := d.tx.Exec(ctx, `WITH next AS (
 SELECT organization_id,id,coalesce(published_number,0)+1 AS number,'scenario-'||id||'-v'||(coalesce(published_number,0)+1) AS graph_id
 FROM scenarios WHERE organization_id=$1 AND id=$2
 ), graph AS (
 INSERT INTO voice_scenario_versions(organization_id,version,graph) SELECT organization_id,graph_id,$7::text FROM next
 ), released AS (
 INSERT INTO scenario_versions(organization_id,scenario_id,number,revision,graph_id,configuration,author_id,author_name,comment)
 SELECT organization_id,id,number,$3,graph_id,$4,$5,(SELECT name FROM users WHERE id=$5),$6 FROM next
 RETURNING organization_id,scenario_id,number,published_at,author_id
 ), logged AS (
 INSERT INTO organization_events(organization_id,actor_id,action,object_type,object_id,object_version,occurred_at,success)
 SELECT organization_id,author_id,'publish_scenario','scenario',scenario_id,number,published_at,true FROM released
 )
 UPDATE scenarios s SET published_number=r.number FROM released r
 WHERE s.organization_id=$1 AND s.id=$2`, d.org, a.ID, a.Revision, c, d.user, comment, string(c.Graph))
	if err != nil {
		return a, err
	}
	return d.Get(ctx, a.ID)
}

func (d drafts) AgentName(ctx context.Context, id string) (string, error) {
	var name string
	err := d.tx.QueryRow(ctx, `SELECT d.name FROM agent_drafts d JOIN agents a ON (a.organization_id,a.id)=(d.organization_id,d.agent_id) WHERE a.organization_id=$1 AND a.id=$2 AND NOT a.archived`, d.org, id).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", app.ErrNotFound
	}
	return name, err
}

func (d drafts) Version(ctx context.Context, id string, number int32) (app.Version, error) {
	var v app.Version
	err := d.tx.QueryRow(ctx, `SELECT number,configuration,author_name,published_at,comment,graph_id
 FROM scenario_versions WHERE organization_id=$1 AND scenario_id=$2 AND number=$3`, d.org, id, number).
		Scan(&v.Number, &v.Configuration, &v.Author, &v.PublishedAt, &v.Comment, &v.GraphID)
	if errors.Is(err, pgx.ErrNoRows) {
		return v, app.ErrNotFound
	}
	return v, err
}

func (d drafts) RestoreWithAudit(ctx context.Context, draft app.Draft, number int32) (app.Draft, error) {
	saved, err := d.Update(ctx, draft)
	if err != nil {
		return saved, err
	}
	_, err = d.tx.Exec(ctx, `INSERT INTO organization_events(organization_id,actor_id,action,object_type,object_id,object_version,occurred_at,success)
 VALUES ($1,$2,'restore_scenario_version','scenario',$3,$4,clock_timestamp(),true)`, d.org, d.user, draft.ID, number)
	return saved, err
}

func (d drafts) SetArchivedWithAudit(ctx context.Context, id string, archived bool) error {
	action := "unarchive_scenario"
	if archived {
		action = "archive_scenario"
	}
	_, err := d.tx.Exec(ctx, `WITH changed AS (
 UPDATE scenarios SET archived=$3 WHERE organization_id=$1 AND id=$2 AND published_number IS NOT NULL AND archived<>$3
 RETURNING organization_id,id,published_number)
 INSERT INTO organization_events(organization_id,actor_id,action,object_type,object_id,object_version,occurred_at,success)
 SELECT organization_id,$4,$5,'scenario',id,published_number,clock_timestamp(),true FROM changed`, d.org, id, archived, d.user, action)
	return err
}

func (d drafts) DeleteWithAudit(ctx context.Context, id string) error {
	_, err := d.tx.Exec(ctx, `WITH removed AS (
 DELETE FROM scenarios WHERE organization_id=$1 AND id=$2 AND published_number IS NULL RETURNING organization_id,id)
 INSERT INTO organization_events(organization_id,actor_id,action,object_type,object_id,occurred_at,success)
 SELECT organization_id,$3,'delete_scenario','scenario',id,clock_timestamp(),true FROM removed`, d.org, id, d.user)
	return err
}

// ListPublished reads only the current release, without joining drafts.
func (d drafts) ListPublished(ctx context.Context) ([]app.Summary, error) {
	rows, err := d.tx.Query(ctx, `SELECT s.id::text AS id,s.title,v.configuration->>'Mode' AS mode,s.published_number AS version
 FROM scenarios s JOIN scenario_versions v
 ON (v.organization_id,v.scenario_id,v.number)=(s.organization_id,s.id,s.published_number)
 WHERE s.organization_id=$1 AND NOT s.archived ORDER BY s.title,s.id`, d.org)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByNameLax[app.Summary])
}
