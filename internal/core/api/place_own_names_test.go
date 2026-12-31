package coreapi_test

import (
	"cmp"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// ownMasked is ownAt under a list that holds the tool's name.
const ownMasked = ".gragas/presets/<name>/project.json"

// TestARefusalOfAProjectsOwnSettingsHidesAListedName: under a list whose one
// line is the tool's name, whole, each refusal of the project's settings file
// has <name> where a word or a part of a path is that name, in init, preset and
// upgrade, and says the rest. An upgrade meets a plugin that is not approved
// before it, and ends on that error itself. Under a list that holds another name each says
// what it says with none.
//
// Risk: the path or the tool of a refusal says a listed name that a list line
// finds only as a word of its own. Planted: each word said as it is.
func TestARefusalOfAProjectsOwnSettingsHidesAListedName(t *testing.T) {
	t.Parallel()
	names := filepath.Join(testenv.TempDir(t), "names")
	own := map[string]string{ownAt: ownText}
	with := func(change func(p *porttest.StandinPlugin)) func(*porttest.World, model.Root) *porttest.StandinPlugin {
		return func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			p := joins(w, root)
			change(p)
			return p
		}
	}
	const mend = "mend " + ownMasked + ", or move it away to do without its settings, then type gragas "
	for name, c := range map[string]struct {
		files     map[string]string
		install   func(*porttest.World, model.Root) *porttest.StandinPlugin
		why, hint string
		// release is the hint of init and upgrade, "" where it is the same,
		// and lacks what they say where that is another thing too.
		release, lacks string
	}{
		"no plugin of the tool": {own, nil,
			"no plugin is installed for <name>, so the file the release places for it cannot be built", "gragas upgrade",
			approveWords, " not approved on this machine, and no file of theirs can be built without them; not shown and not written: .gragas/presets/<name>/<name>.conf"},
		"a plugin not approved": {own, with(func(p *porttest.StandinPlugin) { p.OpenErr = port.ErrNotApproved }), "<name> 1.0.0", "gragas plugin approve standin@1.0.0", approveWords, ""},
		"a setting that would lose a rule": {own, with(func(p *porttest.StandinPlugin) {
			p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) {
				return plugin.BuildResponse{}, &plugin.CallError{Code: plugin.CodeRefused, Message: "it turns 'standin' off"}
			}
		}), ownMasked + " holds a setting that cannot be built into the placed file: ", mend, "", ""},
		"a folder in its place": {map[string]string{ownAt + "/mine": "mine\n"}, joins, ownMasked + " is a folder", mend, "", ""},
	} {
		for command, run := range placersUnder(names, "^standin$\n") {
			if name == "a plugin not approved" && command == "upgrade" {
				continue
			}
			t.Run(name+", "+command, func(t *testing.T) {
				t.Parallel()
				why, hint := c.why, c.hint
				if command != "preset" {
					why, hint = cmp.Or(c.lacks, why), cmp.Or(c.release, hint)
				}
				r := run(t, c.files, c.install)
				if !strings.Contains(r.why, why) || !strings.HasPrefix(r.hint, hint) {
					t.Errorf("says %q, then %q; want %q, then %q", r.why, r.hint, why, hint)
				}
				if strings.Contains(r.why, "standin") {
					t.Errorf("the refusal says the listed name: %q", r.why)
				}
				bare, other := placers()[command](t, c.files, c.install), placersUnder(names, "^zorbquux$\n")[command](t, c.files, c.install)
				if bare.why != other.why || bare.hint != other.hint || bare.word != r.word {
					t.Errorf("under a list of another name: %q, then %q; with none %q, then %q", other.why, other.hint, bare.why, bare.hint)
				}
			})
		}
	}
}

