-- The logos of companies, from their websites. A row without a picture says that there is none.
CREATE TABLE x_logo (
  id INTEGER PRIMARY KEY,
  domain TEXT NOT NULL UNIQUE,
  mime TEXT NOT NULL DEFAULT '',
  data BLOB NOT NULL DEFAULT x'',
  -- When it is time to look again.
  until TEXT NOT NULL
);
