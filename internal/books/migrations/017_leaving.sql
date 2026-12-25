-- Somebody asks to be forgotten. What they are owed goes: an offer nobody took at once, an invoice when the law no
-- longer wants it. That is the one way out of here for a paper that went out, and the database holds the law itself:
-- eight years for what proves a booking, six for an offer somebody took, counted from the end of its year (§ 147 AO).
DROP TRIGGER document_stays;
CREATE TRIGGER document_stays BEFORE DELETE ON document WHEN OLD.issued_at <> '' AND OLD.brought = 0
  AND ((SELECT forget FROM kit_now) = 0
    OR OLD.kind <> 'quote' AND substr(OLD.day, 1, 4) + 8 >= strftime('%Y', 'now') + 0
    OR OLD.kind = 'quote' AND OLD.state = 'accepted' AND substr(OLD.day, 1, 4) + 6 >= strftime('%Y', 'now') + 0)
  BEGIN SELECT RAISE(ABORT, 'constraint failed: an issued document stays'); END;
DROP TRIGGER expense_stays;
CREATE TRIGGER expense_stays BEFORE DELETE ON expense WHEN OLD.handed <> ''
  AND ((SELECT forget FROM kit_now) = 0 OR substr(OLD.day, 1, 4) + 8 >= strftime('%Y', 'now') + 0)
  BEGIN SELECT RAISE(ABORT, 'constraint failed: a paper the tax advisor has stays'); END;
DROP TRIGGER expense_kept;
CREATE TRIGGER expense_kept BEFORE DELETE ON expense
  WHEN OLD.file <> 0 AND OLD.handed = '' AND NOT EXISTS (SELECT 1 FROM payment WHERE expense = OLD.id) AND (SELECT forget FROM kit_now) = 0
  BEGIN
    UPDATE expense SET state = 'gone' WHERE id = OLD.id;
    SELECT RAISE(IGNORE);
  END;
-- What hangs on a paper goes with it, and only with it.
DROP TRIGGER loss_stays;
CREATE TRIGGER loss_stays BEFORE DELETE ON loss WHEN (SELECT forget FROM kit_now) = 0 AND (OLD.handed <> '' OR EXISTS (SELECT 1 FROM loss WHERE document = OLD.document AND id > OLD.id))
  BEGIN SELECT RAISE(ABORT, 'constraint failed: what was given up is accounted for'); END;
DROP TRIGGER payment_counted;
CREATE TRIGGER payment_counted BEFORE DELETE ON payment
  WHEN (SELECT forget FROM kit_now) = 0 AND EXISTS (SELECT 1 FROM document WHERE id = OLD.document AND (merged IS NOT NULL OR OLD.carried AND state <> 'cancelled'))
  BEGIN SELECT RAISE(ABORT, 'constraint failed: another invoice counts this payment'); END;
DROP TRIGGER payment_handed;
CREATE TRIGGER payment_handed BEFORE DELETE ON payment WHEN OLD.handed <> '' AND (SELECT forget FROM kit_now) = 0
  BEGIN SELECT RAISE(ABORT, 'constraint failed: a payment the tax advisor has stays'); END;
DROP TRIGGER reply_stays;
CREATE TRIGGER reply_stays BEFORE DELETE ON reply WHEN (SELECT forget FROM kit_now) = 0
  BEGIN SELECT RAISE(ABORT, 'constraint failed: what a customer said stays'); END;

-- A paper that goes must not hold back another one that names it: the older offer behind an invoice, the invoice
-- a cancellation takes back. Anywhere else a paper that is still named stays where it is.
CREATE TRIGGER document_leaves BEFORE DELETE ON document WHEN (SELECT forget FROM kit_now)=1 BEGIN
  UPDATE document SET quote=NULL WHERE quote=old.id;
  UPDATE document SET refers=NULL WHERE refers=old.id;
  UPDATE document SET merged=NULL WHERE merged=old.id;
  UPDATE document SET replaces=NULL WHERE replaces=old.id;
  UPDATE expense SET billed=NULL WHERE billed=old.id;
  UPDATE worked SET document=NULL WHERE document=old.id;
  UPDATE transfer SET document=NULL WHERE document=old.id;
END;
CREATE TRIGGER expense_leaves BEFORE DELETE ON expense WHEN (SELECT forget FROM kit_now)=1 BEGIN
  UPDATE transfer SET expense=NULL WHERE expense=old.id;
END;
CREATE TRIGGER contract_leaves BEFORE DELETE ON contract WHEN (SELECT forget FROM kit_now)=1 BEGIN
  UPDATE document SET contract=NULL WHERE contract=old.id;
END;
CREATE TRIGGER project_leaves BEFORE DELETE ON project WHEN (SELECT forget FROM kit_now)=1 BEGIN
  UPDATE document SET project=NULL WHERE project=old.id;
  UPDATE contract SET project=NULL WHERE project=old.id;
  UPDATE expense SET project=NULL WHERE project=old.id;
END;
CREATE TRIGGER entry_leaves BEFORE DELETE ON entry WHEN (SELECT forget FROM kit_now)=1 BEGIN
  UPDATE payment SET entry=NULL WHERE entry=old.id;
END;

-- Two entries were the same: where the second one went. It goes with the first.
ALTER TABLE partner ADD COLUMN merged INTEGER REFERENCES partner(id);
CREATE TRIGGER partner_leaves BEFORE DELETE ON partner WHEN (SELECT forget FROM kit_now)=1 BEGIN
  UPDATE partner SET merged=NULL WHERE merged=old.id;
END;
