package coreapi_test

import (
	"errors"
	"io/fs"
	"path"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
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
		pw := newProveWorld(t, proveRules(), nil)
		ask := proveAsk(pw.root, true)
		ask.Only = []string{"go.errors.1", word}
		_, err := coreapi.Prove(t.Context(), pw.ports, ask)
		if !errors.Is(err, coreapi.ErrNotInBook) {
			t.Errorf("prove of %s: %v, want ErrNotInBook", word, err)
		}
		says["prove"] = refusedWith(nil, err)

		w, b := approveWorld(t)
		_, err = coreapi.ShowPlugin(t.Context(), b, w.Ports().Trust, "r", word)
		says["plugin approve"] = refusedWith(nil, err)
		_, err = coreapi.ApprovePlugin(t.Context(), b, w.Ports().Trust, "r", "alpha", model.Digest(word))
		says["plugin approve --digest"] = refusedWith(nil, err)

		w.SeedAssets(map[string]string{path.Join(contract.SchemaDir, "v2", "entity-rule.schema.json"): "{}"})
		got, err := coreapi.ContractFields(w.Ports(), word)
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
		p.Tree = typedAs{Tree: p.Tree, typed: path.Dir(typed), at: ""}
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
	p.Tree = typedAs{Tree: p.Tree, typed: path.Dir(typed), at: w.Seed("/book", map[string]string{"r": "{}"})}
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
			"--releases":              nil,
			"--checker":               func(in *coreapi.OwnerInputs) string { in.Checkers[0].Dir = typed; return typed },
			"--checker, by its name":  func(in *coreapi.OwnerInputs) string { in.Checkers[0].Name = typed; return "" },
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

// TestARecordingsFilesNameNoAddress: a config or a fixture typed as an address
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
