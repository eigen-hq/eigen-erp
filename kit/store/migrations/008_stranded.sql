-- A step that waits about something that was deleted goes with it (store.Do). These were left behind before.
UPDATE kit_now SET act = 0;
UPDATE proposal SET state = 'gone', decided_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
WHERE state IN ('open', 'later', 'timed', 'failed') AND ref IN (
  SELECT tbl || '/' || rid FROM kit_change c WHERE kind = 'd'
  AND NOT EXISTS (SELECT 1 FROM kit_change n WHERE n.tbl = c.tbl AND n.rid = c.rid AND n.id > c.id));