// TestASettingsFileTheLockHoldsHidesAListedName: the refusal of a settings file
// the lock holds as placed says the path and the tool masked, and its hint too.
//
// Risk and planted fault: as TestARefusalOfAProjectsOwnSettingsHidesAListedName.
func TestASettingsFileTheLockHoldsHidesAListedName(t *testing.T) {
	t.Parallel()
	names := filepath.Join(testenv.TempDir(t), "names")
	u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}, spoil: mergesOwn()}
	lock := strings.Replace(presetHolds(t, u, ""), `"tools":[]`, `"tools":[{"digest":"`+digest.Prefixed([]byte(ownText))+`","path":"`+ownAt+`"}]`, 1)
	u.files = map[string]string{upLock: lock, ownAt: ownText}
	u.ask = func(a *coreapi.ProjectAsk) { a.NamesFile = names }
	u.plant = func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
		w.SeedOutside(names, "^standin$\n")
		joins(w, rootOf(t, w))
	}
	_, _, check, change := presetIn(t, u)
	_, checked := check()
	_, changed := change()
	for command, err := range map[string]error{"preset --check": checked, "preset": changed} {
		var r placed
		r.stopped(t, err)
		if r.why != ownMasked+" is where the project keeps its own settings for <name>, and the lock holds it as a file gragas placed" ||
			r.hint != "move "+ownMasked+" away, type gragas preset, then put it back" {
			t.Errorf("%s says %q, then %q", command, r.why, r.hint)
		}
	}
}

// TestASettingsFileThatCannotBeReadHidesAListedName: a disk that fails at the
// settings file ends the run failed, on an error with the path masked.
//
// Planted: the path of that error said as it is.
func TestASettingsFileThatCannotBeReadHidesAListedName(t *testing.T) {
	t.Parallel()
	names := filepath.Join(testenv.TempDir(t), "names")
	tree := placingRelease(t)
	shipsPlugin(t, tree, "standin", places, mergesOwn()...)
	w, root, f := projectInitWorldOf(t, tree, "")
	joins(w, root)
	servedBy(w, root, "other", "1.0.0", "other")
	approvesShipped(w, tree)
	w.SeedOutside(names, "^standin$\n")
	p := w.Ports()
	f.NamesFile, f.Releases = names, coreapi.Releases{Cache: releasesCache, Contracts: p.Schema, Fetch: true}
	p.Tree = &brokenRead{Tree: p.Tree, at: ownAt}
	c, err := coreapi.InitProject(p, root, f, coreapi.Lines{Command: "gragas init --kind project", Applies: "gragas init --kind project --apply", Who: "gragas init"}, "run-1", "v0.0.0-test")
	if err != nil {
		t.Fatal(err)
	}
	out := c.Apply(t.Context(), "")
	if out.Refusal != nil || out.Cause == nil || !strings.Contains(out.Cause.Error(), ownMasked+" could not be read: input/output error") {
		t.Errorf("outcome = %+v, want the run failed on the masked path", out)
	}
}

