package root

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const lineFrom = "https://example.test/demo.git"

// releasedInit is a run of init --kind project with args, over an empty
// folder, where the source lineFrom holds release 1.0.0 of the rulebook demo:
// demoBundle, and beside it the files of more. It answers the release's fingerprint too.
func releasedInit(t *testing.T, more map[string]string, args ...string) (j *journalProcess, hash string) {
	t.Helper()
	j = initProcess(t, nil, append([]string{"--kind", "project"}, args...)...)
	const schemas = "../../host/assets/contract/schema/v3"
	entries, err := os.ReadDir(schemas)
	if err != nil {
		t.Fatal(err)
	}
	assets := map[string]string{}
	for _, e := range entries {
		assets["contract/schema/v3/"+e.Name()] = readFile(t, path.Join(schemas, e.Name()))
	}
	w := j.sc.out
	readStandIns(w)
	w.SeedSchemas("v3/history.schema.json")
	w.SeedAssets(assets)
	tree := map[string]string{rulebookFile: releaseFile(demoBundle(t))}
	maps.Copy(tree, more)
	hash = w.SeedAnnotatedRelease(lineFrom, "v1.0.0", "demo", tree)
	w.CommitTip(lineFrom, "withdrawn.json", `{"format":1,"withdrawn":[]}`)
	j.p.Config.CacheDir = "/cache" // where the world places a release it fetches
	w.Seed(config.ReleasesDir(j.p.Config.CacheDir), nil)
	j.p.Contract = j.p.World.Schema
	return j, hash
}

func readFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// demoBundle is the parent stand-in's book under the name demo, with the parts
// base and std, and no kind.
func demoBundle(t *testing.T) string {
	t.Helper()
	const at = "\"structure\": {\n    \"format\": 0"
	book := readFile(t, "../../core/api/testdata/parent/book.json")
	if !strings.Contains(book, at) {
		t.Fatalf("the stand-in's structure no longer opens with %q", at)
	}
	book = strings.Replace(book, `"name": "fixture-parent"`, `"name": "demo"`, 1)
	return strings.Replace(book, at, at+`,
    "layers": [{"slug": "base", "name": "Base", "parts": [{"slug": "base", "name": "Base"}]},
      {"slug": "stack", "name": "Stack", "parts": [{"slug": "std", "name": "Standard"}]}]`, 1)
}

// applyLine is the one line j's plan ends on, as its words after gragas init
// --kind project. It fails t unless the run declined and left the pin as it was.
func applyLine(t *testing.T, j *journalProcess) []string {
	t.Helper()
	pin := j.file(pinPath)
	if code := j.run(); code != exit.Declined || j.file(pinPath) != pin {
		t.Fatalf("exit %d, want a plan declined and no pin written\n%s", code, j.told())
	}
	var next []string
	for _, s := range j.sc.out.Shown {
		for _, b := range s.Blocks() {
			if c, ok := b.(model.Closing); ok {
				next = c.Next()
			}
		}
	}
	if len(next) != 1 || !strings.HasPrefix(next[0], initProject+" ") {
		t.Fatalf("the plan ends on %q, want one init line", next)
	}
	words, err := splitLine(strings.TrimPrefix(next[0], initProject))
	if err != nil {
		t.Fatal(err)
	}
	return words
}

// TestInitOfAProjectHoldsTheLineToApplyToTheReleasePlanned: the line a plan
// ends on names the content hash of the release it showed, once, whether a
// flag gave it, a person typed it or the tag's message did. That line locks that
// hash, and over a tag moved in between it is refused and writes nothing.
// Risk: a person says yes to one release and gets another.
func TestInitOfAProjectHoldsTheLineToApplyToTheReleasePlanned(t *testing.T) {
	t.Parallel()
	given := []string{"--rulebook", "demo", "--from", lineFrom, "--tags", "part:base"}
	_, hash := releasedInit(t, nil)
	for name, c := range map[string]struct{ args, answers []string }{
		"no version and no hash": {args: given},
		"a version, no hash":     {args: append(slices.Clone(given), "--version", "1.0.0")},
		"both":                   {args: append(slices.Clone(given), "--version", "1.0.0", "--content-hash", hash)},
		"the hash answered":      {args: given, answers: []string{"1.0.0", hash, "", "n"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j, _ := releasedInit(t, nil, c.args...)
			if c.answers != nil {
				j.sc.out.SeedTerminal(porttest.Term{Asking: true, Answers: c.answers})
			}
			line := applyLine(t, j)
			if at := slices.Index(line, "--content-hash"); at < 0 || line[at+1] != hash || strings.Count(strings.Join(line, " "), "--content-hash") != 1 {
				t.Fatalf("the line to apply is %q, want it to name %s once", line, hash)
			}
			same, _ := releasedInit(t, nil, line...)
			if code := same.run(); code != exit.Done {
				t.Fatalf("the line ends %d\n%s", code, same.told())
			}
			if lock := same.file(".gragas/lock.json"); !strings.Contains(lock, hash) {
				t.Errorf("the lock does not hold %s:\n%s", hash, lock)
			}
			moved, other := releasedInit(t, map[string]string{"changelog.json": "{}\n"}, line...)
			if code := moved.run(); code == exit.Done || moved.has(pinPath) || other == hash || !strings.Contains(moved.told(), "hash-mismatch") {
				t.Errorf("over a tag moved the line ends %d, want it refused by the hash and no pin\n%s", code, moved.told())
			}
		})
	}
}

