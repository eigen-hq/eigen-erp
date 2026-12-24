-- The log: who did what through what, and what it changed. Only added to.
CREATE TABLE kit_act (
  id INTEGER PRIMARY KEY,
  at TEXT NOT NULL,
  op TEXT NOT NULL,
  title_de TEXT NOT NULL DEFAULT '',
  title_en TEXT NOT NULL DEFAULT '',
  note TEXT NOT NULL DEFAULT '',
  ref TEXT NOT NULL DEFAULT '',
  by_sub TEXT NOT NULL DEFAULT '',
  by_name TEXT NOT NULL DEFAULT '',
  via TEXT NOT NULL DEFAULT '',
  undo_of INTEGER REFERENCES kit_act(id),
  -- Why it cannot be undone, or the operation that takes it back.
  lasting TEXT NOT NULL DEFAULT '',
  counter TEXT NOT NULL DEFAULT ''
);
CREATE INDEX kit_act_ref ON kit_act(ref, id);
CREATE INDEX kit_act_undo ON kit_act(undo_of) WHERE undo_of IS NOT NULL;
CREATE TRIGGER kit_act_keep_u BEFORE UPDATE ON kit_act WHEN (SELECT forget FROM kit_now) = 0 BEGIN SELECT RAISE(ABORT, 'the log is only added to'); END;
CREATE TRIGGER kit_act_keep_d BEFORE DELETE ON kit_act BEGIN SELECT RAISE(ABORT, 'the log is only added to'); END;

-- One row per changed row. An insert keeps no copy: the row is there. An
-- update keeps the changed columns before and after, a delete the whole row.
CREATE TABLE kit_change (
  id INTEGER PRIMARY KEY,
  act INTEGER NOT NULL,
  tbl TEXT NOT NULL,
  rid INTEGER NOT NULL,
  kind TEXT NOT NULL,
  before TEXT,
  after TEXT
);
CREATE INDEX kit_change_act ON kit_change(act);
CREATE INDEX kit_change_row ON kit_change(tbl, rid);
CREATE TRIGGER kit_change_keep_u BEFORE UPDATE ON kit_change WHEN (SELECT forget FROM kit_now) = 0 BEGIN SELECT RAISE(ABORT, 'the log is only added to'); END;
CREATE TRIGGER kit_change_keep_d BEFORE DELETE ON kit_change BEGIN SELECT RAISE(ABORT, 'the log is only added to'); END;

-- The act under way, and whether someone's data is being forgotten: the one
-- time the log is written over, its entries staying without their content.
CREATE TABLE kit_now (one INTEGER PRIMARY KEY CHECK (one = 1), act INTEGER NOT NULL, forget INTEGER NOT NULL DEFAULT 0);
INSERT INTO kit_now VALUES (1, 0, 0);

CREATE TABLE kit_setting (key TEXT PRIMARY KEY, value TEXT NOT NULL);

CREATE TABLE kit_person (
  sub TEXT PRIMARY KEY,
  username TEXT NOT NULL DEFAULT '',
  name TEXT NOT NULL DEFAULT '',
  email TEXT NOT NULL DEFAULT '',
  groups TEXT NOT NULL DEFAULT '[]',
  admin INTEGER NOT NULL DEFAULT 0,
  active INTEGER NOT NULL DEFAULT 1,
  -- Left the company for good: kept by name only, for the log.
  gone INTEGER NOT NULL DEFAULT 0,
  lang TEXT NOT NULL DEFAULT '',
  seen_at TEXT NOT NULL DEFAULT ''
);

CREATE TABLE kit_session (
  hash TEXT PRIMARY KEY,
  sub TEXT NOT NULL REFERENCES kit_person(sub),
  sid TEXT NOT NULL DEFAULT '',
  tokens TEXT NOT NULL DEFAULT '',
  expires_at TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  seen_at TEXT NOT NULL
);

CREATE TABLE kit_job (
  id INTEGER PRIMARY KEY,
  kind TEXT NOT NULL,
  key TEXT NOT NULL,
  payload TEXT NOT NULL DEFAULT '{}',
  run_at TEXT NOT NULL,
  tries INTEGER NOT NULL DEFAULT 0,
  state TEXT NOT NULL DEFAULT 'waiting',
  error TEXT NOT NULL DEFAULT '',
  at TEXT NOT NULL
);
CREATE UNIQUE INDEX kit_job_open ON kit_job(kind, key) WHERE state = 'waiting';
CREATE INDEX kit_job_due ON kit_job(state, run_at);

CREATE TABLE kit_file (
  id INTEGER PRIMARY KEY,
  sha256 TEXT NOT NULL,
  name TEXT NOT NULL,
  mime TEXT NOT NULL,
  size INTEGER NOT NULL,
  by_sub TEXT NOT NULL DEFAULT '',
  at TEXT NOT NULL
);

CREATE TABLE kit_talk (
  id INTEGER PRIMARY KEY,
  sub TEXT NOT NULL,
  title TEXT NOT NULL DEFAULT '',
  ref TEXT NOT NULL DEFAULT '',
  at TEXT NOT NULL,
  last_at TEXT NOT NULL
);
CREATE TABLE kit_turn (
  id INTEGER PRIMARY KEY,
  talk INTEGER NOT NULL REFERENCES kit_talk(id),
  role TEXT NOT NULL,
  body TEXT NOT NULL,
  at TEXT NOT NULL
);
CREATE INDEX kit_turn_talk ON kit_turn(talk, id);

-- A prepared operation that waits for a person's yes. Logged like the
-- app's own tables, so a wrong "not now" is undone like anything else.
CREATE TABLE proposal (
  id INTEGER PRIMARY KEY,
  op TEXT NOT NULL DEFAULT '',
  input TEXT NOT NULL DEFAULT '{}',
  kind TEXT NOT NULL DEFAULT '',
  title TEXT NOT NULL,
  why TEXT NOT NULL DEFAULT '',
  without TEXT NOT NULL DEFAULT '',
  ref TEXT NOT NULL DEFAULT '',
  for_sub TEXT NOT NULL DEFAULT '',
  talk INTEGER NOT NULL DEFAULT 0,
  rank INTEGER NOT NULL DEFAULT 0,
  state TEXT NOT NULL DEFAULT 'open',
  until TEXT NOT NULL DEFAULT '',
  answer TEXT NOT NULL DEFAULT '',
  result TEXT NOT NULL DEFAULT '',
  by_sub TEXT NOT NULL DEFAULT '',
  at TEXT NOT NULL,
  decided_by TEXT NOT NULL DEFAULT '',
  decided_at TEXT NOT NULL DEFAULT ''
);
CREATE INDEX proposal_open ON proposal(state, for_sub, rank);
CREATE INDEX proposal_ref ON proposal(ref, state);
