-- What was bought for a project can be billed on, once: the draft or invoice it is on stands with it.
ALTER TABLE expense ADD COLUMN billed INTEGER REFERENCES document(id);
CREATE INDEX expense_billed ON expense (billed) WHERE billed IS NOT NULL;

-- How a project was billed the last time, so nobody has to say it again.
ALTER TABLE project ADD COLUMN sheet TEXT NOT NULL DEFAULT '';                       -- the hours go along as a list: days, names (with who worked)
ALTER TABLE project ADD COLUMN pass_on INTEGER;                                      -- what was bought for it is billed on; empty: nobody said yet
ALTER TABLE project ADD COLUMN markup INTEGER NOT NULL DEFAULT 0;                    -- on that, in hundredths of a per cent
