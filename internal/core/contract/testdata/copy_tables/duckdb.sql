CREATE TABLE IF NOT EXISTS words (
  item_id VARCHAR NOT NULL CHECK (item_id <> ''),
  word VARCHAR NOT NULL CHECK (word <> ''),
  occurrences BIGINT NOT NULL CHECK (occurrences > 0),
  PRIMARY KEY (item_id, word)
);
COMMENT ON TABLE words IS 'words are the words of an item''s text, one row a word of an item, for ranked word search.';
COMMENT ON COLUMN words.item_id IS 'the thing the text was read from: what a search returns';
COMMENT ON COLUMN words.word IS 'one word of the item''s text, as the asking context folds it';
COMMENT ON COLUMN words.occurrences IS 'how often the word is in the item''s text';
