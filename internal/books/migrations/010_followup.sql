-- When a customer was asked about a quote they had not answered.
ALTER TABLE document ADD COLUMN asked_at TEXT NOT NULL DEFAULT '';
