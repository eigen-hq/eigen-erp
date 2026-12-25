-- An AI changed where this customer's mail goes or what a contract bills them: ask before the next one leaves.
ALTER TABLE partner ADD COLUMN unsure INTEGER NOT NULL DEFAULT 0;
