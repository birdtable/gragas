package root

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// blockSettings is where the settings of these runs are, and blockSays the
// line they may say, whole.
const (
	blockSettings = "conf/settings.json"
	blockSays     = "loads runs only behind the network block, which is off. To turn it on, write \"sandbox\": \"netblock\" in " + blockSettings +
		", a JSON object that also holds \"version\": 1. With it every program of every tool runs behind the block: " +
		"one that can't work there is not run, and gragas check then ends not ready. gragas may then run code from a project's configs, with no network of its own and only the folders gragas grants. " +
		"The setting is your own, and holds for every project where you run it."
)

// blockInit is an init of a project whose folder has two plugins: loads, whose
// config may load code, and data, whose config loads none.
func blockInit(t *testing.T, tools string, args ...string) *journalProcess {
	t.Helper()
	j, _ := releasedInit(t, blockTree(t), append([]string{"--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base", "--tools", tools}, args...)...)
	j.p.Config.SettingsFile = blockSettings
	j.sc.out.ShipsBuilds(string(j.root), blockTree(t))
	return j
}

// TestInitNamesTheBlockOnlyWhereItWouldHelp: the line is said, once and whole,
// where the plan has a tool that runs only behind the block, the settings have
// no sandbox key and the block works on this machine; and not where one of the
// three is missing, with the run ending as it does without the line. Nothing
// is asked and no settings file is made, on a dry run and with --apply.
// Risk: a person who said none is asked again, or a system with no block gets
// a line that leads nowhere, or a new error.
func TestInitNamesTheBlockOnlyWhereItWouldHelp(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		tools string
		set   func(j *journalProcess)
		says  bool
	}{
		// data stands for a tool the setting holds that did not need it
		"a tool that needs it":   {"data,loads", func(*journalProcess) {}, true},
		"only one that needs it": {"loads", func(*journalProcess) {}, true},
		"no tool that needs it":  {"data", func(*journalProcess) {}, false},
		"a tool with no plugin":  {"other", func(*journalProcess) {}, false},
		"sandbox: none written":  {"loads", func(j *journalProcess) { j.p.Config.Settings.SandboxSet = true }, false},
		"sandbox: netblock written": {"loads", func(j *journalProcess) {
			j.p.Config.Settings.SandboxSet, j.p.Config.Settings.Sandbox = true, "netblock"
		}, false},
		"no block on this machine": {"loads", func(j *journalProcess) { j.sc.out.SandboxMissing(model.Sandboxed) }, false},
		"no settings file to name": {"loads", func(j *journalProcess) { j.p.Config.SettingsFile = "" }, false},
	} {
		for end, apply := range map[string]bool{"a dry run": false, "applied": true} {
			t.Run(name+", "+end, func(t *testing.T) {
				t.Parallel()
				var more []string
				code := exit.Declined
				if apply {
					more, code = []string{"--apply"}, exit.Done
				}
				j := blockInit(t, c.tools, more...)
				c.set(j)
				if got := j.run(); got != code {
					t.Fatalf("exit %d, want %d\n%s", got, code, j.told())
				}
				told := j.told() + sayOf(j)
				want := 0
				if c.says {
					want = 1
				}
				if n := strings.Count(told, blockSays); n != want {
					t.Errorf("the line is said %d times, want %d:\n%s", n, want, told)
				}
				if !c.says && strings.Contains(told, "netblock") {
					t.Errorf("init names the block:\n%s", told)
				}
				blockUntouched(t, j, 0)
			})
		}
	}
}

// TestTheBlocksLineWritesASettingsFileGragasTakes: with no settings file yet, a
// file of what the line says, and nothing else, is one gragas reads, turns the
// block on, and is the answer after which init says no line.
// Risk: a person writes what init said and every run is then refused.
func TestTheBlocksLineWritesASettingsFileGragasTakes(t *testing.T) {
	t.Parallel()
	j := blockInit(t, "loads")
	if j.has(blockSettings) {
		t.Fatal("the run starts with a settings file")
	}
	if code := j.run(); code != exit.Declined {
		t.Fatalf("exit %d, want declined\n%s", code, j.told())
	}
	_, said, _ := strings.Cut(j.told()+sayOf(j), "To turn it on, write ")
	setting, said, _ := strings.Cut(said, " in "+blockSettings+", a JSON object that also holds ")
	version, _, _ := strings.Cut(said, ". ")
	got, err := config.Parse(blockSettings, []byte("{"+version+", "+setting+"}\n"))
	if err != nil || got.Sandbox != "netblock" {
		t.Fatalf("a file of %q and %q: sandbox %q, %v; want netblock", version, setting, got.Sandbox, err)
	}
	after := blockInit(t, "loads")
	after.p.Config.Settings = got
	if code := after.run(); code != exit.Declined || strings.Contains(after.told()+sayOf(after), "netblock") {
		t.Errorf("exit %d, want declined and no line of the block:\n%s", code, after.told()+sayOf(after))
	}
}

