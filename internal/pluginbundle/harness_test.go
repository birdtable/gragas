package pluginbundle_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// harness is a manifest of the fixture harness standin 1.0.0, which is no
// real one, with the text a row replaces to plant one fault.
func harness(t *testing.T, replace ...string) []byte {
	t.Helper()
	m := `{"contract": 3, "needs": [], "kind": "harness", "name": "standin", "version": "1.0.0",
"wasm": "` + digest.Prefixed(wasm()) + `",
"harness": {"folder": ".harness", "index": "INDEX.md", "file_pattern": {"field": "paths", "form": "list"},
"hook": {"file": ".harness/settings.json", "event": "BeforeEdit", "matcher": "Edit|Write", "argv": ["gragas", "query", "{query}", "--file", "{file}", "--hook"]}}}
`
	for i := 0; i+1 < len(replace); i += 2 {
		if !strings.Contains(m, replace[i]) {
			t.Fatalf("the plant %q is not in the manifest", replace[i])
		}
		m = strings.Replace(m, replace[i], replace[i+1], 1)
	}
	return []byte(m)
}

func TestAHarnessAsLockedIsJudgedWhole(t *testing.T) {
	t.Parallel()
	h, err := pluginbundle.JudgeHarness(standin(), locked(harness(t), wasm()))
	if err != nil || h.Harness.Folder != ".harness" {
		t.Fatalf("JudgeHarness = %+v, %v; want the manifest", h, err)
	}
	m, err := pluginbundle.Installable(standin(), locked(harness(t), wasm()))
	if err != nil || m.Harness == nil || m.Tool != nil {
		t.Errorf("Installable of a harness = %+v, %v; want the harness kind", m, err)
	}
	m, err = pluginbundle.Installable(standin(), locked(manifest(t), wasm()))
	if err != nil || m.Tool == nil || m.Harness != nil {
		t.Errorf("Installable of a tool = %+v, %v; want the tool kind", m, err)
	}
	if _, err := pluginbundle.JudgeHarness(standin(), locked(manifest(t), wasm())); !errors.Is(err, port.ErrManifest) {
		t.Errorf("JudgeHarness of a tool = %v, want port.ErrManifest", err)
	}
}

