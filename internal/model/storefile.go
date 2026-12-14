package model

// StoreFile is one file of a rulebook as the store takes it: its name, which
// says which file a refusal is about and, as its base name before ".jsonl",
// the table its lines are rows of, and its bytes. The store opens no file and
// takes no path: the Tree adapter listed and judged the files, and what they
// hold is handed over.
type StoreFile struct {
	Name string
	Data []byte
}
