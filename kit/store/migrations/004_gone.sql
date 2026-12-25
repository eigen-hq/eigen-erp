-- When somebody left. Their name stays with what they did; their mail address, their talks and their
-- standing orders go a month later.
ALTER TABLE kit_person ADD COLUMN gone_at TEXT NOT NULL DEFAULT '';
UPDATE kit_person SET gone_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now') WHERE gone = 1;