// TestProjectInitsFileInTheWayHidesAListedName: init's refusal of a file that
// lies where the release places one says its path part by part and the line
// that would go word by word, and its hint keeps the advice. The line to type
// again is init's help where that line holds the name. Under a list that cannot
// be read there is no plan, on a cause that is not ready, and nothing is said of
// the file.
//
// Risk: init says a listed name the same refusal of preset hides, or a person
// types the mask. Planted: init's words said as they are, and its line given
// as it was typed.
func TestProjectInitsFileInTheWayHidesAListedName(t *testing.T) {
	t.Parallel()
	names := filepath.Join(testenv.TempDir(t), "names")
	ended := func(t *testing.T, list, line string) coreapi.Outcome {
		t.Helper()
		tree := placingRelease(t)
		shipsPlugin(t, tree, "standin", places, mergesOwn()...)
		w, _, f := projectInitWorldOf(t, tree, "")
		root := w.Seed("taken", map[string]string{placedAt: "ask zorbquux first\n"})
		joins(w, root)
		servedBy(w, root, "other", "1.0.0", "other")
		approvesShipped(w, tree)
		if list != "" {
			w.SeedOutside(names, list)
			f.NamesFile = names
		}
		p := w.Ports()
		f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: p.Schema, Fetch: true}
		c, err := coreapi.InitProject(p, root, f, coreapi.Lines{Command: line, Applies: line + " --apply", Who: "gragas init"}, "run-1", "v0.0.0-test")
		if err != nil {
			t.Fatal(err)
		}
		return c.Apply(t.Context(), "")
	}
	const line, masked = "gragas init --kind project --from '/src/zorbquux'", ".gragas/presets/<name>/<name>.conf"
	for name, c := range map[string]struct{ list, line, at, gone, again string }{
		"no list":            {"", line, placedAt, `"ask zorbquux first"`, line},
		"another name":       {"^quux$\n", line, placedAt, `"ask zorbquux first"`, line},
		"the tool":           {"^standin$\n", line, masked, `"ask zorbquux first"`, line},
		"a word of the line": {"^zorbquux$\n", line, placedAt, `"ask <name> first"`, "gragas init --help"},
		"both":               {"^standin$\n^zorbquux$\n", line, masked, `"ask <name> first"`, "gragas init --help"},
	} {
		out := ended(t, c.list, c.line)
		if out.Word != model.Refused || out.Refusal == nil {
			t.Fatalf("%s: outcome = %+v, want refused", name, out)
		}
		why, hint := out.Refusal.Observed(), out.Refusal.Hint()
		if !strings.HasPrefix(why, c.at+" ") || !strings.HasSuffix(why, c.gone) || hint != "move "+c.at+" away, or delete it to take the release's, then type "+c.again {
			t.Errorf("%s: says %q, then %q", name, why, hint)
		}
	}
	out := ended(t, "(\n", line)
	said := allSaid(out.Cause)
	if out.Refusal != nil {
		said += out.Refusal.Observed() + out.Refusal.Hint()
	}
	if !errors.Is(out.Cause, coreapi.ErrNotReady) || !strings.Contains(said, "the names file") || strings.Contains(said, "standin") || strings.Contains(said, "zorbquux") {
		t.Errorf("under a list that cannot be read: %s says %q", out.Word, said)
	}
}

// TestARefusedTypedHashHidesAListedName: the hash init refuses is said with
// the names list laid on it whole, before it is cut.
//
// Risk: a listed name typed as a hash is shown, or its first words where the
// cut falls inside it. Planted: the refusal returned as it is.
func TestARefusedTypedHashHidesAListedName(t *testing.T) {
	t.Parallel()
	names := filepath.Join(testenv.TempDir(t), "names")
	long := "t2:" + strings.Repeat("a", 66) + " zorbquux quux"
	for name, c := range map[string]struct{ list, hash string }{
		"a listed word":              {"^zorbquux$\n", "t2:zorbquux"},
		"a listed name over the cut": {"^zorbquux quux$\n", long},
	} {
		w, root, f := projectInitWorldOf(t, placingRelease(t), "")
		w.SeedOutside(names, c.list)
		f.NamesFile, f.ContentHash = names, c.hash
		p := w.Ports()
		f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: p.Schema, Fetch: true}
		_, err := coreapi.InitProject(p, root, f, coreapi.Lines{Command: "gragas init", Applies: "gragas init --apply", Who: "gragas init"}, "run-1", "v0.0.0-test")
		said := allSaid(err)
		if _, refused := errors.AsType[*release.Refused](err); !refused || !strings.Contains(said, "which is no content hash") || strings.Contains(said, "zorbquux") {
			t.Errorf("%s: init says %q, want the hash refused and the name hidden", name, said)
		}
	}
}