// TestAHarnessIsRefused: each fault is refused by the harness's own judge and
// by the one plugin add, approve, list and upgrade ask.
func TestAHarnessIsRefused(t *testing.T) {
	t.Parallel()
	const argv = `["gragas", "query", "{query}", "--file", "{file}", "--hook"]`
	const file = `".harness/settings.json"`
	for _, c := range []struct {
		name string
		ref  model.PluginRef
		b    model.PluginBundle
		is   error
		says string
	}{
		{"another name", model.PluginRef{Name: "other", Version: "1.0.0"}, locked(harness(t), wasm()), port.ErrManifest, "other"},
		{"another version", model.PluginRef{Name: "standin", Version: "2.0.0"}, locked(harness(t), wasm()), port.ErrManifest, "2.0.0"},
		{"another module", standin(), locked(harness(t), []byte("\x00asm other")), port.ErrDigest, ""},
		{"an unknown field", standin(), locked(harness(t, `"needs": [],`, `"needs": [], "extra": 1,`), wasm()), port.ErrManifest, "extra"},
		{"a program", standin(), locked(harness(t, `"needs": [],`, `"needs": [], "programs": [],`), wasm()), port.ErrManifest, "programs"},
		{"a tool grant", standin(), locked(harness(t, `"needs": [],`, `"needs": [], "grants": [],`), wasm()), port.ErrManifest, "grants"},
		{"a config read", standin(), locked(harness(t, `"needs": [],`, `"needs": [], "config": {},`), wasm()), port.ErrManifest, "config"},
		{"a feature", standin(), locked(harness(t, `"needs": []`, `"needs": ["cache-vars"]`), wasm()), port.ErrFeature, "cache-vars"},
		{"a hook that runs a package", standin(), locked(harness(t, argv, `["npx", "some-package", "{query}", "{file}"]`), wasm()), port.ErrManifest, "gragas query"},
		{"a hook of another command", standin(), locked(harness(t, argv, `["gragas", "check", "{query}", "--file", "{file}", "--hook"]`), wasm()), port.ErrManifest, "does not start with"},
		{"a hook of one word", standin(), locked(harness(t, argv, `["gragas"]`), wasm()), port.ErrManifest, "gragas query"},
		{"a hook by a path", standin(), locked(harness(t, argv, `["./gragas", "query", "{query}", "--file", "{file}", "--hook"]`), wasm()), port.ErrManifest, "does not start with"},
		{"no query", standin(), locked(harness(t, argv, `["gragas", "query", "--file", "{file}"]`), wasm()), port.ErrManifest, "{query}"},
		{"two queries", standin(), locked(harness(t, argv, `["gragas", "query", "{query}", "{query}", "--file", "{file}"]`), wasm()), port.ErrManifest, "{query}"},
		{"no file", standin(), locked(harness(t, argv, `["gragas", "query", "{query}"]`), wasm()), port.ErrManifest, "{file}"},
		{"two files", standin(), locked(harness(t, argv, `["gragas", "query", "{query}", "--file", "{file}", "--file", "{file}"]`), wasm()), port.ErrManifest, "{file}"},
		{"a flag that reads standard input", standin(), locked(harness(t, argv, `["gragas", "query", "{query}", "--file", "{file}", "--files-from", "-"]`), wasm()), port.ErrManifest, "takes only"},
		{"a flag that hands the query a value", standin(), locked(harness(t, argv, `["gragas", "query", "{query}", "--file", "{file}", "--param", "a=b"]`), wasm()), port.ErrManifest, "takes only"},
		{"a flag that names another folder", standin(), locked(harness(t, argv, `["gragas", "query", "{query}", "--file", "{file}", "--root", "/"]`), wasm()), port.ErrManifest, "takes only"},
		{"a second saved query", standin(), locked(harness(t, argv, `["gragas", "query", "{query}", "--file", "{file}", "other"]`), wasm()), port.ErrManifest, "takes only"},
		{"a flag joined to its value", standin(), locked(harness(t, argv, `["gragas", "query", "{query}", "--file", "{file}", "--size-guard=100"]`), wasm()), port.ErrManifest, "takes only"},
		{"a size guard that is no number", standin(), locked(harness(t, argv, `["gragas", "query", "{query}", "--file", "{file}", "--size-guard", "many"]`), wasm()), port.ErrManifest, "takes only"},
		{"an offset with no number", standin(), locked(harness(t, argv, `["gragas", "query", "{query}", "--file", "{file}", "--offset"]`), wasm()), port.ErrManifest, "takes only"},
		{"an offset", standin(), locked(harness(t, argv, `["gragas", "query", "{query}", "--file", "{file}", "--hook", "--offset", "10"]`), wasm()), port.ErrManifest, "takes only"},
		{"no --hook", standin(), locked(harness(t, argv, `["gragas", "query", "{query}", "--file", "{file}"]`), wasm()), port.ErrManifest, "--hook 0 times"},
		{"two --hook", standin(), locked(harness(t, argv, `["gragas", "query", "{query}", "--file", "{file}", "--hook", "--hook"]`), wasm()), port.ErrManifest, "--hook 2 times"},
		{"a size guard of nothing", standin(), locked(harness(t, argv, `["gragas", "query", "{query}", "--file", "{file}", "--hook", "--size-guard", "0"]`), wasm()), port.ErrManifest, "takes only"},
		{"a size guard past an int", standin(), locked(harness(t, argv, `["gragas", "query", "{query}", "--file", "{file}", "--hook", "--size-guard", "2147483648"]`), wasm()), port.ErrManifest, "takes only"},
		{"a file joined to its flag", standin(), locked(harness(t, argv, `["gragas", "query", "{query}", "--file={file}"]`), wasm()), port.ErrManifest, "takes only"},
		{"a file with no flag", standin(), locked(harness(t, argv, `["gragas", "query", "{query}", "{file}"]`), wasm()), port.ErrManifest, "takes only"},
		{"a query inside a word", standin(), locked(harness(t, argv, `["gragas", "query", "a/{query}", "--file", "{file}"]`), wasm()), port.ErrManifest, "takes only"},
		{"a second command in a word", standin(), locked(harness(t, argv, `["gragas", "query", "{query}", "--file", "{file}", "a;x"]`), wasm()), port.ErrManifest, "/harness/hook/argv/5"},
		{"a substitution", standin(), locked(harness(t, argv, `["gragas", "query", "{query}", "--file", "{file}", "$(x)"]`), wasm()), port.ErrManifest, "/harness/hook/argv/5"},
		{"a pipe", standin(), locked(harness(t, argv, `["gragas", "query", "{query}", "--file", "{file}", "|"]`), wasm()), port.ErrManifest, "/harness/hook/argv/5"},
		{"a line break in a word", standin(), locked(harness(t, argv, `["gragas", "query", "{query}", "--file", "{file}", "a\nx"]`), wasm()), port.ErrManifest, "/harness/hook/argv/5"},
		{"a line break in the event", standin(), locked(harness(t, `"BeforeEdit"`, `"Before\nEdit"`), wasm()), port.ErrManifest, "/harness/hook/event"},
		{"a substitution in the matcher", standin(), locked(harness(t, `"Edit|Write"`, `"$(x)"`), wasm()), port.ErrManifest, "/harness/hook/matcher"},
		{"a hook file under .git", standin(), locked(harness(t, file, `".git/config"`), wasm()), port.ErrManifest, ".git"},
		{"a hook file under .gragas", standin(), locked(harness(t, file, `"a/.GRAGAS/x"`), wasm()), port.ErrManifest, ".GRAGAS"},
		{"a hook file under .github", standin(), locked(harness(t, file, `".github/x.json"`), wasm()), port.ErrManifest, ".github"},
		{"a hook file under .husky", standin(), locked(harness(t, file, `".husky/pre-commit"`), wasm()), port.ErrManifest, ".husky"},
		{"a hook file under .githooks", standin(), locked(harness(t, file, `".githooks/pre-commit"`), wasm()), port.ErrManifest, ".githooks"},
		{"a hook file step ending in a dot", standin(), locked(harness(t, file, `".git./config"`), wasm()), port.ErrManifest, ".git."},
		{"a hook file that is the index", standin(), locked(harness(t, file, `".harness/INDEX.md"`), wasm()), port.ErrManifest, "its index"},
		{"a hook file that is the index in another case", standin(), locked(harness(t, file, `".harness/index.MD"`), wasm()), port.ErrManifest, "its index"},
		{"an index below the hook file", standin(), locked(harness(t, file, `".harness"`), wasm()), port.ErrManifest, "its index"},
		{"a hook file below the index", standin(), locked(harness(t, file, `".harness/INDEX.md/x.json"`), wasm()), port.ErrManifest, "its index"},
		{"a folder under .git", standin(), locked(harness(t, `"folder": ".harness"`, `"folder": ".git"`), wasm()), port.ErrManifest, "folder"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			for judge, err := range map[string]error{
				"JudgeHarness": second(pluginbundle.JudgeHarness(c.ref, c.b)),
				"Installable":  second(pluginbundle.Installable(c.ref, c.b)),
			} {
				if !errors.Is(err, c.is) || !strings.Contains(err.Error(), c.says) {
					t.Errorf("%s = %v, want %v naming %q", judge, err, c.is, c.says)
				}
			}
		})
	}
}

