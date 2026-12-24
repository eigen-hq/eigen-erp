-- Money is whole cents, a day is 2026-03-31, a time is UTC. What a thing consists of is one JSON
-- column (doc, party); what we look for or add up has a column of its own beside it.

CREATE TABLE setting (
  id INTEGER PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,
  value TEXT NOT NULL
);

-- The last number given out in a row of numbers, such as invoice/2026.
CREATE TABLE counter (
  id INTEGER PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,
  last INTEGER NOT NULL
);

-- Everyone we write to or buy from, and staff who paid something for the company.
CREATE TABLE partner (
  id INTEGER PRIMARY KEY,
  name TEXT NOT NULL,
  party TEXT NOT NULL,
  private INTEGER NOT NULL DEFAULT 0,          -- a person, not a company
  staff INTEGER NOT NULL DEFAULT 0,
  lang TEXT NOT NULL DEFAULT 'de',
  customer INTEGER,                            -- the number as a customer (debtor account)
  supplier INTEGER,                            -- the number as a supplier (creditor account)
  terms TEXT NOT NULL DEFAULT '{}',            -- what differs from the company's usual terms
  tax_number TEXT NOT NULL DEFAULT '',
  ibans TEXT NOT NULL DEFAULT '[]',            -- the latest first
  category TEXT NOT NULL DEFAULT '',           -- what a person chose last for their bills
  tax TEXT NOT NULL DEFAULT '',
  crm TEXT NOT NULL DEFAULT '',                -- where the CRM has them, such as company/12
  note TEXT NOT NULL DEFAULT '',
  gone INTEGER NOT NULL DEFAULT 0,
  at TEXT NOT NULL
);
CREATE INDEX partner_name ON partner (name COLLATE NOCASE);
CREATE UNIQUE INDEX partner_customer ON partner (customer) WHERE customer IS NOT NULL;
CREATE UNIQUE INDEX partner_supplier ON partner (supplier) WHERE supplier IS NOT NULL;
CREATE UNIQUE INDEX partner_crm ON partner (crm) WHERE crm <> '';

CREATE TABLE project (
  id INTEGER PRIMARY KEY,
  number TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL,
  partner INTEGER REFERENCES partner(id),
  about TEXT NOT NULL DEFAULT '',
  billing TEXT NOT NULL DEFAULT 'hours',       -- hours, fixed, none (our own work)
  rate INTEGER NOT NULL DEFAULT 0,             -- for an hour
  price INTEGER NOT NULL DEFAULT 0,            -- the fixed price
  minutes INTEGER NOT NULL DEFAULT 0,          -- the hours planned
  activities TEXT NOT NULL DEFAULT '[]',
  managers TEXT NOT NULL DEFAULT '[]',
  due TEXT NOT NULL DEFAULT '',
  state TEXT NOT NULL DEFAULT 'open',          -- open, done
  at TEXT NOT NULL
);
CREATE INDEX project_partner ON project (partner);

CREATE TABLE document (
  id INTEGER PRIMARY KEY,
  kind TEXT NOT NULL,                          -- quote, invoice, cancellation
  number TEXT NOT NULL DEFAULT '',             -- given when it is issued, never before
  state TEXT NOT NULL,                         -- draft, sent, accepted, declined (quotes); draft, open, paid, cancelled, lost
  partner INTEGER REFERENCES partner(id),
  project INTEGER REFERENCES project(id),
  contract INTEGER REFERENCES contract(id),
  quote INTEGER REFERENCES document(id),       -- the offer an invoice came from
  refers INTEGER REFERENCES document(id),      -- the invoice a cancellation takes back
  title TEXT NOT NULL DEFAULT '',
  day TEXT NOT NULL,
  due TEXT NOT NULL DEFAULT '',
  net INTEGER NOT NULL DEFAULT 0,
  gross INTEGER NOT NULL DEFAULT 0,
  paid INTEGER NOT NULL DEFAULT 0,             -- payments and what was let off for paying soon
  doc TEXT NOT NULL,
  pdf INTEGER NOT NULL DEFAULT 0,              -- the file as it went out
  xml INTEGER NOT NULL DEFAULT 0,
  issued_at TEXT NOT NULL DEFAULT '',
  sent_at TEXT NOT NULL DEFAULT '',
  sent_to TEXT NOT NULL DEFAULT '',
  wait_until TEXT NOT NULL DEFAULT '',         -- no reminder before this day
  handed TEXT NOT NULL DEFAULT '',             -- the month it went to the tax advisor with
  at TEXT NOT NULL
);
CREATE UNIQUE INDEX document_number ON document (number) WHERE number <> '';
CREATE INDEX document_state ON document (state, kind);
CREATE INDEX document_partner ON document (partner);
CREATE INDEX document_project ON document (project) WHERE project IS NOT NULL;
CREATE INDEX document_day ON document (day);

