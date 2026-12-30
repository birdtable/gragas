package root

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/birdtable/go-shell/shell"
	"github.com/birdtable/gragas/internal/port"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// initProcess is a run of init over a working folder holding files, with the
// schemas compiled and a git identity configured.
func initProcess(t *testing.T, files map[string]string, args ...string) *journalProcess {
	t.Helper()
	j := newJournal(t, files, append([]string{"init"}, args...)...)
	j.sc.out.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/history.schema.json")
	j.sc.out.SeedRepo(j.root, porttest.Repo{Who: &model.Identity{Name: "A Person", Email: "a@example.test"}, Bases: noBaseRef()})
	j.p.History = func(string) (port.History, error) { return j.p.World.History, nil }
	return j
}

// noBaseRef are seeded merge bases that say that no ref init looks for a base
// by has a commit in common with HEAD.
func noBaseRef() map[[2]string]string {
	out := map[[2]string]string{}
	for _, ref := range []string{"origin/HEAD", "origin/main", "origin/master", "main", "master"} {
		out[[2]string{ref, "HEAD"}] = ""
	}
	return out
}

func (j *journalProcess) has(p string) bool {
	_, ok := j.sc.out.File(j.root, p)
	return ok
}

// TestInitOffATerminalWithoutKindIsUsage: nobody can answer the first
// question, so the run ends usage and names the flag that answers it.
func TestInitOffATerminalWithoutKindIsUsage(t *testing.T) {
	t.Parallel()
	j := initProcess(t, map[string]string{"a.txt": "x"})
	if code := j.run(); code != exit.Usage || j.sc.closing() != model.Usage {
		t.Fatalf("exit %d, word %q; want usage", code, j.sc.closing())
	}
	said := strings.Join(j.sc.out.Said, "\n") + sayOf(j)
	for _, want := range []string{"init needs to know what this folder is", "gragas init --kind rulebook"} {
		if !strings.Contains(said, want) {
			t.Errorf("the usage lacks %q:\n%s", want, said)
		}
	}
}

// TestInitOfARulebookOffATerminalPrintsThePlanAndDeclines: the dry run writes
// nothing, prints the ignore line and ends declined, exit 6.
func TestInitOfARulebookOffATerminalPrintsThePlanAndDeclines(t *testing.T) {
	t.Parallel()
	j := initProcess(t, map[string]string{"a.txt": "x"}, "--kind", "rulebook", "--name", "demo", "--owner", "team-a")
	if code := j.run(); code != exit.Declined || j.sc.closing() != model.Declined {
		t.Fatalf("exit %d, word %q; want declined", code, j.sc.closing())
	}
	if j.has("rulebook.json") || j.has("history.jsonl") {
		t.Fatal("the dry run wrote a file")
	}
	said := strings.Join(j.sc.out.Said, "\n") + sayOf(j)
	for _, want := range []string{".gragas/state.json", "--apply"} {
		if !strings.Contains(said, want) {
			t.Errorf("the transcript lacks %q:\n%s", want, said)
		}
	}
}

// TestInitApplyWritesTheRulebook: the tables and the first history
// line are in the folder, and the run ends done.
func TestInitApplyWritesTheRulebook(t *testing.T) {
	t.Parallel()
	j := initProcess(t, map[string]string{"a.txt": "x"}, "--kind", "rulebook", "--name", "demo", "--owner", "team-a", "--apply")
	if code := j.run(); code != exit.Done {
		t.Fatalf("exit %d, word %q; want done", code, j.sc.closing())
	}
	for _, p := range []string{"rulebook.json", "tags.jsonl", "history.jsonl"} {
		if !j.has(p) {
			t.Errorf("%s was not written", p)
		}
	}
	if h, _ := j.sc.out.File(j.root, "history.jsonl"); !strings.Contains(h, `"number":1`) || strings.Contains(h, "previous") {
		t.Errorf("history.jsonl = %q", h)
	}
}

