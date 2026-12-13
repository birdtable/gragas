package model

// StoreFile is one file of a rulebook as the store takes it: its name, only to
// say which file a refusal is about, and its bytes. The store opens no file and
// takes no path: the Tree adapter listed and judged the files, and what they
// hold is handed over.
type StoreFile struct {
	Name string
	Data []byte
}
