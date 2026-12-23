package coreapi_test

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// otherHash is a made-up list that holds none of the names used here.
func otherHash() string { return hashOf("elsewhere") }

// hashOf is a list that holds word alone, by its hash.
func hashOf(word string) string { return digest.Hex([]byte(word)) + "\n" }

// TestAnUpgradesHintGivesNoLineThatHoldsAListedName: the line that adds a
// plugin the lock does not hold is given whole or not at all, and the words in
// its place say why. A list that holds no word of the line changes nothing.
//
// Risk: a person pastes a line that says <name>, or the line says the name.
// Planted: the hint made with no mask; the path asked whole alone, so a name
// after an escape is missed.
func TestAnUpgradesHintGivesNoLineThatHoldsAListedName(t *testing.T) {
	t.Parallel()
	const words = "gragas plugin add <folder>, the folder of the plugin: its path holds a name on the names list, so the line is not given"
	for name, c := range map[string]struct{ source, plugin, list, bare string }{
		"in the source":         {"/work/" + madeUpName, "standin", madeUpHash(), "gragas plugin add /work/" + madeUpName + "/standin/1.1.0"},
		"in the plugin's name":  {"/work/src", madeUpName, madeUpHash(), "gragas plugin add /work/src/" + madeUpName + "/1.1.0"},
		"in two of its words":   {"/work/zorb quux", "standin", "zorb quux\n", "gragas plugin add '/work/zorb quux/standin/1.1.0'"},
		"over the line's words": {"/work/src", "standin", "plugin add /work\n", "gragas plugin add /work/src/standin/1.1.0"},
		"after an escape":       {"/work/\u202e" + madeUpName, "standin", madeUpHash(), ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			hint := func(list string) string {
				w := porttest.NewWorld(t)
				files := map[string]string{}
				for p, data := range upBundle("1.1.0", grantsNew) {
					files[c.plugin+"/1.1.0/"+p] = data
				}
				w.Seed(c.source, files)
				ask := upAsk(w.Seed("/work/empty", map[string]string{"keep": "k"}), "gragas plugin upgrade", "up-r")
				if list != "" {
					w.SeedOutside("/names", list)
					ask.NamesFile = "/names"
				}
				change, r, err := coreapi.PluginUpgradeFrom(t.Context(), w.Ports(), c.source, c.plugin, ask)
				if err != nil || r == nil || change != nil {
					t.Fatalf("under %q: change %v, refusal %v, %v; want a refusal", list, change != nil, r, err)
				}
				if list == c.list && strings.Contains(r.Observed(), madeUpName) {
					t.Errorf("the refusal says the name: %q", r.Observed())
				}
				return r.Hint()
			}
			if got := hint(c.list); got != words {
				t.Errorf("under the list the next line is %q, want %q", got, words)
			}
			bare := hint("")
			if c.bare != "" && bare != c.bare {
				t.Errorf("with no list the next line is %q, want %q", bare, c.bare)
			}
			if got := hint(otherHash()); got != bare {
				t.Errorf("under another list the next line is %q, want %q", got, bare)
			}
		})
	}
}

// TestATypedPluginIsMaskedBeforeItIsEscaped: what was typed in place of
// <name>@<version> is masked as it was typed.
//
// Risk: a name after a character the screen does not show joins its escape and
// is not found. Planted: the ref escaped first.
func TestATypedPluginIsMaskedBeforeItIsEscaped(t *testing.T) {
	t.Parallel()
	const rest = " is not <name> or <name>@<version> of a plugin"
	for ref, want := range map[string]string{
		"\u202e" + madeUpName:            "<name>" + rest,
		"standin@\u202e" + madeUpName:    "standin@<name>" + rest,
		"\u202e" + madeUpName + "@1.0.0": "<name>@1.0.0" + rest,
	} {
		w := porttest.NewWorld(t)
		w.SeedOutside("/names", madeUpHash())
		ask := upAsk(w.Seed("/work/repo", map[string]string{"keep": "k"}), "gragas plugin upgrade", "up-r")
		for file, want := range map[string]string{noList: model.Shown(ref) + rest, "/names": want} {
			ask.NamesFile = file
			_, r, err := coreapi.PluginUpgradeFrom(t.Context(), w.Ports(), "/work/src", ref, ask)
			if err != nil || r == nil || r.Word() != model.Usage || r.Observed() != want {
				t.Errorf("list %q: %v, %v; want %q", file, r, err, want)
			}
		}
	}
}

