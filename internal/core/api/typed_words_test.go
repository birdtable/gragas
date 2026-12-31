package coreapi_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestANameAskedForByAnAddressIsNotShown: a command that takes the name of a
// part, a plugin, a digest or an entity says of an address with a login that
// it is not shown, in its error and its document, and of any other word what
// was typed. Planted failure: the word printed as it came.
func TestANameAskedForByAnAddressIsNotShown(t *testing.T) {
	t.Parallel()
	for word, want := range map[string]string{"https://someone:made-up@host.example/r": "(not shown)", "no-such": "no-such"} {
		says := map[string]string{}
		pw := newProveWorldOf(t, proveBookValue(), nil)
		ask := proveAsk(pw.root, true)
		ask.Only = []string{"go.errors.1", word}
		_, err := coreapi.Prove(t.Context(), pw.ports, ask)
		if !errors.Is(err, coreapi.ErrNotInBook) {
			t.Errorf("prove of %s: %v, want ErrNotInBook", word, err)
		}
		says["prove"] = refusedWith(nil, err)

		w, b := approveWorld(t)
		_, err = coreapi.ShowPlugin(t.Context(), b, w.Ports().Trust, nil, "r", word)
		says["plugin approve"] = refusedWith(nil, err)
		_, err = coreapi.PluginApprove(t.Context(), withBundles(w.Ports(), b), "r", "alpha", model.Digest(word))
		says["plugin approve --digest"] = refusedWith(nil, err)

		w.SeedAssets(map[string]string{path.Join(contract.SchemaDir, "v3", "entity-rule.schema.json"): "{}"})
		got, err := coreapi.ContractFields(w.Ports(), "", word)
		if err != nil || got.Usage == "" || got.Entity != want {
			t.Errorf("contract fields of %s: %+v, %v, want a usage of the entity %s", word, got, err, want)
		}
		says["contract fields"] = got.Usage
		for name, said := range says {
			if !strings.Contains(said, want) || strings.Contains(said, "made-up") {
				t.Errorf("%s of %s says %q, want it to say %s", name, word, said, want)
			}
		}
	}
}

// TestADocumentIsNamedByNoAddress: contract validate names a file that is not
// there, and one it read, as typed, and never by an address with a login, one
// with no scheme too. The cause of an error stays. Planted failures: the
// file's name printed as typed, and the system's error with the path in it.
func TestADocumentIsNamedByNoAddress(t *testing.T) {
	t.Parallel()
	for _, typed := range []string{"https://someone:made-up@host.example/r", "someone:made-up@host.example/r.json", "/none/r.json"} {
		p := porttest.NewWorld(t).Ports()
		dir, _ := path.Split(typed)
		p.Tree = typedAs{Tree: p.Tree, typed: dir, at: ""}
		_, err := coreapi.ContractValidate(p, typed, "")
		if err == nil || strings.Contains(err.Error(), "made-up") || !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: %v, want an error that no file is there, without a login", typed, err)
		}
		if err != nil && strings.Contains(err.Error(), "name a file here, never an address") != strings.Contains(typed, "@") {
			t.Errorf("%s: %v, want what to name instead for an address alone", typed, err)
		}
	}
	const typed = "https://someone:made-up@host.example/r"
	w := porttest.NewWorld(t)
	p := w.Ports()
	dir, _ := path.Split(typed)
	p.Tree = typedAs{Tree: p.Tree, typed: dir, at: w.Seed("/book", map[string]string{"r": "{}"})}
	got, err := coreapi.ContractValidate(p, typed, "")
	if err != nil || !strings.Contains(got.Usage, "the kind of (not shown) cannot be told") {
		t.Errorf("a file that is there: %+v, %v, want its kind asked for without its name", got, err)
	}
}