func second[T any](_ T, err error) error { return err }

// TestAHarnessHookTakesTheFlagsThatShapeTheAnswer: the words a hook may add
// to the saved query and the file change how its answer is printed and nothing
// else.
func TestAHarnessHookTakesTheFlagsThatShapeTheAnswer(t *testing.T) {
	t.Parallel()
	b := locked(harness(t, `"--hook"]`, `"--hook", "--json", "--size-guard", "2147483647"]`), wasm())
	if _, err := pluginbundle.JudgeHarness(standin(), b); err != nil {
		t.Errorf("JudgeHarness = %v, want the manifest", err)
	}
}

// TestAHarnessPlaces: the index is a text file a harness reads and nothing a
// program runs or loads; the hook's line is pasted into no file of git, of
// Mercurial, of a CI or of a folder gragas writes; and no step is a name
// Windows gives a device.
func TestAHarnessPlaces(t *testing.T) {
	t.Parallel()
	judge := func(old, next string) error {
		return second(pluginbundle.JudgeHarness(standin(), locked(harness(t, old, next), wasm())))
	}
	const index, file, folder = `"index": "INDEX.md"`, `".harness/settings.json"`, `"folder": ".harness"`
	for _, name := range []string{"INDEX.md", "rules.mdc", "console.md", "com10.md", "con-rules.md"} {
		if err := judge(index, `"index": "`+name+`"`); err != nil {
			t.Errorf("an index %s = %v, want it taken", name, err)
		}
	}
	for _, name := range []string{"package.json", "lock.json", "INDEX.MD", "index.Mdc", "md", "a.md.sh"} {
		if err := judge(index, `"index": "`+name+`"`); !errors.Is(err, port.ErrManifest) || !strings.Contains(err.Error(), ".md or .mdc") {
			t.Errorf("an index %s = %v, want it refused by its ending", name, err)
		}
	}
	for _, dir := range []string{".hg", ".CircleCI", ".forgejo", ".gitea", ".buildkite", "plugins", "Bindings", "proposals", "translations", "rulemap", "pairs", "checkers", "presets"} {
		if err := judge(file, `"`+dir+`/a.json"`); !errors.Is(err, port.ErrManifest) || !strings.Contains(err.Error(), dir) {
			t.Errorf("a hook file in %s = %v, want it refused", dir, err)
		}
	}
	for _, device := range []string{"con", "NUL.md", "aux.x.md", "Prn", "com1", "lpt9.md"} {
		for place, err := range map[string]error{
			"folder": judge(folder, `"folder": "a/`+device+`"`),
			"index":  judge(index, `"index": "`+device+`"`),
			"hook":   judge(file, `"`+device+`/a.json"`),
		} {
			if !errors.Is(err, port.ErrManifest) {
				t.Errorf("%s as a step of the %s = %v, want it refused", device, place, err)
			}
		}
	}
}

