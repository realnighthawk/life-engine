-- Events, reminders and routines are the person's calendar, not the engine's: the agent creates them in whatever calendar is
-- connected (the nighthawk-plugins `manage-calendar` skill), and the engine no longer holds them or fires alerts. A task is
-- something to do, with an optional deadline or cue.
--
-- Not carried over, by decision: events (with the links and audit rows that name them), and on tasks the repeat, the alert, the
-- snooze, the time zone and the Temporal Schedule marker, so a repeating task becomes a plain one.
DELETE FROM life.links WHERE from_kind IN ('event', 'goal', 'item') OR to_kind IN ('event', 'goal', 'item');
DELETE FROM life.changes WHERE entity_type = 'event';
DROP TABLE life.events;

ALTER TABLE life.tasks
  DROP COLUMN recurrence,
  DROP COLUMN alert_before_minutes,
  DROP COLUMN snoozed_until,
  DROP COLUMN time_zone,
  DROP COLUMN armed;
ALTER TABLE life.commitments DROP COLUMN alert_before_minutes;

ALTER TABLE life.links
  DROP CONSTRAINT links_from_kind_check,
  DROP CONSTRAINT links_to_kind_check,
  ADD CONSTRAINT links_from_kind_check CHECK (from_kind IN ('intention', 'commitment', 'decision', 'state', 'activity', 'task')),
  ADD CONSTRAINT links_to_kind_check CHECK (to_kind IN ('intention', 'commitment', 'decision', 'state', 'activity', 'task'));
