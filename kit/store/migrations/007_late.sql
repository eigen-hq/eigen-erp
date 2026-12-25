-- What an act is about may be known only after its first write. Then its own line, and no other, takes
-- up what stands empty in it; nothing that is written there changes.
DROP TRIGGER kit_act_keep_u;
CREATE TRIGGER kit_act_keep_u BEFORE UPDATE ON kit_act WHEN (SELECT forget FROM kit_now) = 0 AND NOT (
  OLD.id = (SELECT act FROM kit_now) AND (OLD.note = '' OR NEW.note = OLD.note) AND (OLD.ref = '' OR NEW.ref = OLD.ref)
  AND NEW.id = OLD.id AND NEW.at = OLD.at AND NEW.op = OLD.op AND NEW.title_de = OLD.title_de AND NEW.title_en = OLD.title_en
  AND NEW.by_sub = OLD.by_sub AND NEW.by_name = OLD.by_name AND NEW.via = OLD.via AND NEW.undo_of IS OLD.undo_of
  AND NEW.lasting = OLD.lasting AND NEW.counter = OLD.counter
) BEGIN SELECT RAISE(ABORT, 'the log is only added to'); END;
