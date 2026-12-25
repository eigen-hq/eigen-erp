-- The mail server found that a mail does not come from the address it names. What it brings waits for a person.
ALTER TABLE expense ADD COLUMN forged INTEGER NOT NULL DEFAULT 0;
ALTER TABLE reply ADD COLUMN forged INTEGER NOT NULL DEFAULT 0;
