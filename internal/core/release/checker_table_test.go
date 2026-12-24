package release_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// inList is a file of a release as its list gives it.
func inList(at, body string) release.Entry {
	return release.Entry{Path: at, Digest: digest.Hex([]byte(body))}
}

// twoChecks are a release's files with two checks among them, and the rows that
// name them.
func twoChecks(t *testing.T) ([]model.CheckerRecord, []release.Entry) {
	t.Helper()
	of := func(body string) string {
		d, err := release.CodeDigest([]model.File{{Path: "index.js", Data: []byte(body)}, {Path: "lib/a.js", Data: []byte("a")}})
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	return []model.CheckerRecord{
		{Name: "no-loops", Tool: "rulebook-checks", Publisher: "@oak", Licence: "MIT", Digest: of("one")},
		{Name: "short-names", Tool: "rulebook-checks", Publisher: "elm", From: "base", Licence: "MIT", Digest: of("two")},
	}, []release.Entry{
		inList("checkers.jsonl", "rows"),
		inList("checkers/no-loops/index.js", "one"), inList("checkers/no-loops/lib/a.js", "a"),
		inList("checkers/short-names/index.js", "two"), inList("checkers/short-names/lib/a.js", "a"),
		inList("rulebook.json", "{}"),
	}
}

func TestACheckerTableAgreesWithTheReleasesFiles(t *testing.T) {
	t.Parallel()
	rows, files := twoChecks(t)
	if err := release.HeldCheckers(rows, files); err != nil {
		t.Errorf("HeldCheckers of a table that agrees: %v", err)
	}
	slices.Reverse(files)
	if err := release.HeldCheckers(rows, files); err != nil {
		t.Errorf("HeldCheckers with the list in another order: %v", err)
	}
	if err := release.HeldCheckers(nil, []release.Entry{inList("rulebook.json", "{}"), inList("docs/checkers/a.md", "a")}); err != nil {
		t.Errorf("HeldCheckers of a release with no checks: %v", err)
	}
}

func TestACheckerTableThatDisagreesIsRefused(t *testing.T) {
	t.Parallel()
	row := func(i int, set func(*model.CheckerRecord)) func([]model.CheckerRecord, []release.Entry) ([]model.CheckerRecord, []release.Entry) {
		return func(rows []model.CheckerRecord, files []release.Entry) ([]model.CheckerRecord, []release.Entry) {
			set(&rows[i])
			return rows, files
		}
	}
	more := func(at string) func([]model.CheckerRecord, []release.Entry) ([]model.CheckerRecord, []release.Entry) {
		return func(rows []model.CheckerRecord, files []release.Entry) ([]model.CheckerRecord, []release.Entry) {
			return rows, append(files, inList(at, "more"))
		}
	}
	for name, c := range map[string]struct {
		edit func([]model.CheckerRecord, []release.Entry) ([]model.CheckerRecord, []release.Entry)
		says string
	}{
		"a folder with no row":                     {more("checkers/other/index.js"), `names no check "other"`},
		"a folder that differs from a row by case": {more("checkers/No-Loops/index.js"), `names no check "No-Loops"`},
		"a row with no folder": {func(rows []model.CheckerRecord, files []release.Entry) ([]model.CheckerRecord, []release.Entry) {
			return rows, slices.DeleteFunc(files, func(e release.Entry) bool { return strings.HasPrefix(e.Path, "checkers/no-loops/") })
		}, "holds no folder of it under checkers/"},
		"a file straight under checkers":        {more("checkers/index.js"), "belongs to no check"},
		"a file named checkers":                 {more("checkers"), "belongs to no check"},
		"checkers in other letters":             {more("Checkers/no-loops/more.js"), "spelled so"},
		"a file more in a check's folder":       {more("checkers/no-loops/more.js"), "and its files have sha256:"},
		"a digest that is another check's":      {row(0, func(r *model.CheckerRecord) { r.Digest = digest.Prefixed([]byte("x")) }), "and its files have sha256:"},
		"no digest":                             {row(0, func(r *model.CheckerRecord) { r.Digest = "" }), "and its files have sha256:"},
		"a check taken from another, no digest": {row(1, func(r *model.CheckerRecord) { r.Digest = "" }), "and its files have sha256:"},
		"one name twice": {func(rows []model.CheckerRecord, files []release.Entry) ([]model.CheckerRecord, []release.Entry) {
			return append(rows, rows[0]), files
		}, `names the check "no-loops" twice`},
		"a name of two steps":      {row(0, func(r *model.CheckerRecord) { r.Name = "no/loops" }), "a check's name is"},
		"a name that is a step up": {row(0, func(r *model.CheckerRecord) { r.Name = ".." }), "a check's name is"},
		"a name in capitals":       {row(0, func(r *model.CheckerRecord) { r.Name = "No-Loops" }), "a check's name is"},
		"a device's name":          {row(0, func(r *model.CheckerRecord) { r.Name = "con" }), "a check's name is"},
		"no name":                  {row(0, func(r *model.CheckerRecord) { r.Name = "" }), "a check's name is"},
		"a tool of two steps":      {row(0, func(r *model.CheckerRecord) { r.Tool = "a/b" }), "a tool's name is"},
		"no tool":                  {row(0, func(r *model.CheckerRecord) { r.Tool = "" }), "a tool's name is"},
		"a rulebook of two steps":  {row(1, func(r *model.CheckerRecord) { r.From = "../base" }), "a rulebook's name is"},
		"a publisher with a space": {row(0, func(r *model.CheckerRecord) { r.Publisher = "oak tree" }), "a publisher's name is"},
		"no publisher":             {row(0, func(r *model.CheckerRecord) { r.Publisher = "" }), "a publisher's name is"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rows, files := twoChecks(t)
			err := release.HeldCheckers(c.edit(rows, files))
			refused, ok := errors.AsType[*release.Refused](err)
			if !ok || refused.Cause != release.CheckerBad || !strings.Contains(refused.Msg, c.says) {
				t.Errorf("HeldCheckers = %v, want it refused as %s saying %q", err, release.CheckerBad, c.says)
			}
		})
	}
}