-- An issued invoice stays as it is and stays here (§ 146 AO, GoBD). No code path gets around this.
CREATE TRIGGER document_stays BEFORE DELETE ON document WHEN OLD.issued_at <> ''
  BEGIN SELECT RAISE(ABORT, 'constraint failed: an issued document stays'); END;
CREATE TRIGGER document_unchanged BEFORE UPDATE OF kind, number, day, gross, net, doc, issued_at ON document
  WHEN OLD.issued_at <> '' AND (OLD.kind IS NOT NEW.kind OR OLD.number IS NOT NEW.number OR OLD.day IS NOT NEW.day
    OR OLD.gross IS NOT NEW.gross OR OLD.net IS NOT NEW.net OR OLD.doc IS NOT NEW.doc OR OLD.issued_at IS NOT NEW.issued_at)
  BEGIN SELECT RAISE(ABORT, 'constraint failed: an issued document does not change'); END;

-- What is billed again and again.
CREATE TABLE contract (
  id INTEGER PRIMARY KEY,
  partner INTEGER NOT NULL REFERENCES partner(id),
  project INTEGER REFERENCES project(id),
  name TEXT NOT NULL,
  lines TEXT NOT NULL,
  months INTEGER NOT NULL DEFAULT 1,           -- 1, 3, 6 or 12
  ahead INTEGER NOT NULL DEFAULT 1,            -- billed at the start of its time, not at its end
  next TEXT NOT NULL,                          -- the first day of the time billed next
  until TEXT NOT NULL DEFAULT '',
  state TEXT NOT NULL DEFAULT 'on',            -- on, paused, ended
  at TEXT NOT NULL
);

CREATE TABLE worked (
  id INTEGER PRIMARY KEY,
  project INTEGER NOT NULL REFERENCES project(id),
  sub TEXT NOT NULL DEFAULT '',
  person TEXT NOT NULL,
  day TEXT NOT NULL,
  minutes INTEGER NOT NULL,
  activity TEXT NOT NULL DEFAULT '',
  note TEXT NOT NULL DEFAULT '',
  billable INTEGER NOT NULL DEFAULT 1,
  document INTEGER REFERENCES document(id),
  source TEXT NOT NULL DEFAULT '',             -- the app it was booked in; empty: here
  external TEXT NOT NULL DEFAULT '',           -- its number there
  approved INTEGER NOT NULL DEFAULT 1,
  at TEXT NOT NULL
);
CREATE INDEX worked_project ON worked (project, day);
CREATE INDEX worked_document ON worked (document) WHERE document IS NOT NULL;
CREATE UNIQUE INDEX worked_external ON worked (source, external) WHERE external <> '';

CREATE TABLE expense (
  id INTEGER PRIMARY KEY,
  state TEXT NOT NULL,                         -- reading, look (a person has to), ok, gone
  partner INTEGER REFERENCES partner(id),
  project INTEGER REFERENCES project(id),
  number TEXT NOT NULL DEFAULT '',
  day TEXT NOT NULL DEFAULT '',
  due TEXT NOT NULL DEFAULT '',
  gross INTEGER NOT NULL DEFAULT 0,            -- below zero when money comes back
  paid INTEGER NOT NULL DEFAULT 0,
  how TEXT NOT NULL DEFAULT 'transfer',        -- transfer, card (the bank collects it), cash, person (someone paid for us)
  person INTEGER REFERENCES partner(id),       -- who that was
  doc TEXT NOT NULL,
  findings TEXT NOT NULL DEFAULT '[]',
  file INTEGER NOT NULL DEFAULT 0,
  sha TEXT NOT NULL DEFAULT '',
  pages TEXT NOT NULL DEFAULT '[]',            -- pictures of its pages, by file
  source TEXT NOT NULL DEFAULT '',             -- upload, or the mail address it came to
  sender TEXT NOT NULL DEFAULT '',
  read_by TEXT NOT NULL DEFAULT '',            -- data (an e-invoice), model, person
  note TEXT NOT NULL DEFAULT '',
  handed TEXT NOT NULL DEFAULT '',
  at TEXT NOT NULL
);
CREATE INDEX expense_state ON expense (state);
CREATE INDEX expense_partner ON expense (partner);
CREATE INDEX expense_day ON expense (day);
CREATE INDEX expense_sha ON expense (sha);
CREATE TRIGGER expense_stays BEFORE DELETE ON expense WHEN OLD.handed <> ''
  BEGIN SELECT RAISE(ABORT, 'constraint failed: a paper the tax advisor has stays'); END;

CREATE TABLE account (
  id INTEGER PRIMARY KEY,
  name TEXT NOT NULL,
  iban TEXT NOT NULL DEFAULT '',
  balance INTEGER NOT NULL DEFAULT 0,
  balance_day TEXT NOT NULL DEFAULT '',
  at TEXT NOT NULL
);
CREATE UNIQUE INDEX account_iban ON account (iban) WHERE iban <> '';

