package audit

// KeptAfter is how many bytes of a line are kept for its next piece, after n
// pieces of it, each piece, none its last.
func KeptAfter(tools []Counting, p, piece string, n int) int {
	forms := compileForms(tools)
	s := &formScan{file: p, forms: forms, done: make([]int, len(forms)), line: 1, seen: map[string]map[int]bool{}, waits: map[[2]int]bool{}}
	for range n {
		s.read(piece, false)
	}
	return len(s.keep)
}

// Short is short, for the row of where it cuts.
func Short(s string) string { return short(s) }

// WholeAsks counts how often the pushed runs of f are asked what they leave out
// in the search for whole runs.
func WholeAsks(f Followed) (asked int) {
	_, pushed := testRuns(f)
	wholes(pushed, func(r testRun) string {
		asked++
		return r.leftOut()
	})
	return asked
}
