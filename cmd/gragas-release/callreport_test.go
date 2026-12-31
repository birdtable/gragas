package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/repo/repotest"
)

// holdsTheMark is the first of the Go sources, test files aside, under each
// of roots but the folders skip names, that holds callReportMark, or "".
func holdsTheMark(t *testing.T, roots []string, skip map[string]bool) string {
	t.Helper()
	found := ""
	for _, root := range roots {
		for _, e := range repotest.List(t, root, "") {
			p := filepath.Join(root, filepath.FromSlash(e.Path))
			if e.Dir || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") || found != "" || skipped(e.Path, root, skip) {
				continue
			}
			b, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(b), callReportMark) {
				found = filepath.ToSlash(p)
			}
		}
	}
	return found
}

// skipped is whether a folder on the way to the slash path below root is one
// skip names.
func skipped(path, root string, skip map[string]bool) bool {
	for dir := range skip {
		if strings.HasPrefix(filepath.ToSlash(root)+"/"+path, dir+"/") {
			return true
		}
	}
	return false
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
	plant := testenv.TempDir(t)
	write(t, filepath.Join(plant, "p", "p.go"), "package p\n\nconst name = \""+callReportMark+"\"\n")
	if got := holdsTheMark(t, []string{plant}, nil); got == "" {
		t.Fatal("the planted source that holds the mark was not found; the walk is blind")
	}
	if got := holdsTheMark(t, []string{"../../internal", "../gragas"}, map[string]bool{"../../internal/dev": true}); got != "" {
		t.Errorf("%s holds %s, so every binary that links it would be refused as stamped", got, callReportMark)
	}
}
