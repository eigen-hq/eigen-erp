-- Invoices the program before this one wrote. They are here to be paid: their revenue, their tax and their
-- booking were there. They may be taken away again, unlike one of our own.
ALTER TABLE document ADD COLUMN brought INTEGER NOT NULL DEFAULT 0;

DROP TRIGGER document_stays;
CREATE TRIGGER document_stays BEFORE DELETE ON document WHEN OLD.issued_at <> '' AND OLD.brought = 0
  BEGIN SELECT RAISE(ABORT, 'constraint failed: an issued document stays'); END;
DROP TRIGGER document_unchanged;
CREATE TRIGGER document_unchanged BEFORE UPDATE OF kind, number, day, gross, net, doc, issued_at, step, brought ON document
  WHEN OLD.issued_at <> '' AND OLD.brought = 0 AND (OLD.kind IS NOT NEW.kind OR OLD.number IS NOT NEW.number OR OLD.day IS NOT NEW.day OR OLD.step IS NOT NEW.step
    OR OLD.doc IS NOT NEW.doc OR OLD.issued_at IS NOT NEW.issued_at OR OLD.brought IS NOT NEW.brought
    OR (OLD.gross IS NOT NEW.gross OR OLD.net IS NOT NEW.net) AND (OLD.step <> 'part' OR OLD.merged IS NEW.merged))
  BEGIN SELECT RAISE(ABORT, 'constraint failed: an issued document does not change'); END;
