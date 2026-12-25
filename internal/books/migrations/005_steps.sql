-- A job billed in several steps: parts before the work is done, a final invoice that takes off what was
-- paid on them, and an invoice written again that keeps the money its cancelled one got.
ALTER TABLE document ADD COLUMN step TEXT NOT NULL DEFAULT '';                       -- part, final; empty: the usual invoice
ALTER TABLE document ADD COLUMN merged INTEGER REFERENCES document(id);              -- the final invoice a part is accounted for in
ALTER TABLE document ADD COLUMN replaces INTEGER REFERENCES document(id);            -- the cancelled invoice this one stands in for
CREATE INDEX document_merged ON document (merged) WHERE merged IS NOT NULL;
CREATE INDEX document_quote ON document (quote) WHERE quote IS NOT NULL;

-- net and gross are what a document adds to the books by itself. What a part was not paid moves into the
-- final invoice, and back when that is cancelled; the paper itself (doc) never changes.
DROP TRIGGER document_unchanged;
CREATE TRIGGER document_unchanged BEFORE UPDATE OF kind, number, day, gross, net, doc, issued_at, step ON document
  WHEN OLD.issued_at <> '' AND (OLD.kind IS NOT NEW.kind OR OLD.number IS NOT NEW.number OR OLD.day IS NOT NEW.day OR OLD.step IS NOT NEW.step
    OR OLD.doc IS NOT NEW.doc OR OLD.issued_at IS NOT NEW.issued_at
    OR (OLD.gross IS NOT NEW.gross OR OLD.net IS NOT NEW.net) AND (OLD.step <> 'part' OR OLD.merged IS NEW.merged))
  BEGIN SELECT RAISE(ABORT, 'constraint failed: an issued document does not change'); END;

-- Money that will not come any more: what was given up of an invoice, and below zero what came after all.
CREATE TABLE loss (
  id INTEGER PRIMARY KEY,
  document INTEGER NOT NULL REFERENCES document(id),
  day TEXT NOT NULL,
  sum INTEGER NOT NULL,
  handed TEXT NOT NULL DEFAULT '',             -- the month it went to the tax advisor with
  at TEXT NOT NULL
);
CREATE INDEX loss_document ON loss (document);
CREATE INDEX loss_day ON loss (day);
CREATE TRIGGER loss_stays BEFORE DELETE ON loss WHEN OLD.handed <> '' OR EXISTS (SELECT 1 FROM loss WHERE document = OLD.document AND id > OLD.id)
  BEGIN SELECT RAISE(ABORT, 'constraint failed: what was given up is accounted for'); END;

-- A payment another invoice names already is not taken away under it: that invoice is cancelled first.
ALTER TABLE payment ADD COLUMN carried INTEGER NOT NULL DEFAULT 0;                   -- it came over from the cancelled invoice this one replaces
CREATE TRIGGER payment_counted BEFORE DELETE ON payment
  WHEN EXISTS (SELECT 1 FROM document WHERE id = OLD.document AND (merged IS NOT NULL OR OLD.carried AND state <> 'cancelled'))
  BEGIN SELECT RAISE(ABORT, 'constraint failed: another invoice counts this payment'); END;
