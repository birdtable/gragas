package coreapi

// CanonicalLines is canonicalLines, for the tests that state a book as tables. No number of theirs is one that
// cannot be written, so a refusal of one is a fault of the test.
func CanonicalLines(name string, data []byte) ([]byte, int) {
	out, n, err := canonicalLines(name, data)
	if err != nil {
		panic(err)
	}
	return out, n
}
