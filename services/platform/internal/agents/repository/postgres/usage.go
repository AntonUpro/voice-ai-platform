package postgres

import (
	"context"

	app "github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/application"
	"github.com/jackc/pgx/v5"
)

func (d drafts) TestingUsage(ctx context.Context) (app.TestingReport, error) {
	var out app.TestingReport
	l := &out.Limits
	err := d.tx.QueryRow(ctx, `SELECT testing_limit($1,'agent'),testing_limit($1,'scenario'),
 testing_limit($1,'simulation'),testing_limit($1,'character'),testing_limit($1,'token')`, d.org).
		Scan(&l.Agents, &l.Scenarios, &l.Simulations, &l.Characters, &l.Tokens)
	if err != nil {
		return out, err
	}
	rows, err := d.tx.Query(ctx, `SELECT purpose,model,unit,sum(quantity),
 CASE WHEN count(cost_rub)=count(*) THEN sum(cost_rub)::text END
 FROM testing_model_usage WHERE organization_id=$1 AND reserved_until IS NULL
 GROUP BY purpose,model,unit ORDER BY purpose,model,unit`, d.org)
	if err != nil {
		return out, err
	}
	out.Usage, err = pgx.CollectRows(rows, pgx.RowToStructByPos[app.Usage])
	return out, err
}

func (d drafts) ReplaceLimits(ctx context.Context, l app.TestingLimits) error {
	_, err := d.tx.Exec(ctx, `WITH limits(unit,n) AS (VALUES
 ('agent',$2::bigint),('scenario',$3::bigint),('simulation',$4::bigint),
 ('character',$5::bigint),('token',$6::bigint)), cleared AS (
 DELETE FROM testing_limits WHERE organization_id=$1 AND unit IN (SELECT unit FROM limits WHERE n IS NULL))
 INSERT INTO testing_limits(organization_id,unit,max_units)
 SELECT $1,unit,n FROM limits WHERE n IS NOT NULL
 ON CONFLICT (organization_id,unit) DO UPDATE SET max_units=excluded.max_units`,
		d.org, l.Agents, l.Scenarios, l.Simulations, l.Characters, l.Tokens)
	return err
}
