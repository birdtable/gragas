package coreapi_test

import (
	"encoding/json"
	"github.com/birdtable/gragas/internal/core/contract"
	"path"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

const chainRules = "core/base/rules/errors.yaml"

// chainBook is the base fixture's rulebook at identity version declared, with
// the changes of edits made to its errors rules, each old text for its new.
func chainBook(t *testing.T, declared string, edits ...[2]string) map[string]string {
	t.Helper()
	base := filesBelow(t, fixtureBase)
	identity := base[format.IdentityFile]
	if !strings.Contains(identity, "\nversion: 1.2.0\n") {
		t.Fatalf("the fixture's %s no longer declares version 1.2.0", format.IdentityFile)
	}
	rules := base[chainRules]
	for _, e := range edits {
		if !strings.Contains(rules, e[0]) {
			t.Fatalf("%s no longer holds %q", chainRules, e[0])
		}
		rules = strings.Replace(rules, e[0], e[1], 1)
	}
	return fixtureFiles(t, unblocked(t, map[string]string{
		format.IdentityFile: strings.Replace(identity, "\nversion: 1.2.0\n", "\nversion: "+declared+"\n", 1),
		chainRules:          rules,
	}))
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
	added := [2]string{"  - id: base.errors.2\n", "  - id: base.errors.3\n" +
		"    statement: Wrap an error once, where it crosses a boundary.\n" +
		"    strength: should\n    status: active\n    owner: alex\n    origin: authored\n" +
		"    sources:\n      - {ref: outage-note, says: The outage message named no cause., backs: rule}\n" +
		"  - id: base.errors.2\n"}
	reworded := [2]string{"remedy: Return the error you were given.", "remedy: Return the error you were handed, wrapped once."}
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

// TestAReleaseCarriesEveryTrialForward: trials.json of a release keeps what
// the one before listed, a rule whose trial is over included, though the
// bundle lists only the rules on trial now.
func TestAReleaseCarriesEveryTrialForward(t *testing.T) {
	t.Parallel()
	w, ask := ownerWorld(t, "package wrap\n")
	w.Seed(string(ask.Root), chainBook(t, "1.3.0"))
	first := plannedOf(t, w, ask)
	at := slices.IndexFunc(first.Files, func(f model.File) bool { return f.Path == coreapi.FolderTrials })
	if at < 0 {
		t.Fatalf("release %s writes no %s", first.Version, coreapi.FolderTrials)
	}
	over := map[model.RuleID][]string{"base.errors.1": {"1.0.0"}, "go.errors.3": {"1.1.0"}}
	data, err := contract.EncodeTrials(over)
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
	kept[coreapi.FolderTrials] = string(data)
	w.Seed(path.Join(releaseOut, first.Version), kept)
	ask.Previous = path.Join(releaseOut, first.Version)
	w.Seed(string(ask.Root), chainBook(t, "1.3.0", [2]string{"remedy: Return the error you were given.", "remedy: Return the error you were handed."}))
	next := plannedOf(t, w, ask)
	at = slices.IndexFunc(next.Files, func(f model.File) bool { return f.Path == coreapi.FolderTrials })
	if at < 0 {
		t.Fatalf("release %s writes no %s", next.Version, coreapi.FolderTrials)
	}
	got, err := contract.ReadTrials(next.Files[at].Data, contract.Schemas{Check: w.Ports().Schema, Files: w.Ports().Assets})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"1.0.0"}; !slices.Equal(got["base.errors.1"], want) {
		t.Errorf("base.errors.1, off trial, lists %q; want %q", got["base.errors.1"], want)
	}
	if want := []string{"1.1.0", next.Version}; !slices.Equal(got["go.errors.3"], want) {
		t.Errorf("go.errors.3 lists %q; want %q", got["go.errors.3"], want)
	}
}