// blockUntouched fails t when j asked another number of questions than asked,
// or made a settings file.
func blockUntouched(t *testing.T, j *journalProcess, asked int) {
	t.Helper()
	if len(j.sc.out.Asked) != asked {
		t.Errorf("init asked %q, want %d questions", j.sc.out.Asked, asked)
	}
	if j.has(blockSettings) {
		t.Error("init made a settings file")
	}
}

// TestInitAsksNothingAboutTheBlockAtATerminal: at a terminal the line is said,
// and the question is the one of a run without it: the yes, as the release has no
// kind to ask about.
func TestInitAsksNothingAboutTheBlockAtATerminal(t *testing.T) {
	t.Parallel()
	_, hash := releasedInit(t, blockTree(t))
	j := blockInit(t, "loads", "--content-hash", hash)
	j.sc.out.SeedTerminal(porttest.Term{Asking: true, Answers: []string{"y"}})
	if code := j.run(); code != exit.Done {
		t.Fatalf("exit %d, want the project made\n%s", code, j.told())
	}
	if told := j.told() + sayOf(j); strings.Count(told, blockSays) != 1 {
		t.Errorf("the line is not said once:\n%s", told)
	}
	blockUntouched(t, j, 1)
	for _, q := range j.sc.out.Asked {
		if strings.Contains(q, "block") || strings.Contains(q, "sandbox") {
			t.Errorf("init asks about the block: %q", q)
		}
	}
}

// TestInitUnderJSONSaysNoLineOfTheBlock: the document is one JSON value, the
// same with a block here as without one.
func TestInitUnderJSONSaysNoLineOfTheBlock(t *testing.T) {
	t.Parallel()
	docs := map[bool]string{}
	for _, missing := range []bool{false, true} {
		j := blockInit(t, "loads", "--json")
		var out bytes.Buffer
		j.p.Stdout = &out
		if missing {
			j.sc.out.SandboxMissing(model.Sandboxed)
		}
		if code := j.run(); code != exit.Declined {
			t.Fatalf("exit %d, want declined\n%s", code, j.told())
		}
		var doc map[string]any
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("the document is no JSON: %v\n%s", err, out.String())
		}
		if len(doc) == 0 || strings.Contains(out.String()+j.told(), "network block") {
			t.Errorf("the document is empty or names the block:\n%s", out.String())
		}
		docs[missing] = strings.Join(sortedKeys(doc), ",")
	}
	if docs[false] != docs[true] {
		t.Errorf("the documents differ: %v", docs)
	}
}

func sortedKeys(m map[string]any) []string { return slices.Sorted(maps.Keys(m)) }

// TestNoFlagOfInitTurnsTheBlockOn: the setting is the person's own file's
// alone, so no flag names it.
func TestNoFlagOfInitTurnsTheBlockOn(t *testing.T) {
	t.Parallel()
	for _, flag := range []string{"--sandbox", "--netblock", "--block"} {
		j := blockInit(t, "loads", flag, "netblock")
		if code := j.run(); code != exit.Usage || j.p.Config.Settings.Sandbox != config.Defaults().Sandbox {
			t.Errorf("%s: exit %d, sandbox %q; want usage and the setting as it was", flag, code, j.p.Config.Settings.Sandbox)
		}
	}
}

// blockTree is the release of blockInit: init reads each tool's manifest there
// and runs no plugin. loads says its config is code, data says it is not.
func blockTree(t *testing.T) map[string]string {
	t.Helper()
	files := shippedPlugins(t, []string{"loads@1.0.0"}, true)
	maps.Copy(files, shippedPlugins(t, []string{"data@1.0.0"}, false))
	return files
}
