-- The agent's own timers, event watches and records are the harness's (project-hub life-engine ADR 0014): its `schedule` and `watch`
-- tools, run by Temporal, with the state in the harness's Postgres. The engine holds the person's records only, so nothing here is
-- "the agent's": no watches, no conversation to wake, and no subject.
--
-- Not carried over, by decision: an agent's watches, and any record that was the agent's own (subject agent), with the links and
-- activities that pointed at it. Their Temporal Schedules find the record gone and fire nothing.
DROP TABLE IF EXISTS life.watch_firings;
DROP TABLE IF EXISTS life.watches;

CREATE TEMP TABLE agent_records ON COMMIT DROP AS
  SELECT 'task' AS kind, id FROM life.tasks WHERE subject = 'agent'
  UNION ALL SELECT 'event', id FROM life.events WHERE subject = 'agent'
  UNION ALL SELECT 'intention', id FROM life.intentions WHERE subject = 'agent'
  UNION ALL SELECT 'commitment', id FROM life.commitments WHERE subject = 'agent'
  UNION ALL SELECT 'decision', id FROM life.decisions WHERE subject = 'agent'
  UNION ALL SELECT 'state', id FROM life.states WHERE subject = 'agent'
  UNION ALL SELECT 'activity', id FROM life.activities WHERE subject = 'agent';
DELETE FROM life.links l USING agent_records a WHERE (l.from_kind = a.kind AND l.from_id = a.id) OR (l.to_kind = a.kind AND l.to_id = a.id);
DELETE FROM life.tasks WHERE subject = 'agent';
DELETE FROM life.events WHERE subject = 'agent';
DELETE FROM life.intentions WHERE subject = 'agent';
DELETE FROM life.commitments WHERE subject = 'agent';
DELETE FROM life.decisions WHERE subject = 'agent';
DELETE FROM life.states WHERE subject = 'agent';
DELETE FROM life.activities WHERE subject = 'agent';

DROP INDEX IF EXISTS life.tasks_session_idx;
DROP INDEX IF EXISTS life.events_session_idx;
DROP INDEX IF EXISTS life.intentions_subject_idx;
DROP INDEX IF EXISTS life.states_topic_idx;
DROP INDEX IF EXISTS life.activities_subject_idx;
ALTER TABLE life.tasks DROP COLUMN session_key, DROP COLUMN subject;
ALTER TABLE life.events DROP COLUMN session_key, DROP COLUMN subject;
ALTER TABLE life.intentions DROP COLUMN subject;
ALTER TABLE life.commitments DROP COLUMN subject;
ALTER TABLE life.decisions DROP COLUMN subject;
ALTER TABLE life.states DROP COLUMN subject;
ALTER TABLE life.activities DROP COLUMN subject;
CREATE INDEX states_topic_idx ON life.states (topic) WHERE deleted_at IS NULL;
