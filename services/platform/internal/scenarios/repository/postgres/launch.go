package postgres

import (
	"context"
	"errors"

	app "github.com/AntonUpro/voice-ai-platform/services/platform/internal/scenarios/application"
	"github.com/jackc/pgx/v5"
)

func (d drafts) LaunchOptions(ctx context.Context, agent, scenario string, currentOnly bool) ([]app.LaunchOption, error) {
	rows, err := d.tx.Query(ctx, `SELECT a.id::text,s.id::text,a.title,s.title,
 coalesce(a.published_number,0),coalesce(s.published_number,0),l.is_default
 FROM scenario_links l
 JOIN agents a ON (a.organization_id,a.id)=(l.organization_id,l.agent_id)
 JOIN scenarios s ON (s.organization_id,s.id)=(l.organization_id,l.scenario_id)
 WHERE l.organization_id=$1 AND NOT a.archived AND NOT s.archived
 AND ($2::uuid IS NULL OR a.id=$2) AND ($3::uuid IS NULL OR s.id=$3)
 AND (NOT $4 OR (a.published_number IS NOT NULL AND s.published_number IS NOT NULL))
 ORDER BY l.is_default DESC,a.title,s.title,a.id,s.id`, d.org, nullableID(agent), nullableID(scenario), currentOnly)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[app.LaunchOption])
}

// Resolve the link, publication pointers and requested settings in one MVCC
// snapshot, even when someone saves, archives or disconnects concurrently.
func (d drafts) LoadLaunch(ctx context.Context, q app.Selection, currentOnly bool) (app.LaunchSnapshot, error) {
	var out app.LaunchSnapshot
	var draft app.Draft
	err := d.tx.QueryRow(ctx, `SELECT
 coalesce(av.configuration,jsonb_build_object('Name',ad.name,'Speech',ad.speech,
 'AllowInterruption',ad.allow_interruption,'ResponseTimeoutSeconds',ad.response_timeout_seconds,
 'MaxDurationMinutes',ad.max_duration_minutes,'ClassificationContext',ad.classification_context)),
 coalesce(ad.revision,0),coalesce(sv.configuration,'{}'),coalesce(sv.graph_id,''),
 coalesce(sd.revision,0),sd.graph,sd.variables,sd.source
 FROM scenarios s
 LEFT JOIN scenario_links l ON (l.organization_id,l.scenario_id,l.agent_id)=(s.organization_id,s.id,$2::uuid)
 LEFT JOIN agents a ON (a.organization_id,a.id)=(l.organization_id,l.agent_id) AND NOT a.archived
 LEFT JOIN agent_versions av ON (av.organization_id,av.agent_id,av.number)=(a.organization_id,a.id,$4)
 LEFT JOIN agent_drafts ad ON (ad.organization_id,ad.agent_id)=(a.organization_id,a.id) AND $4=0
 LEFT JOIN scenario_versions sv ON (sv.organization_id,sv.scenario_id,sv.number)=(s.organization_id,s.id,$5)
 LEFT JOIN scenario_drafts sd ON (sd.organization_id,sd.scenario_id)=(s.organization_id,s.id) AND $5=0
 WHERE s.organization_id=$1 AND s.id=$3 AND NOT s.archived
 AND ($2 IS NULL OR av.number IS NOT NULL OR ad.revision IS NOT NULL)
 AND (sv.number IS NOT NULL OR sd.revision IS NOT NULL)
 AND (NOT $6 OR (($2 IS NULL OR a.published_number=$4) AND s.published_number=$5))`,
		d.org, nullableID(q.AgentID), q.ScenarioID, q.AgentVersion, q.ScenarioVersion, currentOnly).
		Scan(&out.Agent, &out.AgentRevision, &out.Scenario, &out.GraphID, &out.ScenarioRevision, &draft.Graph, &draft.Variables, &draft.Source)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, app.ErrNotFound
	}
	if err != nil {
		return out, err
	}
	out.OrganizationName = d.orgName
	if q.ScenarioVersion == 0 {
		config, ok := draft.Configuration()
		if !ok {
			return out, app.Incompatibility("Исправьте ошибки в черновике сценария")
		}
		out.Scenario = config
	}
	return out, nil
}