// TestInitOfAProjectSaysWhatWasAnsweredInTheLineToApply: a person answers
// init's questions and says no; the line the run then prints, typed where
// nobody can answer, makes the project the same answers and a yes make: the
// same pin and lock, and the same plan in the history. An answer a flag gave
// is said once, and what a replaced pin gave is not said, as the next run
// reads it from that pin.
// Risk: a line to apply that lacks what the plan was made of, and is refused
// or makes another project.
func TestInitOfAProjectSaysWhatWasAnsweredInTheLineToApply(t *testing.T) {
	t.Parallel()
	source := map[string]string{"rulebook.yaml": "format: 3\nname: demo\n"}
	hand := onePin(`"name":"demo","source":"`+lineFrom+`","version":"0.8.0"`, `"part:base"`)
	_, hash := releasedInit(t, kindsTree(t))
	for name, c := range map[string]struct {
		args, answers []string
		pin           string   // the pin by hand init replaces, "" for none
		lacks         []string // the flags the line does not say
	}{
		"all asked":              {answers: []string{"demo", lineFrom, "1.0.0", "", "1, 2", "kind:go,kind:library"}},
		"the hash answered":      {answers: []string{"demo", lineFrom, "1.0.0", hash, "1", "kind:go"}},
		"no kinds":               {answers: []string{"demo", lineFrom, "1.0.0", "", "1", ""}, lacks: []string{"kind:"}},
		"flags and answers":      {args: []string{"--rulebook", "demo", "--from", lineFrom, "--tags", "part:base"}, answers: []string{"1.0.0", ""}},
		"over a replaced pin":    {answers: []string{"1.0.0", "", "kind:go"}, pin: hand, lacks: []string{"--rulebook", "--from"}},
		"the newest, not chosen": {args: []string{"--rulebook", "demo", "--from", lineFrom}, answers: []string{"", "", "1", "kind:go"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			start := func(args []string, answers ...string) *journalProcess {
				j, _ := releasedInit(t, kindsTree(t), args...)
				if c.pin != "" {
					j.sc.out.SeedAnnotatedRelease(lineFrom, "v0.8.0", "demo", source)
					j.sc.out.Seed(".", map[string]string{pinPath: c.pin})
				}
				if answers != nil {
					j.sc.out.SeedTerminal(porttest.Term{Asking: true, Answers: answers})
				}
				return j
			}
			line := applyLine(t, start(c.args, append(slices.Clone(c.answers), "n")...))
			for _, flag := range []string{"--rulebook", "--from", "--version", "--content-hash", "--tags"} {
				if got := slices.Contains(line, flag); got == slices.Contains(c.lacks, flag) {
					t.Errorf("the line says %s: %t\n%q", flag, got, line)
				}
			}
			yes, typed := start(c.args, append(slices.Clone(c.answers), "y")...), start(line)
			for _, j := range []*journalProcess{yes, typed} {
				if code := j.run(); code != exit.Done {
					t.Fatalf("exit %d, want the project made\n%s", code, j.told())
				}
			}
			for _, p := range []string{pinPath, ".gragas/lock.json", ".gragas/history.jsonl"} {
				if got, want := typed.file(p), yes.file(p); got != want || got == "" {
					t.Errorf("%s by the line %q:\n%s\nwant what the yes wrote:\n%s", p, line, got, want)
				}
			}
		})
	}
}

