package project_test

// onePin is a pin of one rulebook on one line: entry holds the members of its
// rulebook's entry, and tags the tags the project declares, both as JSON.
func onePin(entry, tags string) string {
	return `{"format":1,"rulebooks":[{` + entry + `}],"tags":[` + tags + `]}` + "\n"
}
