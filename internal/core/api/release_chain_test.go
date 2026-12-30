package coreapi_test

import (
	"encoding/json"
	"path"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const chainRules = "core/base/rules/errors.jsonl"

// chainBook is the base fixture's rulebook at identity version declared, with
// the changes of edits made to its errors rules, each old text for its new.
func chainBook(t *testing.T, declared string, edits ...[2]string) map[string]string {
	t.Helper()
	base := filesBelow(t, fixtureBase)
	identity := base[format.RulebookFile]
	if !strings.Contains(identity, `"version": "1.2.0"`) {
		t.Fatalf("the fixture's %s no longer declares version 1.2.0", format.RulebookFile)
	}
	rules := base[chainRules]
	for _, e := range edits {
		if !strings.Contains(rules, e[0]) {
			t.Fatalf("%s no longer holds %q", chainRules, e[0])
		}
		rules = strings.Replace(rules, e[0], e[1], 1)
	}
	return fixtureFiles(t, overParent(t, unblocked(t, map[string]string{
		"checkers.jsonl": `{"name":"go-analyzers","tool":"golangci-lint","publisher":"alex","licence":"MIT","tests":"wrap_test.go"}` + "\n" +
			`{"name":"wrapcheck-plugin","tool":"golangci-lint","publisher":"alex","licence":"MIT","tests":"testdata"}` + "\n" +
			`{"name":"house-eslint","tool":"eslint","publisher":"alex","licence":"MIT","tests":"no-x.test.js"}` + "\n",
		"checkers/go-analyzers/wrap_test.go": "package wrap\n",
		"checkers/house-eslint/no-x.test.js": "test\n",
		format.RulebookFile: strings.Replace(strings.Replace(identity, `"version": "1.2.0"`, `"version": "`+declared+`"`, 1),
			`"checker_second_reviewer": true`, `"checker_second_reviewer": false`, 1),
		chainRules: rules,
	})))
}

// chainEntries is the changelog.json the release at version wrote, as its
// releases' versions and each release's entries.
func chainEntries(t *testing.T, version string, file string) map[string]json.RawMessage {
	t.Helper()
	var doc struct {
		Releases []struct {
			Version string          `json:"version"`
			Entries json.RawMessage `json:"entries"`
		} `json:"releases"`
	}
	if err := json.Unmarshal([]byte(file), &doc); err != nil {
		t.Fatalf("%s/%s: %v", version, coreapi.FolderChangelog, err)
	}
	out := map[string]json.RawMessage{}
	for _, r := range doc.Releases {
		out[r.Version] = r.Entries
	}
	return out
}

// TestALaterReleaseKeepsTheActionsOfTheReleasesBeforeIt: the book released
// at 1.3.0, then with a rule added (a minor, 1.4.0), then with a remedy
// reworded (a patch, 1.4.1), each from the folder the one before wrote. The
// changelog.json of 1.4.1 holds all three releases, and 1.4.0's entries
// there are the ones 1.4.0 wrote, its consumer actions included.
func TestALaterReleaseKeepsTheActionsOfTheReleasesBeforeIt(t *testing.T) {
	t.Parallel()
	w, ask := ownerWorld(t, "package wrap\n")
	added := [2]string{`{"id":"base.errors.2"`, `{"id":"base.errors.3","statement":"Wrap an error once, where it crosses a boundary.","strength":"should","status":"active","origin":"authored","tags":["base","base.errors"],"sources":[{"ref":"outage-note","says":"The outage message named no cause.","backs":"statement"}]}` + "\n" +
		`{"id":"base.errors.2"`}
	reworded := [2]string{`"remedy":"Return the error you were given."`, `"remedy":"Return the error you were handed, wrapped once."`}
	steps := []struct {
		version, level string
		book           map[string]string
	}{
		{"1.3.0", "", chainBook(t, "1.3.0")},
		{"1.4.0", "minor", chainBook(t, "1.3.0", added)},
		{"1.4.1", "patch", chainBook(t, "1.4.0", added, reworded)},
	}
	written := map[string]string{}
	for _, s := range steps {
		w.Seed(string(ask.Root), s.book)
		keptAsTables(t, w, ask.Root)
		plan := plannedOf(t, w, ask)
		if plan.Version != s.version || plan.Level != s.level {
			t.Fatalf("the release after %q is %s, a %q bump; want %s, a %q bump", ask.Previous, plan.Version, plan.Level, s.version, s.level)
		}
		if err := coreapi.WriteRelease(t.Context(), w.Ports(), releaseOut, plan); err != nil {
			t.Fatalf("WriteRelease %s: %v", s.version, err)
		}
		file, ok := w.File(releaseOut, path.Join(s.version, coreapi.FolderChangelog))
		if !ok {
			t.Fatalf("release %s wrote no %s", s.version, coreapi.FolderChangelog)
		}
		written[s.version] = file
		if got := plan.Bundle.Book.Identity.Version; got != s.version {
			t.Errorf("the bundle of release %s has the identity %s; want the release's version", s.version, got)
		}
		ask.Previous = path.Join(releaseOut, s.version)
	}
	minor := chainEntries(t, "1.4.0", written["1.4.0"])["1.4.0"]
	var entries []model.ChangelogEntry
	if err := json.Unmarshal(minor, &entries); err != nil {
		t.Fatalf("1.4.0's entries: %v", err)
	}
	acted := 0
	for _, e := range entries {
		if e.ConsumerAction != "" {
			acted++
		}
	}
	if acted == 0 {
		t.Fatalf("control: 1.4.0's own entries %s carry no consumer action", minor)
	}
	last := chainEntries(t, "1.4.1", written["1.4.1"])
	for _, v := range []string{"1.3.0", "1.4.0", "1.4.1"} {
		if _, ok := last[v]; !ok {
			t.Errorf("1.4.1's %s holds no release %s; want every release so far", coreapi.FolderChangelog, v)
		}
	}
	if string(last["1.4.0"]) != string(minor) {
		t.Errorf("1.4.1's %s holds 1.4.0's entries as\n%s\nwant the ones 1.4.0 wrote\n%s", coreapi.FolderChangelog, last["1.4.0"], minor)
	}
}

// TestAReleaseCarriesEveryTrialForward: the changelog.json of a release keeps
// the rules each release before it shipped on trial, a rule whose trial is
// over included.
func TestAReleaseCarriesEveryTrialForward(t *testing.T) {
	t.Parallel()
	w, ask := ownerWorld(t, "package wrap\n")
	w.Seed(string(ask.Root), chainBook(t, "1.3.0"))
	keptAsTables(t, w, ask.Root)
	first := plannedOf(t, w, ask)
	before := changelogOf(t, w, first.Files)
	before.Releases[0].OnTrial = []model.RuleID{"base.errors.1"}
	data, err := contract.EncodeChangelog(before)
	if err != nil {
		t.Fatal(err)
	}
	if err := coreapi.WriteRelease(t.Context(), w.Ports(), releaseOut, first); err != nil {
		t.Fatalf("WriteRelease: %v", err)
	}
	kept := map[string]string{}
	for _, f := range first.Files {
		kept[f.Path] = string(f.Data)
	}
	kept[coreapi.FolderChangelog] = string(data)
	w.Seed(path.Join(releaseOut, first.Version), kept)
	ask.Previous = path.Join(releaseOut, first.Version)
	w.Seed(string(ask.Root), chainBook(t, "1.3.0", [2]string{`"remedy":"Return the error you were given."`, `"remedy":"Return the error you were handed."`}))
	keptAsTables(t, w, ask.Root)
	next := plannedOf(t, w, ask)
	got := changelogOf(t, w, next.Files)
	if len(got.Releases) != 2 {
		t.Fatalf("release %s lists %d releases, want 2", next.Version, len(got.Releases))
	}
	if want := []model.RuleID{"base.errors.1"}; !slices.Equal(got.Releases[1].OnTrial, want) {
		t.Errorf("%s lists %q on trial, want %q carried forward", first.Version, got.Releases[1].OnTrial, want)
	}
	if !slices.Contains(got.Releases[0].OnTrial, "go.errors.3") {
		t.Errorf("%s lists %q on trial, want go.errors.3", next.Version, got.Releases[0].OnTrial)
	}
}

// changelogOf is the changelog.json among files.
func changelogOf(t *testing.T, w *porttest.World, files []model.File) model.Changelog {
	t.Helper()
	at := slices.IndexFunc(files, func(f model.File) bool { return f.Path == coreapi.FolderChangelog })
	if at < 0 {
		t.Fatalf("the release writes no %s", coreapi.FolderChangelog)
	}
	log, err := contract.ReadChangelog(files[at].Data, contract.Schemas{Check: w.Ports().Schema, Files: w.Ports().Assets})
	if err != nil {
		t.Fatal(err)
	}
	return log
}