// TestInitOverAReplacedPinKeepsItsKinds: init over a pin that names a kind,
// with no kind given, asks none and writes the pin with that kind.
// Risk: the kind is dropped, and the rules of that kind with it.
func TestInitOverAReplacedPinKeepsItsKinds(t *testing.T) {
	t.Parallel()
	j, _ := releasedInit(t, kindsTree(t))
	j.sc.out.SeedAnnotatedRelease(lineFrom, "v0.8.0", "demo", map[string]string{"rulebook.yaml": "format: 3\nname: demo\n"})
	j.sc.out.Seed(".", map[string]string{pinPath: onePin(`"name":"demo","source":"`+lineFrom+`","version":"0.8.0"`, `"part:base","kind:library"`)})
	j.sc.out.SeedTerminal(porttest.Term{Asking: true, Answers: []string{"1.0.0", "", "y"}})
	if code := j.run(); code != exit.Done {
		t.Fatalf("exit %d, want the project made\n%s", code, j.told())
	}
	if pin := j.file(pinPath); !strings.Contains(pin, `"kind:library"`) || !strings.Contains(pin, `"1.0.0"`) {
		t.Errorf("the pin written:\n%s\nwant the new version with the kind the old pin held", pin)
	}
}

// TestInitWithoutAgentsWritesNoAgentFile: a project made with a harness plugin
// installed, and no --agents, holds no file of the harness and a lock that
// lists none as written.
// Risk: agent files nobody asked for.
func TestInitWithoutAgentsWritesNoAgentFile(t *testing.T) {
	t.Parallel()
	j, _ := releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--tags", "part:base")
	line := applyLine(t, j)
	made, _ := releasedInit(t, nil, line...)
	module := []byte("harness module")
	seedPlugin(made, harnessManifest(module), module) // installed, and approved by nobody
	if code := made.run(); code != exit.Done {
		t.Fatalf("exit %d, want the project made\n%s", code, made.told())
	}
	for _, p := range []string{".helper/RULES.md", ".helper/settings.json"} {
		if made.has(p) {
			t.Errorf("%s was written", p)
		}
	}
	if lock := made.file(agentLockPath); !strings.Contains(lock, `"written":[]`) {
		t.Errorf("the lock lists files written, or is not there:\n%s", lock)
	}
}

// releaseFile is the rulebook.json of a release whose book is written as JSON
// in book, and book itself where it names no rulebook.
func releaseFile(book string) string {
	var b struct {
		Identity struct{ Name, Version string }
	}
	if json.Unmarshal([]byte(book), &b) != nil || b.Identity.Name == "" {
		return book
	}
	return fmt.Sprintf(`{"contract":3,"name":%q,"version":%q,"book":%s}`+"\n", b.Identity.Name, b.Identity.Version, book)
}

// readStandIns has w load such a release as the book it holds.
func readStandIns(w *porttest.World) {
	w.ReadBooks(coreapi.LoadQueries(), func(data []byte) (model.Book, bool) {
		var file struct{ Book *model.Book }
		if json.Unmarshal(data, &file) != nil || file.Book == nil {
			return model.Book{}, false
		}
		return *file.Book, true
	})
}

// seedCacheParent seeds the folder that holds the cache folder, named as the
// program names it: a written "/" is another name of it on a system whose
// separator differs, and the tree then has no root the program asked for.
func seedCacheParent(j *journalProcess) {
	j.sc.out.Seed(filepath.Dir(j.p.Config.CacheDir), nil)
}

// TestInitReadsTheReleaseOfItsLinesByTheRunsOwnGit: the process's world holds
// no git, as main fills it, and the run makes its own; the lines to add are
// still said to be from the release. Risk: init names no tool's line in the
// shipped binary, silently.
func TestInitReadsTheReleaseOfItsLinesByTheRunsOwnGit(t *testing.T) {
	t.Parallel()
	j, _ := releasedInit(t, shippedPlugins(t, []string{"standin@1.0.0"}, false),
		"--rulebook", "demo", "--from", lineFrom, "--tags", "part:base", "--version", "1.0.0", "--tools", "standin")
	j.p.World.Remote, j.p.World.Medium = NoRemote{}, NoMedium{}
	// the release's lines; the line for the tool's own config waits for its
	// build, so its setting's line, which may name another place, is not said
	want := []string{"from the manifests of demo 1.0.0; no plugin was run", "the lines for standin's own config come with its first build, after the approval"}
	code := j.run()
	told := j.told()
	for _, w := range want {
		if code != exit.Declined || !strings.Contains(told, w) {
			t.Errorf("exit %d, want the plan declined and %q:\n%s", code, w, told)
		}
	}
	// the CI step is said all the same: check asks for it, built or not
	for line := range strings.Lines(told) {
		if strings.Contains(line, "--config .gragas/presets/standin") && !strings.HasPrefix(strings.TrimSpace(line), "ci standin ") {
			t.Errorf("the setting's line is said before the tool's build has run:\n%s", told)
		}
	}
}