// TestAReleasesFoldersNameNoAddress: a release refused for the folder it is
// written in, for its package file, or for a checker's name or folder does not
// repeat an address with a login, one with no scheme too, and names any other
// as typed. Planted failures: each value printed as typed, the package file by
// the end of its address, and the system's error with the path in it.
func TestAReleasesFoldersNameNoAddress(t *testing.T) {
	t.Parallel()
	const word = "made-up"
	for _, typed := range []string{"https://someone:made-up@host.example/r", "https://someone:made-up@host.example", "someone:made-up@host.example/r", "/none/made-up"} {
		dir, name := path.Dir(typed), path.Base(typed)
		for flag, change := range map[string]func(*coreapi.OwnerInputs) string{
			"--releases": nil,
			"--checker": func(in *coreapi.OwnerInputs) string {
				in.Checkers = []coreapi.OwnerFolder{{Name: "extra", Dir: typed}}
				return typed
			},
			"--checker, by its name": func(in *coreapi.OwnerInputs) string {
				in.Checkers = []coreapi.OwnerFolder{{Name: typed, Dir: ownerESLint}}
				return ""
			},
			"--go-analyzers":          func(in *coreapi.OwnerInputs) string { in.GoAnalyzers = typed; return typed },
			"--package":               func(in *coreapi.OwnerInputs) string { in.Package = coreapi.OwnerFile{Dir: dir, Name: name}; return dir },
			"--package, not one name": func(in *coreapi.OwnerInputs) string { in.Package.Name = typed; return "" },
		} {
			w, ask := ownerWorld(t, "package wrap\n")
			p := w.Ports()
			var err error
			if change == nil {
				p.Tree = typedAs{Tree: p.Tree, typed: typed}
				_, err = coreapi.ReleasesFolder(p, typed)
			} else {
				p.Tree = typedAs{Tree: p.Tree, typed: change(&ask.Inputs)}
				_, err = coreapi.PlanRelease(t.Context(), p, ask)
			}
			if said := refusedWith(nil, err); said == "" || strings.Contains(said, word) != (typed == "/none/made-up") {
				t.Errorf("%s %s says %q, want a refusal that names a path and no address", flag, typed, said)
			}
		}
	}
}

// failsBelow is a tree and a remote whose answer to one step on the folder at
// is a disk's error, which names the folder as it was typed.
type failsBelow struct {
	port.Tree
	port.Remote
	typed, step string
	at          model.Root
	lists       int
}

func (f *failsBelow) fail(step string) error {
	if step != f.step {
		return nil
	}
	return fmt.Errorf("the step failed: %w", &fs.PathError{Op: "open", Path: f.typed + "/index.js", Err: fs.ErrPermission})
}

func (f *failsBelow) Open(dir string) (model.Root, error) {
	if dir == f.typed {
		return f.at, nil
	}
	return f.Tree.Open(dir)
}

func (f *failsBelow) List(root model.Root, dir string, scope model.Scope) ([]model.Entry, error) {
	if root == f.at {
		f.lists++
		if err := f.fail(fmt.Sprintf("list %d", f.lists)); err != nil {
			return nil, err
		}
	}
	return f.Tree.List(root, dir, scope)
}

func (f *failsBelow) Read(root model.Root, p string) ([]byte, error) {
	if err := f.fail("read"); err != nil && root == f.at {
		return nil, err
	}
	return f.Tree.Read(root, p)
}

func (f *failsBelow) ReadWithin(root model.Root, p string, max int64, names port.Names) ([]byte, error) {
	if err := f.fail("read within"); err != nil && root == f.at {
		return nil, err
	}
	return f.Tree.ReadWithin(root, p, max, names)
}

func (f *failsBelow) Within(root model.Root, abs string) (string, error) {
	if err := f.fail("within"); err != nil {
		return "", err
	}
	return f.Tree.Within(root, abs)
}

func (f *failsBelow) SumFiles(ctx context.Context, root model.Root) (model.TreeSum, error) {
	if err := f.fail("sum"); err != nil && root == f.at {
		return model.TreeSum{}, err
	}
	return f.Remote.SumFiles(ctx, root)
}

// ownerExtra is a checker folder given beside the ones --checkers holds.
const ownerExtra = "/owner/extra"

// TestACheckerFolderThatOpensAndCannotBeReadIsNamedAsTyped: a checker's folder
// that is there and then can't be listed, read or summed is named with the
// system's error where it is a path, and is not repeated where it is an
// address, by the error neither: the cause alone is said. Planted failure: the
// error of each step printed as it came.
func TestACheckerFolderThatOpensAndCannotBeReadIsNamedAsTyped(t *testing.T) {
	t.Parallel()
	for typed, shown := range map[string]bool{"https://someone:made-up@host.example/r": false, "someone:made-up@host.example/r": false, "/none/made-up": true} {
		for _, step := range []string{"list 1", "list 2", "read", "sum"} {
			w, ask := ownerWorld(t, "package wrap\n")
			p := w.Ports()
			f := &failsBelow{Tree: p.Tree, Remote: p.Remote, typed: typed, step: step, at: model.Root(w.Seed(ownerExtra, map[string]string{"index.js": "export default {}\n"}))}
			p.Tree, p.Remote = f, f
			ask.Inputs.Checkers = []coreapi.OwnerFolder{{Name: "extra", Dir: typed}}
			_, err := coreapi.PlanRelease(t.Context(), p, ask)
			if !errors.Is(err, fs.ErrPermission) || strings.Contains(err.Error(), "made-up") != shown {
				t.Errorf("%s fails below %s: %v, want the cause, and the folder named: %t", step, typed, err, shown)
			}
		}
	}
}

