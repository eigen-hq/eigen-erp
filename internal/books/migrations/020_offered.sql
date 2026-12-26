-- The invoice for work that is done lies ready by itself, once for each month: until which one it did (2026-11).
ALTER TABLE project ADD COLUMN offered TEXT NOT NULL DEFAULT '';
