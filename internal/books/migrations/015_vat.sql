-- The advance return for the VAT: what a person reported to the tax office, so a later change is noticed.
CREATE TABLE vat_return (
  id INTEGER PRIMARY KEY,
  period TEXT NOT NULL UNIQUE,                 -- 2026-11, or 2026-Q4
  first TEXT NOT NULL,                         -- its first and last day
  last TEXT NOT NULL,
  lines TEXT NOT NULL,                         -- the fields as they were
  sum INTEGER NOT NULL,                        -- what was to be paid, below zero what came back
  at TEXT NOT NULL
);

-- The tax on an invoice belongs to the month the work was done in, also when it was written later.
CREATE INDEX document_taxed ON document (CASE WHEN kind='invoice' AND replaces IS NULL AND coalesce(nullif(doc->>'$.to',''),nullif(doc->>'$.from',''),day)<day THEN coalesce(nullif(doc->>'$.to',''),nullif(doc->>'$.from',''),day) ELSE day END)
  WHERE issued_at<>'';
