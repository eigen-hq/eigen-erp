-- The card a step began as. A better version takes the place of the one before; for whoever is told
-- of it, it stays the same matter.
ALTER TABLE proposal ADD COLUMN first INTEGER NOT NULL DEFAULT 0;

-- What a person wants done again and again, in their words. The agent does it as them.
CREATE TABLE routine (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  sub TEXT NOT NULL,
  title TEXT NOT NULL,
  task TEXT NOT NULL,
  -- Weekdays, 1 is Monday; empty: every day. month_day comes in their place.
  days TEXT NOT NULL DEFAULT '[]',
  month_day INTEGER NOT NULL DEFAULT 0,
  time TEXT NOT NULL,
  paused INTEGER NOT NULL DEFAULT 0,
  at TEXT NOT NULL
);
CREATE INDEX routine_sub ON routine(sub);
CREATE TABLE x_routine (id INTEGER PRIMARY KEY, last_at TEXT NOT NULL DEFAULT '', talk INTEGER NOT NULL DEFAULT 0);

-- The secret address of a person's calendar.
CREATE TABLE x_calendar (sub TEXT PRIMARY KEY, hash TEXT NOT NULL UNIQUE, key TEXT NOT NULL, at TEXT NOT NULL);