// TestInitInARulebookOrAProjectIsNotReady: the folder is already set up.
func TestInitInARulebookOrAProjectIsNotReady(t *testing.T) {
	t.Parallel()
	for file, name := range map[string]string{"rulebook.json": "rulebook", "rulebook.jsonl": "rulebook", "rulebook.yaml": "rulebook", ".gragas/pin.json": "pinned"} {
		j := initProcess(t, map[string]string{file: "x"}, "--kind", "rulebook", "--name", "demo", "--owner", "team-a")
		if code := j.run(); code != exit.NotReady || j.sc.closing() != model.NotReady {
			t.Errorf("%s: exit %d, word %q; want not ready", file, code, j.sc.closing())
		}
		if !strings.Contains(strings.Join(j.sc.out.Said, " ")+sayOf(j), name) {
			t.Errorf("%s: the ending does not say %q", file, name)
		}
	}
}

// TestInitOfAProjectNamesTheFlagItLacks: each flag the project form needs, left
// out (the content hash is not one: the release's tag states it), ends usage naming that flag, and nothing is written.
// The source lists its tags, and its one tag names no version, so without
// --version there is no newest release to take and the flag is still asked for.
// Planted failure: a project form that takes a default for the release.
func TestInitOfAProjectNamesTheFlagItLacks(t *testing.T) {
	t.Parallel()
	const source = "https://example.test/demo.git"
	full := map[string]string{"--rulebook": "demo", "--from": source, "--version": "1.0.0", "--tags": "part:core"}
	for omit := range full {
		args := []string{"--kind", "project"}
		for flag, v := range full {
			if flag != omit {
				args = append(args, flag, v)
			}
		}
		j := initProcess(t, map[string]string{"a.txt": "x"}, args...)
		j.sc.out.SeedRelease(source, "light", map[string]string{"rules.yaml": "r: 1\n"})
		j.sc.out.CommitTip(source, "withdrawn.json", `{"format":1,"withdrawn":[]}`)
		if code := j.run(); code != exit.Usage || j.sc.closing() != model.Usage {
			t.Errorf("without %s: exit %d, word %q; want usage", omit, code, j.sc.closing())
		}
		if said := strings.Join(j.sc.out.Said, "\n") + sayOf(j); !strings.Contains(said, omit) {
			t.Errorf("without %s the usage does not name it:\n%s", omit, said)
		}
		if j.has(".gragas/pin.json") {
			t.Errorf("without %s a pin was written", omit)
		}
	}
}

// TestInitOfAProjectNeverPrintsASecretInItsSource: a source that holds a
// password, or a word no line of the dialect can carry, ends usage with the
// password in nothing the run says, on either stream, or in its ending.
// Planted failure: the lines made from the arguments before the source is judged.
func TestInitOfAProjectNeverPrintsASecretInItsSource(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		d    shell.Dialect
		from string
	}{
		{"plain", shell.POSIX, "https://u:hunter2@example.test/x"},
		{"a tab in POSIX", shell.POSIX, "https://u:hunter2@example.test/x\t"},
		{"a percent in cmd", shell.Cmd, "https://u:hunter2%w@example.test/x"},
	} {
		j := initProcess(t, map[string]string{"a.txt": "x"}, "--kind", "project", "--rulebook", "demo", "--from", c.from,
			"--version", "1.0.0", "--content-hash", "t2:"+strings.Repeat("ab", 32), "--tags", "part:core")
		j.p.Dialect = c.d
		if code := j.run(); code != exit.Usage {
			t.Errorf("%s: exit %d, want usage\n%s", c.name, code, j.told())
		}
		if all := j.told() + sayOf(j); strings.Contains(all, "hunter2") {
			t.Errorf("%s: the run printed the password:\n%s", c.name, all)
		}
	}
}

