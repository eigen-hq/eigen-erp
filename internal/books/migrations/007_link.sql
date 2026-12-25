-- The way a customer looks at one paper without an account. The address itself is kept nowhere: it
-- follows from the document, how many links it had before, and the app's secret; it is found by its hash.
CREATE TABLE link (
  id INTEGER PRIMARY KEY,
  document INTEGER NOT NULL REFERENCES document(id),
  turn INTEGER NOT NULL,                       -- which link of this document it is, from 1
  hash TEXT NOT NULL UNIQUE,                   -- SHA-256 of what stands in the address
  ended INTEGER NOT NULL DEFAULT 0,            -- taken back by us
  at TEXT NOT NULL
);
CREATE UNIQUE INDEX link_turn ON link (document, turn);

-- What a customer said there, as they said it. A yes names the paper by its SHA-256, what they chose and
-- what it comes to: that is what was agreed. No address of a device is kept (GDPR: it proves little).
CREATE TABLE reply (
  id INTEGER PRIMARY KEY,
  document INTEGER NOT NULL REFERENCES document(id),
  kind TEXT NOT NULL,                          -- accepted, declined, question, withdrawn
  name TEXT NOT NULL DEFAULT '',               -- as they typed it
  text TEXT NOT NULL DEFAULT '',               -- their own words
  chosen TEXT NOT NULL DEFAULT '[]',           -- the optional lines they took, by their number on the paper
  net INTEGER NOT NULL DEFAULT 0,
  gross INTEGER NOT NULL DEFAULT 0,
  sha256 TEXT NOT NULL DEFAULT '',             -- the PDF it was said to
  terms TEXT NOT NULL DEFAULT '',              -- the words about withdrawing they were shown
  sent_to TEXT NOT NULL DEFAULT '',            -- where the confirmation goes
  answered_at TEXT NOT NULL DEFAULT '',        -- a question we answered
  at TEXT NOT NULL
);
CREATE INDEX reply_document ON reply (document);

-- It stays as it was said, like the paper itself.
CREATE TRIGGER reply_stays BEFORE DELETE ON reply
  BEGIN SELECT RAISE(ABORT, 'constraint failed: what a customer said stays'); END;
CREATE TRIGGER reply_unchanged BEFORE UPDATE OF document, kind, name, text, chosen, net, gross, sha256, terms, at ON reply
  BEGIN SELECT RAISE(ABORT, 'constraint failed: what a customer said does not change'); END;