// TestAFolderThatOpensAndCannotBeReadIsNamedAsTyped: the same of each other
// command that reads a folder a person typed: a plugin's, the source of an
// upgrade and the release before. Planted failure: the error of each step
// printed as it came.
func TestAFolderThatOpensAndCannotBeReadIsNamedAsTyped(t *testing.T) {
	t.Parallel()
	const bundle = "/work/repo/vendor/standin/1.0.0"
	type command struct {
		at    model.Root
		steps []string
		run   func(ctx context.Context, root model.Root, p port.Ports, typed string) string
	}
	upgrade := func(ref string) func(context.Context, model.Root, port.Ports, string) string {
		return func(ctx context.Context, root model.Root, p port.Ports, typed string) string {
			_, r, err := coreapi.PluginUpgradeFrom(ctx, p, typed, ref, upAsk(root, "gragas plugin upgrade", "up-x"))
			return refusedWith(r, err)
		}
	}
	for name, c := range map[string]command{
		"plugin add": {bundle, []string{"within", "list 1", "read within"}, func(ctx context.Context, root model.Root, p port.Ports, typed string) string {
			_, r, err := coreapi.PluginAddFrom(ctx, p, typed, addAsk(root, "run-x").Ask)
			return refusedWith(r, err)
		}},
		"plugin upgrade":            {"/work/src", []string{"list 1", "list 2", "read within", "within"}, upgrade("standin")},
		"plugin upgrade, a version": {"/work/src", []string{"list 1", "read within", "within"}, upgrade("standin@1.1.0")},
		"plugin test": {bundle, []string{"read", "list 1", "list 2"}, func(ctx context.Context, _ model.Root, p port.Ports, typed string) string {
			_, err := coreapi.PluginTest(ctx, p, typed, nil)
			return refusedWith(nil, err)
		}},
	} {
		for typed, shown := range map[string]bool{"https://someone:made-up@host.example/r": false, "someone:made-up@host.example/r": false, "/none/made-up": true} {
			for _, step := range c.steps {
				w := porttest.NewWorld(t)
				w.Seed(bundle, bundleSeed())
				upSource(w, "/work/src", map[string]string{"1.1.0": grantsNew})
				root := w.Seed("/work/repo", map[string]string{"keep": "k"})
				p := w.Ports()
				p.Tree = &failsBelow{Tree: p.Tree, typed: typed, step: step, at: c.at}
				if said := c.run(t.Context(), root, p, typed); !strings.Contains(said, fs.ErrPermission.Error()) || strings.Contains(said, "made-up") != shown {
					t.Errorf("%s, %s fails below %s: %q, want the cause, and the folder named: %t", name, step, typed, said, shown)
				}
			}
		}
	}
}

// TestARecordingsFolderThatCannotBeReadIsNamedAsTyped: the same of plugin
// record, up to the plan of what it writes.
func TestARecordingsFolderThatCannotBeReadIsNamedAsTyped(t *testing.T) {
	t.Parallel()
	for typed, shown := range map[string]bool{"https://someone:made-up@host.example/r": false, "someone:made-up@host.example/r": false, "/none/made-up": true} {
		for _, step := range []string{"within", "read", "list 1", "list 2"} {
			w, root := recordWorld(t, func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil })
			p := w.Ports()
			p.Tree = &failsBelow{Tree: p.Tree, typed: typed, step: step, at: "/repo/author/p/1.0.0"}
			ask := coreapi.PluginRecordAsk{Ask: changeAsk(root, "gragas plugin record"), Dir: typed, Op: "entries", Apply: true}
			ch, r, err := coreapi.PluginRecord(t.Context(), p, ask)
			said := refusedWith(r, err)
			// The second list is made under the plan, so its error is in the
			// preview's answer.
			if step == "list 2" && said == "" {
				out, _ := ch.Preview(t.Context())
				said = fmt.Sprintf("%+v", out)
				if out.Refusal != nil {
					said += refusedWith(out.Refusal, nil)
				}
			}
			if !strings.Contains(said, fs.ErrPermission.Error()) || strings.Contains(said, "made-up") != shown {
				t.Errorf("%s fails below %s: %q, want the cause, and the folder named: %t", step, typed, said, shown)
			}
		}
	}
}

