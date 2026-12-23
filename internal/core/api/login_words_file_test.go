package coreapi

import (
	"io/fs"
	"os"
	"strings"
	"testing"
)

// LoginWord is the word testdata/login-words.txt holds under key: a path in a
// system's form is a test's input, so a line of a file and never a literal.
func LoginWord(t *testing.T, key string) string {
	t.Helper()
	b, err := fs.ReadFile(os.DirFS("testdata"), "login-words.txt")
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(string(b), "\n") {
		if k, v, ok := strings.Cut(line, "\t"); ok && k == key {
			return v
		}
	}
	t.Fatalf("testdata/login-words.txt holds no %q", key)
	return ""
}
