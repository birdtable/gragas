CREATE TABLE IF NOT EXISTS words (
  item_id TEXT NOT NULL CHECK (item_id <> ''),
  word TEXT NOT NULL CHECK (word <> ''),
  occurrences BIGINT NOT NULL CHECK (occurrences > 0),
  PRIMARY KEY (item_id, word)
);
COMMENT ON TABLE words IS E'words are the words of an item''s text, one row a word of an item, for ranked word search.';
COMMENT ON COLUMN words.item_id IS E'the thing the text was read from: what a search returns';
COMMENT ON COLUMN words.word IS E'one word of the item''s text, as the asking context folds it';
COMMENT ON COLUMN words.occurrences IS E'how often the word is in the item''s text';