CREATE TABLE entry (
  id INTEGER PRIMARY KEY,
  account INTEGER NOT NULL REFERENCES account(id),
  key TEXT NOT NULL,                           -- the same whenever the bank tells of it again
  day TEXT NOT NULL,
  sum INTEGER NOT NULL,
  name TEXT NOT NULL DEFAULT '',
  iban TEXT NOT NULL DEFAULT '',
  text TEXT NOT NULL DEFAULT '',
  ref TEXT NOT NULL DEFAULT '',
  reason TEXT NOT NULL DEFAULT '',
  state TEXT NOT NULL DEFAULT 'open',          -- open, done
  purpose TEXT NOT NULL DEFAULT '',            -- what it is for when no paper belongs to it
  why TEXT NOT NULL DEFAULT '',                -- how it was found: number, transfer, person, several, part, sum, words, before, hand
  hint TEXT NOT NULL DEFAULT '',               -- what it could be, waiting for a person
  handed TEXT NOT NULL DEFAULT '',
  at TEXT NOT NULL
);
CREATE UNIQUE INDEX entry_key ON entry (account, key);
CREATE INDEX entry_day ON entry (day);
CREATE INDEX entry_state ON entry (state);

-- What settles a paper: a movement on the account, cash, or a person's word.
CREATE TABLE payment (
  id INTEGER PRIMARY KEY,
  entry INTEGER REFERENCES entry(id),
  document INTEGER REFERENCES document(id),
  expense INTEGER REFERENCES expense(id),
  day TEXT NOT NULL,
  sum INTEGER NOT NULL,                        -- always above zero
  early INTEGER NOT NULL DEFAULT 0,            -- let off for paying soon
  how TEXT NOT NULL DEFAULT 'bank',            -- bank, cash, word
  handed TEXT NOT NULL DEFAULT '',
  at TEXT NOT NULL,
  CHECK ((document IS NULL) <> (expense IS NULL))
);
CREATE INDEX payment_entry ON payment (entry) WHERE entry IS NOT NULL;
CREATE INDEX payment_document ON payment (document) WHERE document IS NOT NULL;
CREATE INDEX payment_expense ON payment (expense) WHERE expense IS NOT NULL;

-- Transfers prepared for the bank. The money moves there, and the statement tells us when it did.
CREATE TABLE transfer (
  id INTEGER PRIMARY KEY,
  batch INTEGER NOT NULL DEFAULT 0,            -- prepared together
  file INTEGER,                                -- all of the batch, for the bank
  expense INTEGER REFERENCES expense(id),
  document INTEGER REFERENCES document(id),    -- a cancelled invoice whose money goes back
  ref TEXT NOT NULL UNIQUE,                    -- comes back on the statement
  name TEXT NOT NULL,
  iban TEXT NOT NULL,
  bic TEXT NOT NULL DEFAULT '',
  text TEXT NOT NULL,
  sum INTEGER NOT NULL,
  day TEXT NOT NULL,
  state TEXT NOT NULL DEFAULT 'ready',         -- ready, seen (on the statement)
  at TEXT NOT NULL
);
CREATE INDEX transfer_expense ON transfer (expense) WHERE expense IS NOT NULL;

CREATE TABLE reminder (
  id INTEGER PRIMARY KEY,
  document INTEGER NOT NULL REFERENCES document(id),
  level INTEGER NOT NULL,
  day TEXT NOT NULL,
  until TEXT NOT NULL,
  extra INTEGER NOT NULL DEFAULT 0,            -- interest, flat sum and fee asked for
  file INTEGER NOT NULL DEFAULT 0,
  at TEXT NOT NULL
);
CREATE INDEX reminder_document ON reminder (document, level);

-- A month on its way to the tax advisor.
CREATE TABLE month (
  id INTEGER PRIMARY KEY,
  month TEXT NOT NULL UNIQUE,                  -- 2026-03
  files TEXT NOT NULL DEFAULT '[]',
  sent_to TEXT NOT NULL DEFAULT '',
  handed_at TEXT NOT NULL DEFAULT '',
  at TEXT NOT NULL
);

-- What a movement has no paper for, and nobody will find one: said once, never asked again.
CREATE TABLE lost_paper (
  id INTEGER PRIMARY KEY,
  entry INTEGER NOT NULL UNIQUE REFERENCES entry(id),
  reason TEXT NOT NULL DEFAULT '',
  at TEXT NOT NULL
);

-- How far each shared mailbox is read. Not logged: it can be worked out again.
CREATE TABLE x_mailbox (
  address TEXT PRIMARY KEY,
  valid INTEGER NOT NULL DEFAULT 0,
  uid INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE x_mail (id TEXT PRIMARY KEY, at TEXT NOT NULL);
