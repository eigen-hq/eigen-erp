-- How papers are handled here, written down by the app (Verfahrensdokumentation). Every version stays.
CREATE TABLE howto (
  id INTEGER PRIMARY KEY,
  version INTEGER NOT NULL UNIQUE,
  day TEXT NOT NULL,                           -- the day it is from
  facts TEXT NOT NULL,                         -- what it says about this company: when this changes, there is a new version
  changed TEXT NOT NULL DEFAULT '[]',          -- what is different from the one before, in German as in the paper
  file INTEGER NOT NULL,
  at TEXT NOT NULL
);
CREATE TRIGGER howto_stays BEFORE DELETE ON howto
  BEGIN SELECT RAISE(ABORT, 'constraint failed: every version stays'); END;
CREATE TRIGGER howto_unchanged BEFORE UPDATE ON howto
  BEGIN SELECT RAISE(ABORT, 'constraint failed: a version does not change'); END;

-- Everything for the tax office in one file, on its way or ready. Not logged: it can be made again,
-- and the file goes after a few days.
CREATE TABLE x_export (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  first INTEGER NOT NULL,                      -- the years it holds
  last INTEGER NOT NULL,
  names INTEGER NOT NULL DEFAULT 0,            -- hours with the names of those who worked
  state TEXT NOT NULL DEFAULT 'waiting',       -- waiting, running, ready, failed
  done INTEGER NOT NULL DEFAULT 0,             -- papers packed so far
  total INTEGER NOT NULL DEFAULT 0,
  size INTEGER NOT NULL DEFAULT 0,
  lost INTEGER NOT NULL DEFAULT 0,             -- papers whose file is not there or not as it was
  why TEXT NOT NULL DEFAULT '',                -- what went wrong: full, or anything else
  by_name TEXT NOT NULL DEFAULT '',
  at TEXT NOT NULL,
  ready_at TEXT NOT NULL DEFAULT '',
  until TEXT NOT NULL DEFAULT ''               -- when the file goes by itself
);

-- The files of the bank as they came: an auditor may ask for them, not only for what was read out.
CREATE TABLE statement (
  id INTEGER PRIMARY KEY,
  file INTEGER NOT NULL,
  first TEXT NOT NULL,                         -- the days its movements are from
  last TEXT NOT NULL,
  at TEXT NOT NULL
);
CREATE TRIGGER statement_unchanged BEFORE UPDATE ON statement
  BEGIN SELECT RAISE(ABORT, 'constraint failed: a statement does not change'); END;
