package coreapi

// CanonicalLines is canonicalLines, for the tests that state a book as tables.
func CanonicalLines(name string, data []byte) ([]byte, int) { return canonicalLines(name, data) }
