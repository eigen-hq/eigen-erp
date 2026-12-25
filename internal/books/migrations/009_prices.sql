-- What the company takes for its work. The list writes itself from the papers that went out; here is only
-- what someone set, or took off it.
CREATE TABLE price (
  id INTEGER PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,                   -- title and unit, the way they are compared
  title TEXT NOT NULL,
  text TEXT NOT NULL DEFAULT '',
  unit TEXT NOT NULL,
  price INTEGER NOT NULL DEFAULT 0,
  vat TEXT NOT NULL DEFAULT '',                -- when it is not what most sales have
  off INTEGER NOT NULL DEFAULT 0,              -- not offered any more
  at TEXT NOT NULL
);