// TestThePreviousReleaseThatCannotBeReadIsNamedAsTyped: the same of release
// --previous.
func TestThePreviousReleaseThatCannotBeReadIsNamedAsTyped(t *testing.T) {
	t.Parallel()
	for typed, shown := range map[string]bool{"https://someone:made-up@host.example/r": false, "someone:made-up@host.example/r": false, "/none/made-up": true} {
		w, ask := ownerWorld(t, "package wrap\n")
		p := w.Ports()
		p.Tree = &failsBelow{Tree: p.Tree, typed: typed, step: "read", at: w.Seed("/before", map[string]string{"keep": "k"})}
		ask.Previous = typed
		_, err := coreapi.PlanRelease(t.Context(), p, ask)
		if said := refusedWith(nil, err); !strings.Contains(said, fs.ErrPermission.Error()) || strings.Contains(said, "made-up") != shown {
			t.Errorf("a read fails below %s: %q, want the cause, and the folder named: %t", typed, said, shown)
		}
	}
}

// TestAPluginIsNotNamedByAnAddress: a plugin is named by the last two names of
// its folder's path. Where the folder was typed as an address that holds a
// login there, plugin add and plugin record say that it is no plugin's folder,
// without a piece of it. Planted failure: the plugin named by them.
func TestAPluginIsNotNamedByAnAddress(t *testing.T) {
	t.Parallel()
	for _, typed := range []string{"https://someone:made-up@host.example/1.0.0", "someone:made-up@host.example/1.0.0", "https://someone:made/up@host.example/1.0.0", "https://someone:made/up@host.example"} {
		w, root := recordWorld(t, nil)
		at := w.Seed(path.Join("/work", typed), bundleSeed())
		p := w.Ports()
		p.Tree = typedAs{Tree: p.Tree, typed: typed, at: at}
		_, r, err := coreapi.PluginAddFrom(t.Context(), p, typed, addAsk(root, "run-x").Ask)
		_, rec, rerr := coreapi.PluginRecord(t.Context(), p, coreapi.PluginRecordAsk{Ask: changeAsk(root, "gragas plugin record"), Dir: typed, Op: "entries"})
		_, terr := coreapi.PluginTest(t.Context(), p, typed, nil)
		for name, said := range map[string]string{"plugin add": refusedWith(r, err), "plugin record": refusedWith(rec, rerr), "plugin test": refusedWith(nil, terr)} {
			if !strings.Contains(said, "is not <name>/<version>") || strings.Contains(said, "made") || strings.Contains(said, "up@") {
				t.Errorf("%s of %s says %q, want that it is no plugin's folder, without a piece of it", name, typed, said)
			}
		}
	}
}

// TestAPluginTestShowsNoLoginOfItsFolder: where the login is above the two
// names that name the plugin, plugin test reads it and its answer does not
// show the folder as typed. Planted failure: the folder shown as typed.
func TestAPluginTestShowsNoLoginOfItsFolder(t *testing.T) {
	t.Parallel()
	typed := "https://someone:made-up@host.example/lint-a/1.0.0"
	w, _ := recordWorld(t, nil)
	p := w.Ports()
	p.Tree = typedAs{Tree: p.Tree, typed: typed, at: w.Seed(path.Join("/work", typed), bundleSeed())}
	got, err := coreapi.PluginTest(t.Context(), p, typed, nil)
	if err != nil || strings.Contains(fmt.Sprintf("%+v", got), "made-up") {
		t.Errorf("plugin test answers %+v, %v, want no piece of the login", got, err)
	}
}

// TestARecordingsFilesNameNoAddress:a config or a fixture typed as an address
// with a login, one with no scheme too, is in no error and in no line to paste
// of a recording, and a path in a folder that starts with an @ is in both.
// Planted failures: the value printed as typed, and pasted as typed.
func TestARecordingsFilesNameNoAddress(t *testing.T) {
	t.Parallel()
	for typed, shown := range map[string]bool{
		"https://someone:made-up@host.example/r": false, "someone:made-up@host.example:r.json": false,
		"src/@types/made-up.ts": true, "made-up.json": true,
	} {
		for _, flag := range []string{"--config", "--fixture"} {
			for module, want := range map[string]string{"plugin.wasm": "could not be read", "none": "<" + flag + "><" + typed + ">"} {
				w, root := recordWorld(t, func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil })
				const dir = "/repo/author/p/1.0.0"
				w.Seed(dir, map[string]string{module: "MODULE"})
				ask := coreapi.PluginRecordAsk{Ask: changeAsk(root, "gragas plugin record"), Dir: dir, Op: "entries", Line: wordsLine}
				if flag == "--config" {
					ask.Config = []string{typed}
				} else {
					ask.Fixtures = []string{typed}
				}
				_, r, err := coreapi.PluginRecord(t.Context(), w.Ports(), ask)
				if module == "none" && !shown {
					want = "gragas plugin record --help"
				}
				if said := refusedWith(r, err); !strings.Contains(said, want) || strings.Contains(said, "made-up") != shown {
					t.Errorf("%s %s, with the file %s, says %q, want it to say %q", flag, typed, module, said, want)
				}
			}
		}
	}
}