// TestInitOfARulebookNeverPrintsALoginItIsGiven: an address with a login where a
// parent, an import, the address of the pages or any value the form quotes is
// typed ends usage, writes
// nothing, and is in nothing the run says or records, also when the import
// lacks its version, a part or its hash, and when no line of the dialect can
// carry it. Planted failure: the lines made before the form is judged, or a
// value of an import quoted.
func TestInitOfARulebookNeverPrintsALoginItIsGiven(t *testing.T) {
	t.Parallel()
	hash := "t2:" + strings.Repeat("ab", 32)
	at := "https://someone:" + "hunter2" + "@host.example/r"
	parted := "https://someone:" + "hunter2=x" + "@host.example/r"
	for name, args := range map[string][]string{
		"a parent":                    {"--rulebook-kind", "overlay", "--parent", at, "--parent-version", "1.0.0", "--parent-hash", hash},
		"a parent with a tab":         {"--rulebook-kind", "overlay", "--parent", at + "\t", "--parent-version", "1.0.0", "--parent-hash", hash},
		"an import":                   {"--import", at + "@1.0.0=go=" + hash},
		"an import with no version":   {"--import", at + "=go=" + hash},
		"an import alone":             {"--import", at},
		"an import with a = in it":    {"--import", parted + "@1.0.0=go=" + hash},
		"an import, its = in the way": {"--import", "https://a@1.0.0=" + parted},
		"the pages":                   {"--docs-url", at},
		"the version":                 {"--version", at},
		"the kind of folder":          {"--kind", at},
		"an owner":                    {"--owner", at},
		"an owner, a space before":    {"--owner", " " + at},
		"the licence":                 {"--licence", at},
		"the licence of the presets":  {"--presets-licence", at},
		"the language":                {"--language", at},
		"the kind of rulebook":        {"--rulebook-kind", at},
		"the parent's version":        {"--rulebook-kind", "overlay", "--parent", "base", "--parent-version", at, "--parent-hash", hash},
		"the parent's hash":           {"--rulebook-kind", "overlay", "--parent", "base", "--parent-version", "1.0.0", "--parent-hash", at},
		"the name":                    {"--name", at},
		"the name, and no owner":      {"--name", at},
		"the pages with a tab":        {"--docs-url", at + "\t"},
	} {
		given := []string{"--kind", "rulebook", "--name", "demo", "--owner", "team-a"}
		if name == "the name, and no owner" {
			given = given[:4]
		}
		for _, d := range []shell.Dialect{shell.POSIX, shell.Cmd} {
			for _, apply := range [][]string{nil, {"--apply"}} {
				j := initProcess(t, map[string]string{"a.txt": "x"}, slices.Concat(given, args, apply)...)
				var log porttest.Fake
				j.p.Dialect, j.p.Runs = d, log.RunLog()
				if code := j.run(); code != exit.Usage || j.has("rulebook.json") {
					t.Errorf("%s: exit %d, want usage and no rulebook\n%s", name, code, j.told())
				}
				all := j.told() + sayOf(j)
				for _, r := range log.Runs {
					all += fmt.Sprintf("%+v", *r)
				}
				if strings.Contains(all, "hunter2") {
					t.Errorf("%s: the run says or records the password:\n%s", name, all)
				}
			}
		}
	}
}

// fetchCounter is a Medium whose cache holds nothing and which counts the
// releases tried through it: a read of the cache says the release is not
// fetched, so only a run that asks for the fetch reaches Release.
type fetchCounter struct {
	port.Medium
	n *atomic.Int32
}

func (c fetchCounter) Release(ctx context.Context, from, version string) (model.Placed, error) {
	c.n.Add(1)
	return c.Medium.Release(ctx, from, version)
}

func (c fetchCounter) Held(context.Context, string, string) (model.Placed, error) {
	return model.Placed{}, port.ErrNotFetched
}

// TestInitOfAProjectPlansWithOneFetchAndWritesNothingUnderTheProject: a run
// without --apply over a release the cache does not hold fetches it once, into
// the releases cache, to show what it holds, and writes nothing in the folder.
// With no --content-hash the fetch that reads the hash is that one, and the
// plan ends on what it says.
// Planted failure: no fetch for the plan, a second fetch, or a project file.
func TestInitOfAProjectPlansWithOneFetchAndWritesNothingUnderTheProject(t *testing.T) {
	t.Parallel()
	for name, hash := range map[string][]string{"a hash given": {"--content-hash", "t2:" + strings.Repeat("ab", 32)}, "no hash given": nil} {
		j := initProcess(t, map[string]string{"a.txt": "x"}, append([]string{"--kind", "project", "--rulebook", "demo", "--from", "https://example.test/demo.git",
			"--version", "1.0.0", "--tags", "part:core"}, hash...)...)
		var fetches atomic.Int32
		j.p.Config.CacheDir = fakeCache()
		j.p.Remote = func(string) (port.Remote, error) { return NoRemote{}, nil }
		j.p.Medium = func(string) (port.Medium, error) {
			return fetchCounter{Medium: NoMedium{}, n: &fetches}, nil
		}
		if code := j.run(); code == exit.Done {
			t.Fatalf("%s: exit %d: a plan with no release held ended done", name, code)
		}
		if fetches.Load() != 1 {
			t.Errorf("%s: a run without --apply tried %d fetches, want the one for the plan", name, fetches.Load())
		}
		for _, p := range []string{".gragas/pin.json", ".gragas/lock.json", ".gragas/state.json"} {
			if j.has(p) {
				t.Errorf("%s: the dry run wrote %s", name, p)
			}
		}
	}
}

