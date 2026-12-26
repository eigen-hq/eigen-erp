-- All that was assumed on a draft since it began, also what somebody has put right since: the card offers it until the yes.
ALTER TABLE document ADD COLUMN guessed TEXT NOT NULL DEFAULT '[]';
UPDATE document SET guessed = assumed WHERE state = 'draft';
