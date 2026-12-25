-- What went out by mail, as it was sent: an answer finds its paper by it, and so does a mail that came back.
CREATE TABLE post (
  id INTEGER PRIMARY KEY,
  mail TEXT NOT NULL,                          -- the Message-ID
  ref TEXT NOT NULL,                           -- what it is about: document/12, month/2026-11
  also TEXT NOT NULL DEFAULT '[]',             -- and what else: the other invoices of a reminder
  kind TEXT NOT NULL,                          -- paper, reminder, ask, order, answer, received, month
  name TEXT NOT NULL DEFAULT '',
  sent_to TEXT NOT NULL,
  subject TEXT NOT NULL,
  text TEXT NOT NULL,
  files TEXT NOT NULL DEFAULT '[]',
  at TEXT NOT NULL,
  back TEXT NOT NULL DEFAULT '',               -- why it did not arrive: gone, full, refused
  tries INTEGER NOT NULL DEFAULT 1,            -- how often it went to a full mailbox
  again INTEGER NOT NULL DEFAULT 0             -- it came back and was sent once more
);
CREATE UNIQUE INDEX post_mail ON post (mail);
CREATE INDEX post_ref ON post (ref, id);

-- Customers answer by mail as well as on their page.
ALTER TABLE reply ADD COLUMN mail TEXT NOT NULL DEFAULT '';    -- the Message-ID of theirs
ALTER TABLE reply ADD COLUMN subject TEXT NOT NULL DEFAULT '';
ALTER TABLE reply ADD COLUMN means TEXT NOT NULL DEFAULT '';   -- how the model read it: yes, no, paid, question, nothing
ALTER TABLE reply ADD COLUMN files TEXT NOT NULL DEFAULT '[]'; -- what they attached

-- Some mailboxes are read for bills, some for what customers answer, some for both.
ALTER TABLE x_mailbox ADD COLUMN bills INTEGER NOT NULL DEFAULT 1;
ALTER TABLE x_mailbox ADD COLUMN writes INTEGER NOT NULL DEFAULT 0; -- we send as this address
ALTER TABLE x_mailbox ADD COLUMN failed INTEGER NOT NULL DEFAULT 0; -- how often the mail that is next could not be taken in
