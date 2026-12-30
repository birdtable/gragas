package main

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/host/treepin"
)

// TestTheGateReadsABuiltRelease: over a release that is a package, rulebook.json and rule files
// and no source, the gate takes the rules from those files. An exemption for an active rule stands,
// one for a retired rule is unused, and a path matcher is named by its rule's id, with no file.
// Planted failures: a gate that reads rulebook/ alone says the rule files are not read, and one that
// takes every rule of the package for active keeps the retired rule's exemption.
// Risk: the pin moves to a built release and no rule is read.
func TestTheGateReadsABuiltRelease(t *testing.T) {
	t.Parallel()
	dir := copyGate(t)
	release := filepath.Join(dir, ".tools", "releases", "0123456789abcdef", "c0ffee")
	writeFile(t, filepath.Join(release, "rulebook.json"), `{"version":"1.0.0"}`+"\n")
	writeFile(t, filepath.Join(release, "base", "core", "rules", "errors.jsonl"),
		`{"id":"base.errors.1","strength":"must","status":"active","origin":"migrated","files":["repository","*.go"],"tags":["base"]}`+"\n")
	writeFile(t, filepath.Join(release, "base", "core", "rules", "naming.jsonl"),
		`{"id":"base.naming.2","strength":"must","status":"retired","origin":"migrated","tags":["base"]}`+"\n")
	sum, err := treepin.Tree(release, 100, 1<<24)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, ".gragas", "pin.json"),
		onePin(`"name":"book","source":"https://example.com/book.git","version":"1.0.0"`, `"part:go"`))
	writeFile(t, filepath.Join(dir, ".gragas", "pin-fingerprint"), sum+"\n")
	rewrite(t, dir, project.ExemptionsFile, func(s string) string {
		s = strings.Replace(s, `"rule": "react.client-state.2"`, `"rule": "base.errors.1"`, 1)
		return strings.Replace(s, `"rule": "arch.ports.18"`, `"rule": "base.naming.2"`, 1)
	})
	m := fakeMachine(t, dir)
	m.book = func(d string) (rulesOf, error) { return pinnedBook(d, nil) }
	var o, e bytes.Buffer
	code := runWith(t.Context(), m, []string{"gate", "check", "-C", dir}, &o, &e)
	out := o.String() + e.String()
	for _, want := range []string{
		"arch-ports-18 is unused: base.naming.2 is not an active rule",
		"\nbase.errors.1: scope.paths \"*.go\" starts with *",
	} {
		if code != exitFailed || !strings.Contains(out, want) {
			t.Errorf("exit %d, want %d and %q\n%s", code, exitFailed, want, out)
		}
	}
	for _, not := range []string{"base.errors.1 is not an active rule", "the rule files are not read", "the pinned release is not read"} {
		if strings.Contains(out, not) {
			t.Errorf("the output holds %q\n%s", not, out)
		}
	}
	if _, err := fs.Stat(os.DirFS(release), "rulebook"); err == nil {
		t.Error("the built release holds a rulebook folder, so this test proves nothing")
	}
}

// writeFile writes text to name, with its folders.
func writeFile(t *testing.T, name, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}
