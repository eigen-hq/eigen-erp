-- A paper that came in stays: taking back "took in a paper" sets it aside, the way a person would.
CREATE TRIGGER expense_kept BEFORE DELETE ON expense
  WHEN OLD.file <> 0 AND OLD.handed = '' AND NOT EXISTS (SELECT 1 FROM payment WHERE expense = OLD.id)
  BEGIN
    UPDATE expense SET state = 'gone' WHERE id = OLD.id;
    SELECT RAISE(IGNORE);
  END;