func sayOf(j *journalProcess) string {
	var b strings.Builder
	for _, s := range j.sc.out.Shown {
		b.WriteString(said(s))
	}
	return b.String()
}

// TestInitWithoutAGitInTheSettingsIsNotReady: the settings name no git, so
// nobody can say who made the rulebook; the sentence names the key and
// GRAGAS_GIT, and not PATH, and nothing is written.
func TestInitWithoutAGitInTheSettingsIsNotReady(t *testing.T) {
	t.Parallel()
	j := initProcess(t, map[string]string{"a.txt": "x"}, "--kind", "rulebook", "--name", "demo", "--owner", "team-a", "--apply")
	j.p.Config.SettingsFile = "user-config/settings.json"
	j.p.History = func(string) (port.History, error) { return nil, ErrNoGit }
	if code := j.run(); code != exit.NotReady || j.has("rulebook.yaml") {
		t.Fatalf("exit %d; want not ready and no file", code)
	}
	if got := sayOf(j); !strings.Contains(got, "programs.git") || !strings.Contains(got, "GRAGAS_GIT") || !strings.Contains(got, "user-config/settings.json") || strings.Contains(got, "PATH") {
		t.Errorf("the ending does not name programs.git and GRAGAS_GIT alone: %q", got)
	}
}

// TestInitOfAProjectAtATerminalAsksOnlyWhatNoFlagGave: a person at a terminal
// is asked each answer the flags did not give, each question names its flag,
// and the kinds question offers nothing ticked (a pre-tick comes with the
// contexts' tags). Planted failure: askProject asking what a flag
// already gave.
func TestInitOfAProjectAtATerminalAsksOnlyWhatNoFlagGave(t *testing.T) {
	t.Parallel()
	j := initProcess(t, map[string]string{"go.mod": "module x\n", "migrations/1.sql": "x"}, "--kind", "project", "--rulebook", "demo")
	j.sc.out.SeedTerminal(porttest.Term{Asking: true, Answers: []string{"https://example.test/demo.git", "1.0.0", "t2:" + strings.Repeat("ab", 32), "core", ""}})
	j.run()
	asked := strings.Join(j.sc.out.Asked, "\n")
	for _, flag := range []string{"--from", "--version", "--content-hash", "--tags"} {
		if !strings.Contains(asked, "("+flag+" answers it in a script)") {
			t.Errorf("no question names %s:\n%s", flag, asked)
		}
	}
	if strings.Contains(asked, "--rulebook") {
		t.Errorf("the rulebook was given by a flag and asked again:\n%s", asked)
	}
	if strings.Contains(asked, "the files show") {
		t.Errorf("a kind was offered ticked, though no rulebook row has read the files yet:\n%s", asked)
	}
}

// TestInitOfAProjectOffATerminalAsksNothing: nobody can answer, so no
// question is asked and the refusal names the flag.
func TestInitOfAProjectOffATerminalAsksNothing(t *testing.T) {
	t.Parallel()
	j := initProcess(t, map[string]string{"go.mod": "module x\n"}, "--kind", "project", "--rulebook", "demo")
	if code := j.run(); code != exit.Usage {
		t.Fatalf("exit %d; want usage", code)
	}
	if len(j.sc.out.Asked) != 0 {
		t.Fatalf("a question was asked off a terminal: %v", j.sc.out.Asked)
	}
	if said := strings.Join(j.sc.out.Said, "\n") + sayOf(j); !strings.Contains(said, "--from") {
		t.Errorf("the refusal does not name the flag:\n%s", said)
	}
}