// TestARefusedTypedHashUnderAnUnreadListSaysTheListAlone: init judges a typed
// hash before it has a plan, and where it refuses one under a names list that
// cannot be read it ends not ready on the list and says nothing of the hash.
//
// Risk: a word of the line is said with no list read over it. Planted: the
// refusal returned before the list's error.
func TestARefusedTypedHashUnderAnUnreadListSaysTheListAlone(t *testing.T) {
	t.Parallel()
	names := filepath.Join(testenv.TempDir(t), "names")
	ended := func(t *testing.T, list string) error {
		t.Helper()
		w, root, f := projectInitWorldOf(t, placingRelease(t), "")
		if list != "" {
			w.SeedOutside(names, list)
			f.NamesFile = names
		}
		f.ContentHash = "t2:short"
		p := w.Ports()
		f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: p.Schema, Fetch: true}
		_, err := coreapi.InitProject(p, root, f, coreapi.Lines{Command: "gragas init", Applies: "gragas init --apply", Who: "gragas init"}, "run-1", "v0.0.0-test")
		return err
	}
	if said := allSaid(ended(t, "")); !strings.Contains(said, "t2:short") {
		t.Fatalf("with no list init says %q, want the typed hash refused", said)
	}
	err := ended(t, "(\n")
	said := allSaid(err)
	if !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(said, "the names file") || strings.Contains(said, "t2:short") || strings.Contains(said, "content hash") {
		t.Errorf("under a list that cannot be read init says %q", said)
	}
}

// TestAChecksRowGivesNoLineTheNamesListChanges: check's row for settings that
// could not be held says what to type, and leaves it out where the names list
// would hide a word of that line.
//
// Risk: a person types the mask. Planted: the line given under each list.
func TestAChecksRowGivesNoLineTheNamesListChanges(t *testing.T) {
	t.Parallel()
	names := filepath.Join(testenv.TempDir(t), "names")
	const typed = "; type gragas upgrade"
	for list, want := range map[string]string{
		"^zorbquux$\n": "no plugin is installed for standin, so the file the release places for it cannot be built" + typed,
		"^standin$\n":  "no plugin is installed for <name>, so the file the release places for it cannot be built" + typed,
		"^upgrade$\n":  "no plugin is installed for standin, so the file the release places for it cannot be built",
	} {
		in := placedProject{own: "d on\n", install: func(w *porttest.World, _ model.Root) *porttest.StandinPlugin {
			w.SeedOutside(names, list)
			return nil
		}, wrap: func(_ *port.Ports, a *coreapi.ProjectAsk) { a.NamesFile = names }}
		got, _, err := in.check(t)
		if err != nil {
			t.Fatal(err)
		}
		if said := placedSaid(got); !strings.HasSuffix(said, want) || strings.Contains(said, "\n") {
			t.Errorf("under %q check says %q; want one row that ends %q", list, said, want)
		}
	}
}

// TestAChecksRowGivesNoLineToApproveAListedPlugin: a plugin that is not approved
// is said with the line that approves it, and without it where the list holds a
// side of its name@version.
//
// Risk: the row hides the plugin's name and says it in the line. Planted: the line of
// the list read as it stands alone, which parts no word at its @.
func TestAChecksRowGivesNoLineToApproveAListedPlugin(t *testing.T) {
	t.Parallel()
	names := filepath.Join(testenv.TempDir(t), "names")
	const typed = "; type gragas plugin approve standin@1.0.0"
	for list, given := range map[string]bool{"^zorbquux$\n": true, "^standin$\n": false, "^1.0.0$\n": false, "standin\n": false} {
		in := placedProject{own: "d on\n", install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			w.SeedOutside(names, list)
			p := joins(w, root)
			p.OpenErr = port.ErrNotApproved
			// check reads the bundle of a plugin that did not open, for its tool
			w.SeedBundles(string(root), nil)
			return p
		}, wrap: func(_ *port.Ports, a *coreapi.ProjectAsk) { a.NamesFile = names }}
		got, _, err := in.check(t)
		if err != nil {
			t.Fatal(err)
		}
		if said := placedSaid(got); said == "" || strings.HasSuffix(said, typed) != given || !given && strings.Contains(said, "approve ") {
			t.Errorf("under %q check says %q; want the line given: %v", list, said, given)
		}
	}
}
