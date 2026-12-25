package coreapi_test

import (
	"errors"
	"maps"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// folderPin makes the project of pinnedWith one that pins the folder source of
// its own repository, and has no lock.
func folderPin(source string) func(map[string]string) {
	return func(f map[string]string) {
		delete(f, ".gragas/lock.json")
		f[".gragas/pin.json"] = `{"format":1,"rulebook":"example","source":"` + source + `","tags":["part:base"]}` + "\n"
	}
}

// heldPorts is the ports of w with b for its bundles, as the program has them.
func heldPorts(w *porttest.World, b *coreapi.PinnedBundles) port.Ports {
	w.Instant(time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC))
	p := w.Ports()
	p.Bundles = b
	return p
}

// added is what add and upgrade of a plugin answer in the folder root.
func added(t *testing.T, p port.Ports, root model.Root, from, names string) map[string]func() (*coreapi.Change, *model.Refusal, error) {
	t.Helper()
	add, up := upAsk(root, "gragas plugin add", "add-1"), upAsk(root, "gragas plugin upgrade", "up-1")
	add.NamesFile, up.NamesFile = names, names
	return map[string]func() (*coreapi.Change, *model.Refusal, error){
		"add": func() (*coreapi.Change, *model.Refusal, error) {
			return coreapi.PluginAddFrom(t.Context(), p, from+"/standin/1.0.0", add)
		},
		"upgrade": func() (*coreapi.Change, *model.Refusal, error) {
			return coreapi.PluginUpgradeFrom(t.Context(), p, from, "standin", up)
		},
	}
}

// TestAPluginIsNotAddedToAProject: a project's plugins are those of the rulebook
// it pins, so an add and an upgrade are refused there, from its root and from a
// folder below, with the way on, and nothing is written. The folder of the
// plugin is not opened: it is one the world does not have.
//
// Risk: a plugin lies in a project and no command reads it. Planted: the
// refusal left out of either command.
func TestAPluginIsNotAddedToAProject(t *testing.T) {
	t.Parallel()
	_, sum := shippedZed()
	inBook := map[string]string{"add": "run the command in the rulebook's folder", "upgrade": "run the command in the rulebook's folder"}
	inRelease := map[string]string{"add": "gragas plugin approve --from-lock", "upgrade": "gragas upgrade"}
	for name, c := range map[string]struct {
		root model.Root
		edit func(map[string]string)
		says string
		next map[string]string
	}{
		"a release":             {"/proj", nil, "pins release 0.9.0 of example", inRelease},
		"a release, from below": {"/proj/sub", nil, "pins release 0.9.0 of example", inRelease},
		"a release, no lock yet": {"/proj", func(f map[string]string) { delete(f, ".gragas/lock.json") },
			"pins release 0.9.0 of example", inRelease},
		"a folder": {"/proj", func(f map[string]string) {
			folderPin("book")(f)
			f["book/"+format.RulebookFile] = "{}\n"
		}, "pins the rulebook in the folder book ", inBook},
		"a folder, from below": {"/proj/sub", func(f map[string]string) {
			folderPin("book")(f)
			f["book/rulebook.yaml"] = "{}\n"
		}, "pins the rulebook in the folder book ", inBook},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, b, _ := pinnedPlugins(t, zedRow(sum), c.edit)
			before := len(w.Writes)
			for command, run := range added(t, heldPorts(w, b), c.root, "/nowhere", "") {
				ch, r, err := run()
				if err != nil || ch != nil || r == nil {
					t.Fatalf("%s: change %v, refusal %v, err %v; want it refused", command, ch != nil, r, err)
				}
				if r.Word() != model.Refused || !strings.Contains(r.Observed(), c.says) || r.Hint() != c.next[command] {
					t.Errorf("%s ended %q, %q, next %q; want it refused, saying %q, next %q", command, r.Word(), r.Observed(), r.Hint(), c.says, c.next[command])
				}
			}
			if got := len(w.Writes); got != before {
				t.Errorf("a refused command wrote %d files", got-before)
			}
		})
	}
}