// brokenAdd is an add that is refused by a word of a file that holds the
// listed name behind an escape.
type brokenAdd struct {
	files map[string]string // over the bundle's own
	lock  string
	is    error
	says  string // the words around the name, under the list
}

// brokenAdds are the refusals of a bundle and of a lock that quote free text.
func brokenAdds() map[string]brokenAdd {
	const tipped = `\u202e` + madeUpName
	manifest := func(more string) map[string]string {
		return map[string]string{"manifest.json": strings.Replace(string(listManifest("standin", "1.0.0")), `"needs": []`, `"needs": [], `+more, 1)}
	}
	return map[string]brokenAdd{
		"a manifest's key written twice": {files: manifest(`"` + tipped + `": 1, "` + tipped + `": 2`), is: port.ErrManifest, says: `manifest.json of standin 1.0.0 is not one JSON document: canon: duplicate key at byte`},
		"a manifest's own key":           {files: manifest(`"` + tipped + `": 1`), is: port.ErrManifest, says: "manifest.json of standin 1.0.0: /<name> is not a member of this message"},
		"a manifest's key with a slash":  {files: manifest(`"a/` + madeUpName + `": 1`), is: port.ErrManifest, says: "manifest.json of standin 1.0.0: /<name> is not a member of this message"},
		"two paths that clash":           {files: map[string]string{"testdata/\u202e" + madeUpName: "a", "testdata/\u202e" + madeUpName + "/b": "b"}, is: port.ErrDigest, says: "the bundle of standin 1.0.0 holds testdata/<name> and testdata/<name>/b, which one folder"},
		"a path that is not clean":       {files: map[string]string{"\u202e" + madeUpName + "/../b": "a"}, is: port.ErrDigest, says: "the bundle of standin 1.0.0 holds <name>/../b, which is not a clean path"},
		"a lock's key written twice":     {lock: `{"` + tipped + `":1,"` + tipped + `":2}`, is: fs.ErrInvalid, says: "the plugin lock is not one this gragas reads: it is not one JSON document: canon: duplicate key at byte"},
		"a lock's own key":               {lock: `{"contract":3,"plugins":[],"` + tipped + `":1}`, is: fs.ErrInvalid, says: "the plugin lock is not one this gragas reads: /<name> is not a member of this message"},
		"a lock's name of a zero-led version": {lock: `{"contract":3,"plugins":[{"name":"` + tipped + `","version":"01.0.0","source":"local","digest":"x"}]}`, is: fs.ErrInvalid,
			says: `plugin <name>'s version "01.0.0" has a leading zero, so it cannot be ordered: remove the entry and the folder plugins/<name>/01.0.0,`},
	}
}

// addBroken is the refusal of c's add under list.
func addBroken(t *testing.T, c brokenAdd, list string) error {
	t.Helper()
	w := porttest.NewWorld(t)
	tree := map[string]string{"keep": "k"}
	if c.lock != "" {
		tree[pluginbundle.PluginLockPath] = c.lock
	}
	ask := addAsk(w.Seed("/work/repo", tree), "run-1")
	ask.Bounds = pluginbundle.DefaultBounds()
	files := map[string]string{"plugin.wasm": string(listWasm()), "manifest.json": string(listManifest("standin", "1.0.0"))}
	maps.Copy(files, c.files)
	ask.Files = nil
	for _, p := range slices.Sorted(maps.Keys(files)) {
		ask.Files = append(ask.Files, model.File{Path: p, Data: []byte(files[p])})
	}
	if list != "" {
		w.SeedOutside("/names", list)
		ask.Ask.NamesFile = "/names"
	}
	change, r, err := coreapi.PluginAdd(t.Context(), w.Ports(), ask)
	if err == nil || r != nil || change != nil {
		t.Fatalf("change %v, refusal %v, %v; want an error", change != nil, r, err)
	}
	return err
}

