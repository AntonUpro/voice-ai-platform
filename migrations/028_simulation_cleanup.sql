BEGIN;

CREATE INDEX simulations_by_activity ON simulations (updated_at, id);

-- Only the organization of the next due row crosses the RLS boundary.
CREATE FUNCTION next_expired_simulation(cutoff timestamptz)
RETURNS TABLE (organization_id uuid)
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog AS $$
    SELECT s.organization_id FROM public.simulations s
    WHERE s.updated_at <= cutoff
    ORDER BY s.updated_at, s.id LIMIT 1 FOR UPDATE SKIP LOCKED
$$;
REVOKE ALL ON FUNCTION next_expired_simulation(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION next_expired_simulation(timestamptz) TO voice_app;

COMMIT;