// TestAPluginIsAddedToARulebook: the folder a project pins is a rulebook's, in
// either form of its file, and has its plugins itself, as a rulebook beside no
// pin and a folder of no project have.
//
// Risk: an author can add no plugin where a project beside the rulebook pins it.
// Planted: every folder below a pin refused.
func TestAPluginIsAddedToARulebook(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		root, below string
		files       map[string]string
	}{
		"the pinned folder, as tables": {"/proj/book", "book", map[string]string{"book/" + format.RulebookFile: "{}\n"}},
		"the pinned folder, as YAML":   {"/proj/book", "book", map[string]string{"book/rulebook.yaml": "{}\n"}},
		"a folder of no project":       {"/plain", "", nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, b, _ := pinnedPlugins(t, nil, func(f map[string]string) {
				folderPin("book")(f)
				f["book/keep"] = "k"
				maps.Copy(f, c.files)
			})
			if c.below == "" {
				w.Seed(c.root, map[string]string{"keep": "k"})
			} else if _, err := w.Ports().Tree.OpenIn("/proj", c.below); err != nil {
				t.Fatal(err)
			}
			w.Seed("/work/standin/1.0.0", bundleSeed())
			root := model.Root(c.root)
			ch, r, err := added(t, heldPorts(w, b), root, "/work", "")["add"]()
			if err != nil || r != nil {
				t.Fatalf("refusal %v, err %v; want the add planned", r, err)
			}
			if out := ch.Apply(t.Context(), ""); out.Word != model.Done {
				t.Fatalf("the add ended %q (%v)", out.Word, out.Cause)
			}
			if _, ok := w.File(root, "plugins/lock.json"); !ok {
				t.Error("the add left no plugins/lock.json in the rulebook's folder")
			}
		})
	}
}

// TestAPluginIsNotAddedWhereThePinCannotBeRead: with a pin or a lock that cannot
// be read nothing says whose plugins are meant, so the command ends on that and
// writes nothing.
//
// Risk: a broken pin makes a project a folder of no project. Planted: the error
// taken for no pin.
func TestAPluginIsNotAddedWhereThePinCannotBeRead(t *testing.T) {
	t.Parallel()
	_, sum := shippedZed()
	for _, file := range []string{".gragas/pin.json", ".gragas/lock.json"} {
		t.Run(file, func(t *testing.T) {
			t.Parallel()
			w, b, _ := pinnedPlugins(t, zedRow(sum), func(f map[string]string) { f[file] = "{" })
			before := len(w.Writes)
			for command, run := range added(t, heldPorts(w, b), "/proj", "/nowhere", "") {
				ch, r, err := run()
				if ch != nil || r != nil || !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), file) {
					t.Errorf("%s: change %v, refusal %v, err %v; want it not ready, naming %s", command, ch != nil, r, err, file)
				}
			}
			if got := len(w.Writes); got != before {
				t.Errorf("the commands wrote %d files", got-before)
			}
		})
	}
}

// TestTheRefusalOfAnAddShowsNoListedName: the folder a project pins is the
// project's word, and is shown without a name on the names list.
//
// Risk: a refusal shows a listed name. Planted: the folder said as it is.
func TestTheRefusalOfAnAddShowsNoListedName(t *testing.T) {
	t.Parallel()
	w, b, _ := pinnedPlugins(t, nil, func(f map[string]string) {
		folderPin("books/" + madeUpName)(f)
		f["books/"+madeUpName+"/"+format.RulebookFile] = "{}\n"
	})
	w.SeedOutside("/names", madeUpName+"\n")
	for command, run := range added(t, heldPorts(w, b), "/proj", "/nowhere", "/names") {
		_, r, err := run()
		if err != nil || r == nil {
			t.Fatalf("%s: refusal %v, err %v; want it refused", command, r, err)
		}
		if said := refusedWith(r, err); strings.Contains(said, madeUpName) || !strings.Contains(said, "books/") {
			t.Errorf("%s says %q, want the folder without the listed name", command, said)
		}
	}
}
