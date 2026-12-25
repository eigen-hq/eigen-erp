-- Which optional lines a customer took who said yes on the phone or by mail. What they chose on their own
-- page stands in their reply.
ALTER TABLE document ADD COLUMN chosen TEXT NOT NULL DEFAULT '[]';

-- What goes with a job besides quotes and invoices: the confirmation of an order, a delivery note.
CREATE TABLE letter (
  id INTEGER PRIMARY KEY,
  document INTEGER NOT NULL REFERENCES document(id),
  kind TEXT NOT NULL,                          -- order, delivery
  day TEXT NOT NULL,
  file INTEGER NOT NULL,
  sent_to TEXT NOT NULL DEFAULT '',            -- empty: it was not mailed
  at TEXT NOT NULL
);
CREATE INDEX letter_document ON letter (document);
