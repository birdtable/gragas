package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// treesMade are the test files that make a Tree themselves: only newTree may,
// because it closes what it makes.
func treesMade(files map[string]string) []string {
	var made []string
	for name, text := range files {
		if name != "main_test.go" && strings.Contains(text, "hostfs."+"Tree{") {
			made = append(made, name)
		}
	}
	slices.Sort(made)
	return made
}

// TestNoTestMakesATreeItDoesNotClose: a Tree holds each folder it opened until
// it is closed, and Windows removes no folder that is held.
func TestNoTestMakesATreeItDoesNotClose(t *testing.T) {
	t.Parallel()
	bad := map[string]string{"one_test.go": "tree := &hostfs." + "Tree{}", "main_test.go": "tr := &hostfs." + "Tree{}"}
	if got := treesMade(bad); !slices.Equal(got, []string{"one_test.go"}) {
		t.Errorf("a test file that makes a Tree: %v, want one_test.go", got)
	}
	names, err := filepath.Glob("*_test.go")
	if err != nil || len(names) == 0 {
		t.Fatalf("the test files: %v, %v", names, err)
	}
	files := map[string]string{}
	for _, name := range names {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = string(data)
	}
	if got := treesMade(files); len(got) != 0 {
		t.Errorf("%v make a Tree themselves: take newTree's, which the test closes", got)
	}
}
