package coreapi_test

import (
	"encoding/json"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// TestAFolderTypedAsAnAddressIsNotShown: a person may type an address with a
// login where a command reads a folder. Not there, or there and not what the
// command reads, no error, refusal, next line or document repeats it, and a
// dry run of the fixture is refused as its write is. Risk: the typed password
// ends in a log.
func TestAFolderTypedAsAnAddressIsNotShown(t *testing.T) {
	t.Parallel()
	const typed = "https://someone:made-up@host.example/r"
	fixture := func(apply bool) func(port.Ports, model.Root) string {
		return func(p port.Ports, _ model.Root) string {
			got, err := coreapi.ContractFixture(t.Context(), p, typed, apply)
			return told(t, got, err)
		}
	}
	for name, run := range map[string]func(port.Ports, model.Root) string{
		"plugin record": func(p port.Ports, root model.Root) string {
			_, r, err := coreapi.PluginRecord(t.Context(), p, coreapi.PluginRecordAsk{Ask: changeAsk(root, "gragas plugin record"), Dir: typed, Op: "entries", Line: wordsLine})
			return refusedWith(r, err)
		},
		"plugin test": func(p port.Ports, _ model.Root) string {
			got, err := coreapi.PluginTest(t.Context(), p, typed)
			return told(t, got, err)
		},
		"release --previous": func(p port.Ports, root model.Root) string {
			ask := planAsk(t, root, coreapi.Releases{Contracts: p.Schema})
			ask.Previous = typed
			_, err := coreapi.PlanRelease(t.Context(), p, ask)
			return refusedWith(nil, err)
		},
		"release tag": func(p port.Ports, root model.Root) string {
			_, err := coreapi.PlanReleaseTag(t.Context(), p, coreapi.TagAsk{Root: root, Folder: typed})
			if r, ok, _ := coreapi.RefusalOf(err); ok {
				return refusedWith(r, nil)
			}
			return refusedWith(nil, err)
		},
		"contract fixture":         fixture(false),
		"contract fixture --apply": fixture(true),
	} {
		w, root := recordWorld(t, func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil })
		w.SeedAssets(map[string]string{contract.FixtureDir + "/a.json": "{}", "fixture/a.json": "{}", "format/schema/a.json": "{}", "project/schema/a.json": "{}"})
		for _, at := range []model.Root{"", w.Seed("/none", map[string]string{"keep": "k"})} {
			if at != "" && (name == "plugin test" || strings.HasPrefix(name, "contract")) {
				continue // a folder that is there is tested, or written into, by its name
			}
			p := w.Ports()
			p.Tree = typedAs{Tree: p.Tree, typed: typed, at: at}
			said := run(p, root)
			if said == "" || strings.Contains(said, "made-up") {
				t.Errorf("%s, opened at %q, says %q, want a refusal without the address", name, at, said)
			}
			if at == "" && !strings.Contains(said, "name a folder here, never an address") {
				t.Errorf("%s says %q, want what to name instead", name, said)
			}
		}
	}
}

// TestARecordingsLinesNameNoAddress: a recording from a folder typed as an
// address ends on a line without it, in the line that records and in the one
// that installs. Risk: the typed password is pasted, and kept by the shell.
func TestARecordingsLinesNameNoAddress(t *testing.T) {
	t.Parallel()
	const typed = "https://someone:made-up@host.example/p/1.0.0"
	for _, module := range []string{"MODULE", "OTHER"} {
		w, root := recordWorld(t, func(plugin.PlanRequest) (plugin.PlanResponse, error) {
			return plugin.PlanResponse{Final: true, Steps: []plugin.Step{{Run: &plugin.Run{Program: "other", Argv: []string{"--list"}}}}}, nil
		})
		p := w.Ports()
		p.Tree = typedAs{Tree: p.Tree, typed: typed, at: w.Seed("/author/p/1.0.0", map[string]string{"plugin.wasm": module})}
		_, r, err := coreapi.PluginRecord(t.Context(), p, coreapi.PluginRecordAsk{Ask: changeAsk(root, "gragas plugin record"), Dir: typed, Op: "entries", Apply: true, Line: wordsLine})
		if err != nil || r == nil || strings.Contains(refusedWith(r, err), "made-up") || !strings.HasSuffix(r.Hint(), "--help") {
			t.Errorf("a module %s: %v, %v, want a refusal that ends on a help line", module, r, err)
		}
	}
}

// TestAnAnswerRepeatsNoAddressTyped: an address with a login typed as a rule, a
// path, an entry, a run, a release or its hash is refused and not repeated,
// and a word that is no URL is repeated whole. Risk: as above.
func TestAnAnswerRepeatsNoAddressTyped(t *testing.T) {
	t.Parallel()
	for word, want := range map[string]string{"https://someone:made-up@host.example/r": "(not shown)", "@scope/no-such%20rule#1": "@scope/no-such%20rule#1"} {
		w, root := completed(t)
		p := w.Ports()
		_, rule := coreapi.ExplainRule(t.Context(), p, root, word, coreapi.ExplainAsk{})
		_, restore := coreapi.JournalRestore(t.Context(), p, root, coreapi.RestoreAsk{Run: word}, wordsLine)
		says := map[string]string{"explain": refusedWith(nil, rule), "journal restore": refusedWith(nil, restore)}
		up := upProject{lists: []string{"1.0.0", "1.2.0"}, pin: "1.0.0", lock: "1.0.0", given: word}
		_, _, r, err := upgraded(t, up)
		says["upgrade --to"] = refusedWith(r, err)
		up.given, up.hash = "", word
		_, _, r, err = upgraded(t, up)
		says["upgrade --content-hash"] = refusedWith(r, err)
		up.pin = "1.2.0"
		_, _, r, err = upgraded(t, up)
		says["upgrade --content-hash beside the pin's"] = refusedWith(r, err)
		if want != word {
			_, entry := coreapi.ExplainEntry(t.Context(), p, root, "eslint", word, coreapi.ExplainAsk{})
			_, there := coreapi.ExplainProject(t.Context(), p, string(root), pinFile, []string{word}, coreapi.ProjectAsk{})
			says["explain of an entry"], says["explain in a project"] = refusedWith(nil, entry), refusedWith(nil, there)
		}
		for name, said := range says {
			if !strings.Contains(said, want) || strings.Contains(said, "made-up") {
				t.Errorf("%s of %s says %q, want it to say %s", name, word, said, want)
			}
		}
	}
}

// told is a document as --json writes it and the error it came with, "" for
// no error.
func told(t *testing.T, doc any, err error) string {
	t.Helper()
	data, jerr := json.Marshal(doc)
	if jerr != nil {
		t.Fatal(jerr)
	}
	if err == nil {
		return ""
	}
	return err.Error() + " " + string(data)
}