// TestARefusalOfABundleHidesAListedNameBehindAnEscape: each refusal of a
// bundle and of a lock that quotes a file's own text masks it as it was read,
// through every step that wraps it, and the words around it stand. With no list
// and with another one the refusal is the same.
//
// Risk: a listed name that follows an escaped character is said. Planted: the
// words masked once they are escaped; the wrapper's text left as it was made.
func TestARefusalOfABundleHidesAListedNameBehindAnEscape(t *testing.T) {
	t.Parallel()
	for name, c := range brokenAdds() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			bare := addBroken(t, c, "").Error()
			if !strings.Contains(bare, madeUpName) {
				t.Fatalf("the refusal quotes no name to hide: %q", bare)
			}
			if got := addBroken(t, c, otherHash()).Error(); got != bare {
				t.Errorf("under another list %q, want %q", got, bare)
			}
			err := addBroken(t, c, madeUpHash())
			if got := err.Error(); strings.Contains(got, madeUpName) || !strings.Contains(got, c.says) {
				t.Errorf("under the list %q, want %q in it", got, c.says)
			}
			if !errors.Is(err, c.is) {
				t.Errorf("under the list %v does not match %v", err, c.is)
			}
		})
	}
}

// TestATypedFolderThatIsRefusedHidesAListedName: the folder a person typed is
// named in the errors met before a plan is made, with its listed name hidden.
//
// Risk: an error returned before the plan says the name. Planted: the add's
// and the upgrade's first errors handed on as they are.
func TestATypedFolderThatIsRefusedHidesAListedName(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		folder string
		run    func(port.Ports, string, model.ChangeAsk) (*coreapi.Change, *model.Refusal, error)
	}{
		"the add": {"/" + madeUpName, func(p port.Ports, dir string, ask model.ChangeAsk) (*coreapi.Change, *model.Refusal, error) {
			return coreapi.PluginAddFrom(t.Context(), p, dir, ask)
		}},
		"the upgrade": {"/work/" + madeUpName, func(p port.Ports, dir string, ask model.ChangeAsk) (*coreapi.Change, *model.Refusal, error) {
			return coreapi.PluginUpgradeFrom(t.Context(), p, dir, "standin", ask)
		}},
	} {
		w := porttest.NewWorld(t)
		w.SeedOutside("/names", madeUpHash())
		w.Seed(c.folder, map[string]string{"keep": "k", "standin/keep": "k"})
		ask := upAsk(w.Seed("/work/repo", map[string]string{"keep": "k"}), "gragas plugin", "run-1")
		for list, hidden := range map[string]bool{noList: false, "/names": true} {
			ask.NamesFile = list
			change, r, err := c.run(w.Ports(), c.folder, ask)
			if change != nil || r != nil || err == nil {
				t.Fatalf("%s, list %q: change %v, refusal %v, %v; want an error", name, list, change != nil, r, err)
			}
			if strings.Contains(err.Error(), madeUpName) == hidden {
				t.Errorf("%s, list %q: %q", name, list, err)
			}
		}
	}
}

// TestAFolderThatIsNoPluginsIsRefusedAsItWasTyped: the last two names of the
// folder are a plugin's only in the form of one, so a name behind an escape
// never reaches the bundle's judge, which would say it escaped, where the list
// does not find it. The folder is said as it was typed instead. A version with
// a leading zero is a plugin's to the judge, who refuses it by name.
//
// Risk: a listed name in the folder's own path is said. Planted: the names
// taken as they are; the version's form asked with no leading zero.
func TestAFolderThatIsNoPluginsIsRefusedAsItWasTyped(t *testing.T) {
	t.Parallel()
	const is = "is not <name>/<version>: name the version's folder of the plugin"
	for name, c := range map[string]struct {
		folder string
		says   string // with no list
	}{
		"a name behind an escape":       {"/work/\u202e" + madeUpName + "/1.0.0", is},
		"a version behind an escape":    {"/work/standin/\u202e" + madeUpName, is},
		"a version with a leading zero": {"/work/standin/01.0.0", "and the lock installs it as standin 01.0.0"},
	} {
		w := porttest.NewWorld(t)
		w.SeedOutside("/names", madeUpHash())
		w.SeedOutside("/other", otherHash())
		w.Seed(c.folder, map[string]string{"plugin.wasm": string(listWasm()), "manifest.json": string(listManifest("standin", "1.0.0"))})
		ask := upAsk(w.Seed("/work/repo", map[string]string{"keep": "k"}), "gragas plugin add", "run-1")
		for _, list := range []string{"", "/other", "/names"} {
			ask.NamesFile = list
			change, r, err := coreapi.PluginAddFrom(t.Context(), w.Ports(), c.folder, ask)
			if change != nil || r != nil || err == nil {
				t.Fatalf("%s, list %q: change %v, refusal %v, %v; want an error", name, list, change != nil, r, err)
			}
			holds := strings.Contains(c.folder, madeUpName)
			if list == "/names" && holds {
				if strings.Contains(err.Error(), madeUpName) || !strings.Contains(err.Error(), format.MaskedName) {
					t.Errorf("%s, under the list: %q", name, err)
				}
				continue
			}
			if !strings.Contains(err.Error(), c.says) || holds && !strings.Contains(err.Error(), "the folder "+c.folder+" ") {
				t.Errorf("%s, list %q: %q, want %q in it", name, list, err, c.says)
			}
		}
	}
}

