package model

// StoreFile is one file of a rulebook as the store takes it: its name, which
// says which file a refusal is about and, as its base name before ".jsonl",
// the table its lines are rows of, and its bytes. The store opens no file and
// takes no path: the Tree adapter listed and judged the files, and what they
// hold is handed over.
type StoreFile struct {
	Name string
	Data []byte
	// From are the files Data is joined from, in its order, none for a file
	// handed as it is: a finding is said at their lines (Place).
	From []FileLines
}

// FileLines is how many lines of a joined StoreFile one file gave it, and the
// file's path under the rulebook's folder.
type FileLines struct {
	Path  string
	Lines int
}

// Place is the file and the line that line n of f, counted from 1, stands on.
func (f StoreFile) Place(n int) (string, int) {
	left := n
	for _, p := range f.From {
		if left <= p.Lines {
			return p.Path, left
		}
		left -= p.Lines
	}
	return f.Name, n
}
