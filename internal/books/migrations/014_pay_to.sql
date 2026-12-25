-- Which account a bill is paid to, where it names another one than the contact: {"iban", "not"}, what a person
-- picked and what they saw beside it.
ALTER TABLE expense ADD COLUMN pay_to TEXT NOT NULL DEFAULT '{}';
