-- First start of disposable Compose environments only.
\i /migrations/001_voice.sql
\i /migrations/002_voice_scenarios.sql
\i /migrations/003_voice_outcomes.sql
\i /migrations/004_identity.sql
\i /migrations/005_isolation.sql
\i /migrations/006_mail.sql
\i /migrations/007_registration.sql
\i /migrations/008_sessions.sql
\i /migrations/009_passwords.sql
\i /migrations/010_organizations.sql
\i /migrations/011_invitations.sql
\i /migrations/012_ownership.sql
\i /migrations/013_audit.sql
\i /migrations/014_restorable_organizations.sql
\i /migrations/015_agents.sql
\i /migrations/016_agent_speech.sql
\i /migrations/017_agent_behavior.sql
\i /migrations/018_voice_preview.sql
\i /migrations/019_scenarios.sql
\i /migrations/020_scenario_variables.sql
\i /migrations/021_call_results.sql
\i /migrations/022_scenario_source.sql
\i /migrations/023_agent_versions.sql
\i /migrations/024_scenario_versions.sql
\i /migrations/025_archive.sql
\i /migrations/026_scenario_links.sql
\i /migrations/027_simulations.sql
\i /migrations/028_simulation_cleanup.sql
\i /migrations/029_testing_usage.sql
\getenv app_password VOICE_APP_PASSWORD
ALTER ROLE voice_app PASSWORD :'app_password';
