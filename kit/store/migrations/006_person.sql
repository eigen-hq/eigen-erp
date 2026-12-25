-- Whose data a file holds that somebody asked for (GDPR, article 15): only who made it opens it, and it goes after a month.
ALTER TABLE kit_file ADD COLUMN copy_of TEXT NOT NULL DEFAULT '';

-- Of whom something had to stay when they were forgotten, and the last day the first part of it stays.
CREATE TABLE x_parting (ref TEXT PRIMARY KEY, due TEXT NOT NULL);