// TestTheToolJudgeRefusesAHarnessByName: what runs or proves a tool asks
// Judge, which takes no harness.
func TestTheToolJudgeRefusesAHarnessByName(t *testing.T) {
	t.Parallel()
	_, err := pluginbundle.Judge(standin(), locked(harness(t), wasm()))
	if !errors.Is(err, port.ErrManifest) || !errors.Is(err, pluginbundle.ErrHarness) || !strings.Contains(err.Error(), "standin 1.0.0 is of a harness plugin") {
		t.Errorf("Judge of a harness = %v, want port.ErrManifest and ErrHarness naming it", err)
	}
}

// TestAHarnessOfOneFileIsJudgedWithoutAHook: a harness with neither a hook nor
// a file pattern is installable, and its places are held as any other's.
func TestAHarnessOfOneFileIsJudgedWithoutAHook(t *testing.T) {
	t.Parallel()
	const full = `, "file_pattern": {"field": "paths", "form": "list"},
"hook": {"file": ".harness/settings.json", "event": "BeforeEdit", "matcher": "Edit|Write", "argv": ["gragas", "query", "{query}", "--file", "{file}", "--hook"]}`
	one := harness(t, full, "")
	h, err := pluginbundle.JudgeHarness(standin(), locked(one, wasm()))
	if err != nil || h.Harness.Hook != nil || h.Harness.FilePattern != nil {
		t.Fatalf("JudgeHarness of a one-file harness = %+v, %v; want it with no hook and no pattern", h, err)
	}
	device := harness(t, full, "", `"folder": ".harness"`, `"folder": "nul"`)
	if _, err := pluginbundle.JudgeHarness(standin(), locked(device, wasm())); !errors.Is(err, port.ErrManifest) {
		t.Errorf("JudgeHarness of a one-file harness in a device's name = %v, want port.ErrManifest", err)
	}
}
