-- Papers nobody has read yet are read again: until now reading was given up after a few minutes
-- when the model did not answer, and they stayed as they were.
UPDATE proposal SET state = 'gone' WHERE state IN ('open', 'later') AND kind = 'expense' AND op = '';
UPDATE expense SET state = 'reading', findings = '[]' WHERE state = 'look' AND read_by = '' AND file <> 0;
DELETE FROM kit_job WHERE kind = 'read' AND state = 'failed';
INSERT OR IGNORE INTO kit_job (kind, key, payload, run_at, at)
  SELECT 'read', CAST(id AS TEXT), json_object('id', id), at, at FROM expense WHERE state = 'reading';
