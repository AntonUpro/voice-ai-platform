package postgres

import (
	"context"

	app "github.com/AntonUpro/voice-ai-platform/services/platform/internal/scenarios/application"
	"github.com/jackc/pgx/v5"
)

// A single side selects candidates. Both IDs select the exact pair under
// the organization write lock acquired by WithOrganization.
func (d drafts) Pairs(ctx context.Context, agent, scenario string) ([]app.Link, error) {
	rows, err := d.tx.Query(ctx, `SELECT a.id::text,s.id::text,a.title,s.title,l.agent_id IS NOT NULL,coalesce(l.is_default,false),
 ad.speech,CASE WHEN sd.source IS NOT NULL THEN '' ELSE coalesce(sd.graph->>'mode','scripted') END
 FROM agents a JOIN agent_drafts ad ON (ad.organization_id,ad.agent_id)=(a.organization_id,a.id)
 JOIN scenarios s ON s.organization_id=a.organization_id
 JOIN scenario_drafts sd ON (sd.organization_id,sd.scenario_id)=(s.organization_id,s.id)
 LEFT JOIN scenario_links l ON (l.organization_id,l.agent_id,l.scenario_id)=(a.organization_id,a.id,s.id)
 WHERE a.organization_id=$1 AND NOT a.archived AND NOT s.archived
 AND ($2::uuid IS NULL OR a.id=$2) AND ($3::uuid IS NULL OR s.id=$3)
 ORDER BY l.is_default DESC NULLS LAST,a.title,s.title,a.id,s.id`, d.org, nullableID(agent), nullableID(scenario))
	if err != nil {
		return nil, err
	}
	pairs, err := pgx.CollectRows(rows, pgx.RowToStructByPos[app.Link])
	if err != nil || len(pairs) > 0 || agent != "" && scenario != "" {
		return pairs, err
	}
	// Distinguish an empty catalog from an inaccessible parent.
	var exists bool
	err = d.tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM agents WHERE organization_id=$1 AND id=$2 AND NOT archived)
 OR EXISTS(SELECT FROM scenarios WHERE organization_id=$1 AND id=$3 AND NOT archived)`, d.org, nullableID(agent), nullableID(scenario)).Scan(&exists)
	if err == nil && !exists {
		return nil, app.ErrNotFound
	}
	return pairs, err
}

func nullableID(id string) any {
	if id == "" {
		return nil
	}
	return id
}

func (d drafts) ChangeLinkWithAudit(ctx context.Context, p app.Link, action string) error {
	const pair = " WHERE organization_id=$1 AND agent_id=$2 AND scenario_id=$3"
	var query, event string
	switch action {
	case "connect":
		query, event = "INSERT INTO scenario_links(organization_id,agent_id,scenario_id) VALUES ($1,$2,$3)", "connect_scenario"
	case "disconnect":
		query, event = "DELETE FROM scenario_links"+pair, "disconnect_scenario"
	case "set_default":
		// Release the unique slot first. Both changes and the event commit together.
		if _, err := d.tx.Exec(ctx, "UPDATE scenario_links SET is_default=false WHERE organization_id=$1 AND agent_id=$2 AND is_default", d.org, p.AgentID); err != nil {
			return err
		}
		query, event = "UPDATE scenario_links SET is_default=true"+pair, "set_default_scenario"
	case "clear_default":
		query, event = "UPDATE scenario_links SET is_default=false"+pair, "clear_default_scenario"
	default:
		return app.ErrInvalid
	}
	_, err := d.tx.Exec(ctx, `WITH changed AS (`+query+` RETURNING organization_id,agent_id,scenario_id)
 INSERT INTO organization_events(organization_id,actor_id,action,object_type,object_id,linked_scenario_id,occurred_at,success)
 SELECT organization_id,$4,$5,'agent',agent_id,scenario_id,clock_timestamp(),true FROM changed`, d.org, p.AgentID, p.ScenarioID, d.user, event)
	return err
}
