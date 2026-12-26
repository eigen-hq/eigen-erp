-- What nobody said and was assumed on a draft, so that it can go out with one yes: when, what, tax.
ALTER TABLE document ADD COLUMN assumed TEXT NOT NULL DEFAULT '[]';
