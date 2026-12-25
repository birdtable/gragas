package coreapi_test

import (
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// installingRelease is release version with a plugin of golangci-lint and one
// of other-lint, each with its install line.
func installingRelease(t *testing.T, version, first, second string) map[string]string {
	t.Helper()
	files := upRelease(t, version)
	for tool, pkg := range map[string]string{"golangci-lint": first, "other-lint": second} {
		shipsPlugin(t, files, tool, `"delivery": "none", "extends": false, "wiring": {"install": ["npm", "install", "--save-dev", "`+pkg+`"]}`)
	}
	return files
}

// Planted failure: an upgrade to a release whose plugin manifest is refused
// ends as a failed run, with no way on.
func TestAnUpgradeToARefusedManifestNamesAWayOn(t *testing.T) {
	t.Parallel()
	held := installingRelease(t, "1.0.0", "a@1.0.0", "b@2.0.0")
	next := installingRelease(t, "1.2.0", "a@1.1.0", "b@2.0.0")
	shipsPlugin(t, next, "golangci-lint", `"nothing": true`)
	sum := porttest.TreeSum(held)
	u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", files: map[string]string{pinFile: upPin("1.0.0", sum), upLock: upLockOf("1.0.0", sum, held)},
		plant: func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
			w.SeedFolderRelease(upFrom, "v1.0.0", held)
			w.SeedFolderRelease(upFrom, "v1.2.0", next)
		}}
	w := upWorld(t, u)
	ch, r, err := coreapi.Upgrade(t.Context(), w.Ports(), model.ChangeAsk{Command: "gragas upgrade", Applies: "gragas upgrade --apply", Who: testWho, Run: "dry-run"},
		coreapi.UpgradeAsk{Start: upRepo, PinFile: pinFile, Project: u.asked(w), Line: func(argv []string) (string, error) { return strings.Join(argv, " "), nil }})
	if ch != nil || err != nil || r == nil {
		t.Fatalf("got %v, %+v, %v; want a refusal", ch, r, err)
	}
	if r.Word() != model.Refused || !strings.Contains(r.Hint(), "to mend release 1.2.0") || !strings.Contains(r.Observed(), "plugins/golangci-lint/1.0.0") {
		t.Errorf("ends %s %q with %q", r.Word(), r.Observed(), r.Hint())
	}
}

// spoiledManifest is a tree whose golangci-lint manifest of release 1.2.0 reads
// as data, or fails with err: the copy in the cache after it was held.
type spoiledManifest struct {
	port.Tree
	data []byte
	err  error
}

func (s spoiledManifest) ReadWithin(root model.Root, p string, limit int64, names port.Names) ([]byte, error) {
	got, err := s.Tree.ReadWithin(root, p, limit, names)
	if p == "plugins/golangci-lint/1.0.0/plugin.json" && strings.Contains(string(got), `a@1.1.0`) {
		return s.data, s.err
	}
	return got, err
}

// Planted failure: a file of the cache's copy that changed or cannot be read is
// said as a fault of the release, for its maintainer to mend.
func TestAnUpgradeOverASpoiledCopyDoesNotBlameTheRelease(t *testing.T) {
	t.Parallel()
	held := installingRelease(t, "1.0.0", "a@1.0.0", "b@2.0.0")
	next := installingRelease(t, "1.2.0", "a@1.1.0", "b@2.0.0")
	sum := porttest.TreeSum(held)
	u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", files: map[string]string{pinFile: upPin("1.0.0", sum), upLock: upLockOf("1.0.0", sum, held)},
		plant: func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
			w.SeedFolderRelease(upFrom, "v1.0.0", held)
			w.SeedFolderRelease(upFrom, "v1.2.0", next)
		}}
	for name, c := range map[string]struct {
		spoiled spoiledManifest
		word    model.Word
		hint    string
	}{
		"changed": {spoiledManifest{data: []byte("{}")}, model.Refused, "change nothing in the releases cache"},
		"unread":  {spoiledManifest{err: errors.New("no leave to read")}, model.NotReady, "make the releases cache readable"},
	} {
		w := upWorld(t, u)
		p := w.Ports()
		c.spoiled.Tree = p.Tree
		p.Tree = c.spoiled
		ch, r, err := coreapi.Upgrade(t.Context(), p, model.ChangeAsk{Command: "gragas upgrade", Applies: "gragas upgrade --apply", Who: testWho, Run: "dry-run"},
			coreapi.UpgradeAsk{Start: upRepo, PinFile: pinFile, Project: u.asked(w), Line: func(argv []string) (string, error) { return strings.Join(argv, " "), nil }})
		if ch != nil || err != nil || r == nil {
			t.Fatalf("%s: got %v, %+v, %v; want a refusal", name, ch, r, err)
		}
		if r.Word() != c.word || !strings.Contains(r.Hint(), c.hint) || !strings.Contains(r.Observed(), "the plugin manifests of release 1.2.0") {
			t.Errorf("%s: ends %s %q with %q", name, r.Word(), r.Observed(), r.Hint())
		}
	}
}

