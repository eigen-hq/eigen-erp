-- The advance return for the VAT: what a person reported to the tax office, so a later change is noticed.
CREATE TABLE vat_return (
  id INTEGER PRIMARY KEY,
  period TEXT NOT NULL UNIQUE,                 -- 2026-11, or 2026-Q4
  first TEXT NOT NULL,                         -- its first and last day
  last TEXT NOT NULL,
  lines TEXT NOT NULL,                         -- the fields as they were
  sum INTEGER NOT NULL,                        -- what was to be paid, below zero what came back
  asked TEXT NOT NULL DEFAULT '[]',            -- what was to be paid each time it was reported: the sum, after that the difference
  days TEXT NOT NULL DEFAULT '[]',             -- and on which day each time
  settled INTEGER NOT NULL DEFAULT 0,          -- how many of those a person said are paid
  told TEXT NOT NULL,                          -- when it was reported the first time
  at TEXT NOT NULL                             -- and the last time
);
ALTER TABLE transfer ADD COLUMN vat TEXT NOT NULL DEFAULT ''; -- the stretch it pays the VAT for: 2026-11, 2026-Q4, 2027-advance

-- The tax on an invoice belongs to the month the work was done in, also when it was written later.
CREATE INDEX document_taxed ON document (CASE WHEN kind='invoice' AND replaces IS NULL AND coalesce(nullif(doc->>'$.to',''),nullif(doc->>'$.from',''),day)<day THEN coalesce(nullif(doc->>'$.to',''),nullif(doc->>'$.from',''),day) ELSE day END)
  WHERE issued_at<>'';
