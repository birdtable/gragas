CREATE TABLE IF NOT EXISTS words (
  item_id TEXT NOT NULL CHECK (item_id <> ''),
  word TEXT NOT NULL CHECK (word <> ''),
  occurrences INTEGER NOT NULL CHECK (occurrences > 0),
  PRIMARY KEY (item_id, word)
) STRICT, WITHOUT ROWID;