// TestARefusalUnderAListThatCannotBeReadSaysTheList: where the list cannot be
// read, the refusal is the list's, and no word of the bundle is said.
//
// Risk: an unread list lets a refusal through. Planted: the refusal handed on.
func TestARefusalUnderAListThatCannotBeReadSaysTheList(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.SeedOutside("/names", "(\n")
	w.Seed("/work/"+madeUpName, map[string]string{"keep": "k"})
	ask := upAsk(w.Seed("/work/repo", map[string]string{"keep": "k"}), "gragas plugin add", "run-1")
	ask.NamesFile = "/names"
	for what, run := range map[string]func() (*coreapi.Change, *model.Refusal, error){
		"the add": func() (*coreapi.Change, *model.Refusal, error) {
			return coreapi.PluginAddFrom(t.Context(), w.Ports(), "/work/"+madeUpName, ask)
		},
		"the upgrade": func() (*coreapi.Change, *model.Refusal, error) {
			return coreapi.PluginUpgradeFrom(t.Context(), w.Ports(), "/work/src", "\u202e"+madeUpName, ask)
		},
	} {
		c, r, err := run()
		if c != nil || r != nil || err == nil || strings.Contains(err.Error(), madeUpName) || !strings.Contains(err.Error(), "the names file") {
			t.Errorf("%s: change %v, refusal %v, %v; want the list's own error", what, c != nil, r, err)
		}
	}
}

// saying is a refusal that quotes one word.
type saying struct{ word string }

func (s *saying) Error() string                 { return "a file says " + model.Shown(s.word) }
func (s *saying) Mask(mask func(string) string) { s.word = mask(s.word) }

// TestASentenceOverTwoErrorsKeepsItsOwnWords: a sentence made over two errors
// that quote nothing is said whole, its own words with them, and masked whole;
// a join of refusals says each of its members apart.
//
// Risk: under any list a refusal loses what its step said. Planted: a sentence
// over two said as its members alone.
func TestASentenceOverTwoErrorsKeepsItsOwnWords(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.SeedOutside("/names", madeUpHash())
	w.SeedOutside("/other", otherHash())
	w.SeedOutside("/unread", "(\n")
	tipped := func() error { return &saying{"\u202e" + madeUpName} }
	for name, c := range map[string]struct {
		err  func() error
		want string
	}{
		"over a plain error": {func() error { return fmt.Errorf("%w: the step before: %w", fs.ErrInvalid, errors.New(madeUpName)) }, "<name>"},
		"a join":             {func() error { return errors.Join(tipped(), errors.New(madeUpName+" is said"), tipped()) }, "a file says <name>\n<name>\na file says <name>"},
	} {
		if got := coreapi.MaskedRefusal(w.Ports().Owned, "/names", c.err()).Error(); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
		if got := coreapi.MaskedRefusal(w.Ports().Owned, "/other", c.err()).Error(); got != c.err().Error() {
			t.Errorf("%s, under another list: %q, want %q", name, got, c.err())
		}
		if got := coreapi.MaskedRefusal(w.Ports().Owned, "/unread", c.err()).Error(); !strings.Contains(got, "the names file") || strings.Contains(got, madeUpName) {
			t.Errorf("%s, under a list that cannot be read: %q, want the list's own error", name, got)
		}
	}
}

