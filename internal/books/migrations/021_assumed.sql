-- What nobody said and was assumed on a draft, so that it can go out with one yes: the day, what for, the tax.
ALTER TABLE document ADD COLUMN assumed TEXT NOT NULL DEFAULT '[]';
-- The one sum they named for all of it. Its tax can make it a cent more than the lines come to.
ALTER TABLE document ADD COLUMN said INTEGER NOT NULL DEFAULT 0;
