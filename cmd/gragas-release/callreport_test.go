package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// holdsTheMark is the first of the Go sources, test files aside, under each
// of roots but the folders skip names, that holds callReportMark, or "".
func holdsTheMark(t *testing.T, roots []string, skip map[string]bool) string {
	t.Helper()
	found := ""
	for _, root := range roots {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			switch {
			case err != nil:
				return err
			case d.IsDir() && skip[filepath.ToSlash(p)]:
				return filepath.SkipDir
			case d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") || found != "":
				return nil
			}
			b, err := os.ReadFile(p)
			if err == nil && strings.Contains(string(b), callReportMark) {
				found = filepath.ToSlash(p)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return found
}

// TestOnlyACallReportStampPutsTheMarkInABinary: the mark verify refuses is the
// name of the file gragas-dev run-gragas stamps as main's callReport, and no
// source of a package gragas can link holds it, so only a stamped binary
// does. Risk: the two names drift and verify refuses nothing, so a binary
// that times its calls and writes a file is released; or a product source
// holds the name and every release is refused. The in-test control is a
// planted source, under a root of its own, which the same walk must find.
func TestOnlyACallReportStampPutsTheMarkInABinary(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile("../gragas-dev/callreport.go")
	if err != nil {
		t.Fatal(err)
	}
	if want := `callReportName = "` + callReportMark + `"`; !strings.Contains(string(b), want) {
		t.Errorf("gragas-dev's callreport.go holds no %s; the mark verify refuses is not the name run-gragas stamps", want)
	}
	plant := t.TempDir()
	write(t, filepath.Join(plant, "p", "p.go"), "package p\n\nconst name = \""+callReportMark+"\"\n")
	if got := holdsTheMark(t, []string{plant}, nil); got == "" {
		t.Fatal("the planted source that holds the mark was not found; the walk is blind")
	}
	if got := holdsTheMark(t, []string{"../../internal", "../gragas"}, map[string]bool{"../../internal/dev": true}); got != "" {
		t.Errorf("%s holds %s, so every binary that links it would be refused as stamped", got, callReportMark)
	}
}