// agreedPlan takes the project's history, one line, out of wrote: the digest of
// the plan the yes accepted, and the line's other members.
func agreedPlan(t *testing.T, wrote map[string]string) (plan string, rest map[string]any) {
	t.Helper()
	if err := json.Unmarshal([]byte(wrote[format.ProjectHistoryFile]), &rest); err != nil {
		t.Fatalf("the history is no one line: %v\n%s", err, wrote[format.ProjectHistoryFile])
	}
	plan, _ = rest["plan"].(string)
	delete(rest, "plan")
	delete(wrote, format.ProjectHistoryFile)
	return plan, rest
}

// Planted failure: the plan of an upgrade holds no install line though it is
// given a line maker, reads a side from the other release or takes its tools
// from the other release's rules; or the section changes what the yes writes, or
// is left out of the digest the yes records.
func TestAnUpgradesPlanHoldsTheLinesOfEachReleaseByItsOwnRules(t *testing.T) {
	t.Parallel()
	held := installingRelease(t, "1.0.0", "a@1.0.0", "b@2.0.0")
	next := installingRelease(t, "1.2.0", "a@1.1.0", "b@2.0.0")
	// only the target's rules use other-lint
	const bound = `"bindings": [`
	if !strings.Contains(next[format.RulebookFile], bound) {
		t.Fatal("the stand-in holds no list of bindings written that way")
	}
	next[format.RulebookFile] = strings.Replace(next[format.RulebookFile], bound,
		bound+`{"rule": "std.errors.2", "tool": "other-lint", "key": "k", "target_type": "source", "value": true, "severity": "error", "rung": 1, "run_point": "commit"},`, 1)
	sum := porttest.TreeSum(held)
	// the stand-in's rules are all of part std, and a tool of no rule in force has no line
	pin := strings.Replace(upPin("1.0.0", sum), "part:base", "part:std", 1)
	u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", files: map[string]string{pinFile: pin, upLock: upLockOf("1.0.0", sum, held)},
		plant: func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
			t.Helper()
			w.SeedFolderRelease(upFrom, "v1.0.0", held)
			w.SeedFolderRelease(upFrom, "v1.2.0", next)
		}}
	run := func(line coreapi.LineMaker) (model.Plan, map[string]string) {
		w := upWorld(t, u)
		ch, r, err := coreapi.Upgrade(t.Context(), w.Ports(), model.ChangeAsk{Command: "gragas upgrade", Applies: "gragas upgrade --apply", Who: testWho, Run: "dry-run"},
			coreapi.UpgradeAsk{Start: upRepo, PinFile: pinFile, Project: u.asked(w), Line: line})
		if r != nil || err != nil {
			t.Fatalf("got %+v, %v; want a change", r, err)
		}
		plan, ok := ch.Preview(t.Context())
		if !ok {
			t.Fatalf("the plan was not made: %+v", plan)
		}
		if out := ch.Apply(t.Context(), ""); out.Word != model.Done {
			t.Fatalf("the upgrade ended %+v, want done", out)
		}
		return plan.Plan, upFiles(w)
	}
	with, wrote := run(func(argv []string) (string, error) { return strings.Join(argv, " "), nil })
	without, plain := run(nil)
	i := slices.IndexFunc(with.Sections, func(s model.Section) bool { return s.Title == project.UpgradeInstall })
	if i < 0 {
		t.Fatalf("the plan has no section %q: %+v", project.UpgradeInstall, with)
	}
	want := []string{"npm install --save-dev a@1.1.0", "changed: a 1.0.0 to 1.1.0", "npm install --save-dev b@2.0.0", "added: b 2.0.0"}
	if got := with.Sections[i].Lines; !slices.Equal(got, want) {
		t.Errorf("the section is %q, want %q", got, want)
	}
	if len(without.Sections) != len(with.Sections)-1 {
		t.Errorf("without a line maker the plan has %d sections, with one %d", len(without.Sections), len(with.Sections))
	}
	// the section is part of what the person said yes to, so the yes records
	// another plan, the one shown, and writes nothing else otherwise
	agreed, line := agreedPlan(t, wrote)
	agreedPlain, linePlain := agreedPlan(t, plain)
	if !maps.Equal(wrote, plain) || !reflect.DeepEqual(line, linePlain) {
		t.Errorf("the yes wrote %q and %v with the section, and %q and %v without it", wrote, line, plain, linePlain)
	}
	if agreed != string(with.Digest) || agreedPlain != string(without.Digest) || agreed == agreedPlain {
		t.Errorf("the yes records the plans %q and %q, want those shown, %q and %q, and not one for both", agreed, agreedPlain, with.Digest, without.Digest)
	}
}
