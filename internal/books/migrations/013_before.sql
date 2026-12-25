-- What version 0.1.8 left behind in a form the books no longer know.

-- An invoice given up then was only marked. What did not come is a loss of its own now, booked on the day of
-- the update, so it reaches the tax advisor with the month that is still open.
INSERT INTO loss (document, day, sum, at)
  SELECT id, date('now'), gross-paid, strftime('%Y-%m-%dT%H:%M:%fZ','now') FROM document d
  WHERE kind='invoice' AND state='lost' AND gross>paid AND NOT EXISTS (SELECT 1 FROM loss WHERE document=d.id);

-- A bill in another currency kept its printed sums as if they were euros. Each is worked out once more.
INSERT INTO kit_job (kind, key, payload, run_at, at)
  SELECT 'euros', id, json_object('id', id), strftime('%Y-%m-%dT%H:%M:%fZ','now'), strftime('%Y-%m-%dT%H:%M:%fZ','now') FROM expense
  WHERE state<>'gone' AND handed='' AND coalesce(doc->>'$.currency','') NOT IN ('','EUR') AND doc->'$.foreign' IS NULL;

-- What the tax advisor has stays as it is, also when somebody takes back an older change.
CREATE TRIGGER payment_handed BEFORE DELETE ON payment WHEN OLD.handed <> ''
  BEGIN SELECT RAISE(ABORT, 'constraint failed: a payment the tax advisor has stays'); END;
CREATE TRIGGER expense_handed BEFORE UPDATE OF gross, day, number, doc ON expense
  WHEN OLD.handed <> '' AND OLD.handed IS NEW.handed AND (OLD.gross IS NOT NEW.gross OR OLD.day IS NOT NEW.day OR OLD.number IS NOT NEW.number OR OLD.doc->'$.splits' IS NOT NEW.doc->'$.splits')
  BEGIN SELECT RAISE(ABORT, 'constraint failed: a paper the tax advisor has does not change'); END;
CREATE TRIGGER entry_handed BEFORE UPDATE OF purpose ON entry WHEN OLD.handed <> '' AND OLD.handed IS NEW.handed AND OLD.purpose IS NOT NEW.purpose
  BEGIN SELECT RAISE(ABORT, 'constraint failed: a movement the tax advisor has does not change'); END;

-- A movement pays no more than it is.
CREATE TRIGGER payment_within BEFORE INSERT ON payment
  WHEN NEW.entry IS NOT NULL AND (SELECT abs(sum) FROM entry WHERE id = NEW.entry) < NEW.sum + (SELECT coalesce(sum(sum), 0) FROM payment WHERE entry = NEW.entry)
  BEGIN SELECT RAISE(ABORT, 'constraint failed: this movement pays something else already'); END;