// TestAnUpgradesRefusalHidesAListedNameBehindAnEscape: each step of an upgrade
// that is refused by a file's own word keeps its words around the masked one:
// the lock, the bundle installed, another version of it and the new bundle.
//
// Risk: a step's sentence holds the refusal's text as it was first made, or
// says the plugin's own name, which can be on the list too. Planted: each
// step's sentence made with fmt.Errorf; its own words not handed to the mask;
// the finished sentence not masked.
func TestAnUpgradesRefusalHidesAListedNameBehindAnEscape(t *testing.T) {
	t.Parallel()
	const tipped, key = "\u202e" + madeUpName, `"\u202e` + madeUpName + `": 1, "programs":`
	const lock, held = pluginbundle.PluginLockPath, "plugins/standin/"
	for name, c := range map[string]struct {
		change func(rulebook, source map[string]string)
		says   string
	}{
		"the lock": {func(b, _ map[string]string) { b[lock] = strings.Replace(b[lock], "{", `{"\u202e`+madeUpName+`":1,`, 1) },
			"find the plugin to upgrade from: decode the plugin lock: the plugin lock is not one this gragas reads: /<name> is not a member of this message"},
		"the bundle installed": {func(b, _ map[string]string) {
			b[held+"1.0.0/testdata/"+tipped], b[held+"1.0.0/Testdata/"+tipped] = "a", "b"
		},
			"standin@1.0.0, and its grants are not compared: the plugin's digest is not the manifest's: the bundle of standin 1.0.0 holds Testdata/<name> and testdata/<name>, which one folder cannot both hold"},
		"another version": {func(b, _ map[string]string) {
			b[held+"0.9.0/manifest.json"] = strings.Replace(b[held+"0.9.0/manifest.json"], `"programs":`, key, 1)
		}, "the lock holds standin 0.9.0, whose kind cannot be told: the plugin's manifest is refused: manifest.json of plugins/standin/0.9.0/manifest.json: /<name> is not a member of this message"},
		"the new bundle": {func(_, src map[string]string) {
			src["standin/1.1.0/manifest.json"] = strings.Replace(src["standin/1.1.0/manifest.json"], `"programs":`, key, 1)
		}, "plan the upgrade: the plugin's manifest is refused: manifest.json of standin 1.1.0: /<name> is not a member of this message"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			refused := func(list string) string {
				w := porttest.NewWorld(t)
				w.Instant(time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC))
				root := w.Seed("/work/repo", map[string]string{"keep": "k"})
				upSource(w, "/work/src", map[string]string{"0.9.0": grantsOld, "1.0.0": grantsOld})
				installUp(t, w, root, "/work/src", "0.9.0", "1.0.0")
				rulebook, source := map[string]string{}, map[string]string{}
				for _, p := range []string{lock, held + "0.9.0/manifest.json", held + "0.9.0/plugin.wasm", held + "1.0.0/manifest.json", held + "1.0.0/plugin.wasm"} {
					rulebook[p] = read(t, w, root, p)
				}
				for p, data := range upBundle("1.1.0", grantsNew) {
					source["standin/1.1.0/"+p] = data
				}
				c.change(rulebook, source)
				w.Seed("/work/new", source)
				ask := upAsk(w.Seed("/work/changed", rulebook), "gragas plugin upgrade", "up-r")
				if list != "" {
					w.SeedOutside("/names", list)
					ask.NamesFile = "/names"
				}
				change, r, err := coreapi.PluginUpgradeFrom(t.Context(), w.Ports(), "/work/new", "standin", ask)
				switch {
				case change != nil || err == nil && r == nil:
					t.Fatal("the upgrade is not refused")
				case r != nil:
					return r.Observed()
				}
				return err.Error()
			}
			bare := refused("")
			if !strings.Contains(bare, model.Shown(tipped)) {
				t.Fatalf("the refusal quotes no name to hide: %q", bare)
			}
			if got := refused(otherHash()); got != bare {
				t.Errorf("under another list %q, want %q", got, bare)
			}
			if got := refused(madeUpHash()); strings.Contains(got, madeUpName) || !strings.Contains(got, c.says) {
				t.Errorf("under the list %q, want %q in it", got, c.says)
			}
			// the plugin's own name is a word of the steps around it
			own := strings.ReplaceAll(strings.ReplaceAll(bare, "standin@", "<name>@"), "standin", "<name>")
			if got := refused(hashOf("standin")); got != own {
				t.Errorf("under a list with the plugin's name %q, want %q", got, own)
			}
			// and a name over two of their words is found in the finished sentence
			if got := refused("standin[ @/][01]\n"); strings.Contains(got, "standin 1") || strings.Contains(got, "standin@1") || strings.Contains(got, "standin 0") {
				t.Errorf("under a list with a name over two words: %q", got)
			}
		})
	}
}
