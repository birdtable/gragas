package root

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// agentStore answers the queries an opt-in runs: one rule of no tool, filed
// under no tag, and nothing else of the rulebook.
func agentStore(t *testing.T) porttest.StoreSeed {
	t.Helper()
	seed := porttest.StoreSeed{Selects: map[string]model.StoreRows{}}
	for _, q := range []string{
		"SELECT matcher_id, tag_id, matcher_kind, pattern, name FROM tag_matchers ORDER BY matcher_id",
		"SELECT dimension_id, when_missing FROM dimensions ORDER BY dimension_id",
		"SELECT dimension_id, tag_id FROM tags ORDER BY tag_id",
		"SELECT DISTINCT unnest(files) AS pattern FROM rules ORDER BY pattern",
		"SELECT rule_id, unnest(files) FROM rules",
		"SELECT other_rulebook FROM rulebook_base WHERE NOT EXISTS (SELECT 1 FROM rulebook_bases) ORDER BY other_rulebook",
		"SELECT agents_max_file_bytes FROM rulebook",
		"SELECT rule_id FROM rule_answers GROUP BY rule_id HAVING bool_and(verdict IN ('left_out', 'not_taken'))",
		"SELECT part, tags, excluded, patterns, rule_id FROM rule_file_groups ORDER BY part, tags, excluded, rule_id",
	} {
		seed.Selects[q] = model.StoreRows{}
	}
	for line := range strings.SplitSeq(strings.TrimSpace(readFile(t, "../../host/assets/queries/saved_queries.jsonl")), "\n") {
		var q struct{ Name, SQL string }
		if err := json.Unmarshal([]byte(line), &q); err != nil {
			t.Fatal(err)
		}
		switch q.Name {
		case "agent-index":
			seed.Selects[strings.TrimSpace(q.SQL)] = model.StoreRows{}
		case "review-rules":
			seed.Selects[strings.TrimSpace(q.SQL)] = model.StoreRows{
				Columns: []string{"rule_id", "question", "applies", "pair", "tool_checked"},
				Rows: [][]any{
					{"go.style.2", "does the error say what failed?", "a change that returns an error", int64(1), false},
					{"go.style.3", "is it named?", "", int64(1), false},
				},
			}
		case "agent-rules":
			seed.Selects[strings.TrimSpace(q.SQL)] = model.StoreRows{
				Columns: []string{"rulebook", "part", "tags", "excluded", "patterns", "rule_id", "statement", "page"},
				Rows:    [][]any{{"demo", "base", "", "", "", "go.style.1", "Wrap errors.", ""}},
			}
		}
	}
	return seed
}

// seedPlugin installs the bundle of manifest and module as helper 1.0.0 of
// j's project and answers its digest, which nobody has approved.
func seedPlugin(j *journalProcess, manifest, module []byte) model.Digest {
	// the bundle's digest is over each file's path, length and sum, in path order
	var listed strings.Builder
	for _, f := range []model.File{{Path: "plugin.json", Data: manifest}, {Path: "plugin.wasm", Data: module}} {
		fmt.Fprintf(&listed, "%d:%s%d:%s\n", len(f.Path), f.Path, len(f.Data), digest.Hex(f.Data))
	}
	sum := model.Digest(digest.Prefixed([]byte(listed.String())))
	j.sc.out.SeedBundles(string(j.root), map[model.PluginRef]model.PluginBundle{
		{Name: "helper", Version: "1.0.0"}: {Locked: sum, Read: sum, Manifest: manifest, Module: module},
	})
	return sum
}

// harnessManifest is the manifest of the harness plugin helper over module.
func harnessManifest(module []byte) []byte {
	return []byte(`{"contract":4,"harness":{"file_pattern":{"field":"paths","form":"list"},"folder":".helper",` +
		`"hook":{"argv":["gragas","query","{query}","--file-at","tool_input.file_path","--hook"],"event":"BeforeEdit","file":".helper/settings.json","matcher":"Edit"},` +
		`"index":"RULES.md"},"kind":"harness","name":"helper","needs":[],"version":"1.0.0","wasm":"` + digest.Prefixed(module) + `"}` + "\n")
}

// seedAgentAssets gives w what an opt-in reads of the binary: the shipped
// queries and the contract's schemas.
func seedAgentAssets(t *testing.T, w *porttest.World) {
	t.Helper()
	assets := map[string]string{}
	queries, err := os.ReadDir("../../host/assets/queries")
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range queries {
		assets["queries/"+q.Name()] = readFile(t, path.Join("../../host/assets/queries", q.Name()))
	}
	const schemas = "../../host/assets/contract/schema/v3"
	entries, err := os.ReadDir(schemas)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		assets["contract/schema/v3/"+e.Name()] = readFile(t, path.Join(schemas, e.Name()))
	}
	w.SeedAssets(assets)
}

// withHarness is a pinned project whose lock names the harness plugin helper,
// installed and approved, over a release with one rule no tool checks.
func withHarness(t *testing.T, more map[string]string, args ...string) *journalProcess {
	t.Helper()
	return withHarnessOf(t, harnessManifest, more, args...)
}

// withHarnessOf is withHarness, with the manifest made gives over the module.
func withHarnessOf(t *testing.T, made func(module []byte) []byte, more map[string]string, args ...string) *journalProcess {
	t.Helper()
	return withHarnessOver(t, made, nil, more, args...)
}

// withHarnessOver is withHarnessOf over a release that holds pairs too, which
// its lock lists.
func withHarnessOver(t *testing.T, made func(module []byte) []byte, pairs, more map[string]string, args ...string) *journalProcess {
	t.Helper()
	release := map[string]string{storedAt: storedRule, "history.jsonl": ""}
	maps.Copy(release, pairs)
	listed := make([]string, 0, len(pairs))
	for _, name := range slices.Sorted(maps.Keys(pairs)) {
		listed = append(listed, `{"digest":"`+digest.Prefixed([]byte(pairs[name]))+`","path":"`+name+`"}`)
	}
	j, hash := releasedInit(t, release, args...)
	module := []byte("harness module")
	manifest := made(module)
	w := j.sc.out
	sum := seedPlugin(j, manifest, module)
	w.SeedApproval(model.Approval{Digest: sum, Ref: "helper@1.0.0"})
	seedAgentAssets(t, w)
	w.SeedStore(agentStore(t))
	lock := demoLock("", hash, strings.Join(listed, ","), `{"digest":"`+string(sum)+`","name":"helper","version":"1.0.0"}`)
	given := j.p.Args
	j.p.Args = []string{"fetch", "--apply"}
	w.Seed(".", map[string]string{
		pinPath: onePin(`"name":"demo","source":"`+lineFrom+
			`","version":"1.0.0"`, `"part:base"`),
		agentLockPath: lock,
		".git":        gitFile,
	})
	if code := j.run(); code != exit.Done {
		t.Fatalf("fetch: exit %d\n%s", code, j.told()+sayOf(j))
	}
	j.p.Args = given
	files := map[string]string{
		pinPath: onePin(`"name":"demo","source":"`+lineFrom+
			`","version":"1.0.0"`, `"part:base"`),
		agentLockPath: lock,
		".git":        gitFile,
	}
	maps.Copy(files, more)
	w.Seed(".", files)
	return j
}

// TestInitOptsAPinnedProjectIn: init --agents writes the harness's files and
// the lock's list, leaves the pin byte for byte and appends one history line.
// Risk: a project that cannot take a harness without its setup asked again.
func TestInitOptsAPinnedProjectIn(t *testing.T) {
	t.Parallel()
	j := withHarness(t, nil, "--agents", "helper", "--apply")
	pin := j.file(pinPath)
	code := j.run()
	out := j.told() + sayOf(j)
	if code != exit.Done || j.file(pinPath) != pin {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if got := j.file(".helper/RULES.md"); got == "" {
		t.Errorf("no index was written\n%s", out)
	}
	if got := j.file(agentLockPath); !strings.Contains(got, `"path":".helper/RULES.md","plugin":"helper"`) {
		t.Errorf("the lock: %s", got)
	}
	bundle := seedPlugin(j, harnessManifest([]byte("harness module")), []byte("harness module"))
	if got := j.file(agentLockPath); !strings.Contains(got, `"plugins":[{"digest":"`+string(bundle)+`"`) {
		t.Errorf("the lock does not hold the bundle's digest %s: %s", bundle, got)
	}
	if got := j.file(agentHistoryPath); strings.Count(got, "plugin:helper@1.0.0") != 1 {
		t.Errorf("the history: %q", got)
	}
}

// TestInitPrintsTheCommitLineAndTheBeforeEditLine: a person sets a project up
// with its own init, which says the commit line, and then opts a harness in,
// which says the before-edit line. --agents goes with no other answer, so it
// takes both runs.
// Risk: a person set up by init who is never told one of the lines.
func TestInitPrintsTheCommitLineAndTheBeforeEditLine(t *testing.T) {
	t.Parallel()
	release := map[string]string{storedAt: storedRule, "history.jsonl": ""}
	_, hash := releasedInit(t, release)
	j, _ := releasedInit(t, release, "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0",
		"--content-hash", hash, "--tags", "part:base", "--apply")
	module := []byte("harness module")
	sum := seedPlugin(j, harnessManifest(module), module)
	w := j.sc.out
	w.SeedApproval(model.Approval{Digest: sum, Ref: "helper@1.0.0"})
	seedAgentAssets(t, w)
	w.SeedStore(agentStore(t))
	w.Seed(".", map[string]string{".git": gitFile})
	says := func(line string) {
		t.Helper()
		w.Said, w.Shown = nil, nil
		if code := j.run(); code != exit.Done {
			t.Fatalf("%q: exit %d\n%s", j.p.Args, code, j.told()+sayOf(j))
		}
		if said := j.told() + sayOf(j); !strings.Contains(said, line) {
			t.Errorf("%q: no %q in\n%s", j.p.Args, line, said)
		}
	}
	says("rules-for-files --files-from - --hook")
	j.p.Args = []string{"init", "--agents", "helper", "--apply"}
	says("rules-for-files --file-at tool_input.file_path --hook")
}

// TestInitOptsInAHarnessOfOneFile: a harness with no hook and no file pattern,
// such as a reviewer's, is opted in with its index file alone, and the plan
// names no hook.
// Risk: a fault where the manifest holds neither.
func TestInitOptsInAHarnessOfOneFile(t *testing.T) {
	t.Parallel()
	j := withHarnessOf(t, func(module []byte) []byte {
		return []byte(`{"contract":4,"harness":{"folder":".helper","index":"RULES.md"},"kind":"harness","name":"helper",` +
			`"needs":[],"version":"1.0.0","wasm":"` + digest.Prefixed(module) + `"}` + "\n")
	}, nil, "--agents", "helper", "--apply")
	code := j.run()
	out := j.told() + sayOf(j)
	if code != exit.Done || j.file(".helper/RULES.md") == "" {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if strings.Contains(out, "before-edit hook") {
		t.Errorf("a hook is named: %s", out)
	}
	if got := j.file(agentLockPath); strings.Count(got, `"plugin":"helper"`) != 1 {
		t.Errorf("the lock: %s", got)
	}
}

// TestInitSaysWhyAHarnessCannotBeOpted: a plugin not installed names the
// command that installs it, one not approved is said as that, and both flags
// at once are a usage error; nothing is written.
// Risk: files written from a plugin nobody approved on this machine.
func TestInitSaysWhyAHarnessCannotBeOpted(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		args    []string
		prepare func(j *journalProcess)
		code    int
		says    string
	}{
		"not installed": {[]string{"--agents", "other", "--apply"}, nil, exit.NotReady, "gragas plugin add <folder>"},
		"not approved": {[]string{"--agents", "helper", "--apply"}, func(j *journalProcess) {
			module := []byte("another module")
			seedPlugin(j, []byte(`{"contract":4,"harness":{"file_pattern":{"field":"paths","form":"list"},"folder":".helper",`+
				`"hook":{"argv":["gragas","query","{query}","--file-at","tool_input.file_path","--hook"],"event":"BeforeEdit","file":".helper/settings.json","matcher":"Edit"},`+
				`"index":"RULES.md"},"kind":"harness","name":"helper","needs":[],"version":"1.0.0","wasm":"`+digest.Prefixed(module)+`"}`+"\n"), module)
		}, exit.NotReady, "is not approved on this machine"},
		"a tool's plugin": {[]string{"--agents", "helper", "--apply"}, func(j *journalProcess) {
			module := []byte("tool module")
			seedPlugin(j, []byte(`{"contract":4,"delivery":"none","extends":false,"kind":"tool","name":"helper","needs":[],`+
				`"programs":[{"id":"helper","path":"bin/helper","version_argv":["--version"],"versions":">=1.0.0 <2.0.0"}],"provides":["entries"],`+
				`"targets":["source"],"tool":"helper","tool_versions":">=1.0.0 <2.0.0","version":"1.0.0","warning":false,"wasm":"`+digest.Prefixed(module)+`"}`+"\n"), module)
		}, exit.Refused, "helper is a tool's plugin, not a harness's"},
		"an index no install takes": {[]string{"--agents", "helper", "--apply"}, func(j *journalProcess) {
			module := []byte("harness module")
			seedPlugin(j, bytes.Replace(harnessManifest(module), []byte(`"RULES.md"`), []byte(`"CON.md"`), 1), module)
		}, exit.Failed, "is a device's name on Windows"},
		"both": {[]string{"--agents", "helper", "--no-agents", "helper"}, nil, exit.Usage, "not both"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j := withHarness(t, nil, tc.args...)
			if tc.prepare != nil {
				tc.prepare(j)
			}
			lock := j.file(agentLockPath)
			code := j.run()
			if said := j.told() + sayOf(j); code != tc.code || !strings.Contains(said, tc.says) {
				t.Errorf("exit %d, want %d and %q said\n%s", code, tc.code, tc.says, said)
			}
			if j.file(agentLockPath) != lock || j.has(".helper/RULES.md") || j.has(agentHistoryPath) {
				t.Error("something was written")
			}
		})
	}
}

// TestInitNamesAnUnlistedFileAndOptsInOnce: the plan names a file gragas did
// not write before the yes, and a second run writes nothing and records
// nothing.
// Risk: a person's file replaced without a word, or a history line a run.
func TestInitNamesAnUnlistedFileAndOptsInOnce(t *testing.T) {
	t.Parallel()
	j := withHarness(t, map[string]string{".helper/RULES.md": "a person's\n"}, "--agents", "helper")
	if code := j.run(); code != exit.Declined || j.file(".helper/RULES.md") != "a person's\n" {
		t.Fatalf("exit %d, want the plan declined\n%s", code, j.told()+sayOf(j))
	}
	if said := j.told() + sayOf(j); !strings.Contains(said, "replace .helper/RULES.md, which gragas did not write") {
		t.Errorf("said:\n%s", said)
	} else if !strings.Contains(said, "--no-agents removes it and does not bring the old text back") {
		t.Errorf("the plan does not say what --no-agents does:\n%s", said)
	} else if !strings.Contains(said, "the before-edit hook in .helper/settings.json is not set up") {
		t.Errorf("the plan does not say the hook is not set up:\n%s", said)
	} else if !strings.Contains(said, "rules-for-files --file-at tool_input.file_path --hook") {
		t.Errorf("the plan does not print the hook line:\n%s", said)
	}
	j.p.Args = slices.Concat(j.p.Args, []string{"--apply"})
	for i := range 2 {
		if code := j.run(); code != exit.Done {
			t.Fatalf("run %d: exit %d\n%s", i, code, j.told()+sayOf(j))
		}
		if said := j.told() + sayOf(j); !strings.Contains(said, "replaced or removed .helper/RULES.md, which gragas did not write: `gragas journal restore ") {
			t.Errorf("run %d does not end naming the file:\n%s", i, said)
		}
		if said := j.told() + sayOf(j); !strings.Contains(said, "rules-for-files --file-at tool_input.file_path --hook") {
			t.Errorf("run %d does not print the hook line:\n%s", i, said)
		}
	}
	if got := j.file(agentHistoryPath); strings.Count(got, "plugin:helper@1.0.0") != 1 {
		t.Errorf("the history: %q", got)
	}
}

// nextRelease publishes release 1.1.0 of demo, its one rule worded otherwise,
// which ships the harness plugin helper as withHarness has it approved.
func nextRelease(t *testing.T, j *journalProcess) {
	t.Helper()
	nextReleaseWith(t, j, []byte("harness module"))
}

// nextReleaseWith is nextRelease, with the harness plugin it ships over module.
func nextReleaseWith(t *testing.T, j *journalProcess, module []byte) {
	t.Helper()
	w := j.sc.out
	w.SeedAnnotatedRelease(lineFrom, "v1.1.0", "demo", map[string]string{
		rulebookFile: releaseFile(strings.Replace(demoBundle(t), `"version": "0.9.0"`, `"version": "1.1.0"`, 1)),
		storedAt:     storedRule, "history.jsonl": "",
		"plugins/helper/1.0.0/plugin.json": string(harnessManifest(module)), "plugins/helper/1.0.0/plugin.wasm": string(module),
	})
	seed := agentStore(t)
	for q, rows := range seed.Selects {
		if len(rows.Columns) == 8 {
			rows.Rows[0][6] = "Wrap every error."
			seed.Selects[q] = rows
		}
	}
	w.SeedStore(seed)
}

// TestUpgradeBringsAHarnessUpToTheTarget: upgrade writes the files of a
// harness the project is opted in to from the target's rules, and one whose
// plugin cannot be opened ends the upgrade before it writes.
// Risk: agents told the rules of the release left behind.
func TestUpgradeBringsAHarnessUpToTheTarget(t *testing.T) {
	t.Parallel()
	for name, unapproved := range map[string]bool{"approved": false, "not approved": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j := withHarness(t, nil, "--agents", "helper", "--apply")
			if code := j.run(); code != exit.Done {
				t.Fatalf("opt in: exit %d\n%s", code, j.told()+sayOf(j))
			}
			index := j.file(".helper/demo-base.md")
			module := []byte("harness module")
			if unapproved {
				module = []byte("changed")
			}
			nextReleaseWith(t, j, module)
			lock := j.file(agentLockPath)
			j.p.Args = []string{"upgrade", "--apply"}
			code := j.run()
			got := j.file(".helper/demo-base.md")
			if unapproved {
				if code == exit.Done || got != index || j.file(agentLockPath) != lock || !strings.Contains(j.told()+sayOf(j), "is not approved") {
					t.Fatalf("exit %d, want it to end before any write\n%s", code, j.told()+sayOf(j))
				}
				return
			}
			if code != exit.Done || !strings.Contains(got, "Wrap every error.") {
				t.Fatalf("exit %d, the rule file: %q\n%s", code, got, j.told()+sayOf(j))
			}
			if l := j.file(agentLockPath); !strings.Contains(l, `"version":"1.1.0"`) || !strings.Contains(l, `"plugin":"helper"`) {
				t.Errorf("the lock: %s", l)
			}
			listed := regexp.MustCompile(`"path":"[^"]*","plugin":"helper"`)
			was, is := listed.FindAllString(lock, -1), listed.FindAllString(j.file(agentLockPath), -1)
			if len(was) == 0 || !slices.Equal(was, is) {
				t.Errorf("the lock listed %v and lists %v", was, is)
			}
		})
	}
}

// TestCheckReportsAStaleRendering: check names an agent file that was edited,
// one that is gone and one the release renders otherwise, and ends done.
// Risk: agents told old rules while check says nothing.
func TestCheckReportsAStaleRendering(t *testing.T) {
	t.Parallel()
	const file = ".helper/demo-base.md"
	for name, c := range map[string]struct {
		change func(j *journalProcess)
		says   string
		mend   string
		// ends is check's exit: an edited or missing file ends it on findings,
		// a stale one is listed and ends done.
		ends int
	}{
		"fresh": {func(*journalProcess) {}, "", "", exit.Done},
		"edited": {func(j *journalProcess) {
			if err := j.sc.out.Ports().Writer.Replace(j.root, file, []byte("mine\n")); err != nil {
				t.Fatal(err)
			}
		}, file + " was edited since gragas wrote it", "move " + file + " away, then type gragas init --agents helper --apply", exit.Findings},
		"a folder": {func(j *journalProcess) {
			if err := j.sc.out.Ports().Writer.Remove(j.root, file); err != nil {
				t.Fatal(err)
			}
			if err := j.sc.out.Ports().Writer.Replace(j.root, file+"/kept", []byte("x\n")); err != nil {
				t.Fatal(err)
			}
		}, file + " is a folder", "move " + file + " away, then type gragas init", exit.Findings},
		"a link": {func(j *journalProcess) {
			if err := j.sc.out.Ports().Writer.Remove(j.root, file); err != nil {
				t.Fatal(err)
			}
			j.sc.out.Link(j.root, file, "elsewhere")
		}, file + " is a link", "move " + file + " away, then type gragas init", exit.Findings},
		"gone": {func(j *journalProcess) {
			if err := j.sc.out.Ports().Writer.Remove(j.root, file); err != nil {
				t.Fatal(err)
			}
		}, file + " is not there, and gragas wrote it", "", exit.Findings},
		"a name that is a command": {func(j *journalProcess) {
			relock(t, j, `"helper"`, `"helper; echo made-up #"`)
			if err := j.sc.out.Ports().Writer.Remove(j.root, file); err != nil {
				t.Fatal(err)
			}
		}, file + " is not there", "type gragas init --agents 'helper; echo made-up #' --apply", exit.NotReady},
		"a path that is a command": {func(j *journalProcess) {
			relock(t, j, file, ".helper/a b;c.md")
			if err := j.sc.out.Ports().Writer.Replace(j.root, ".helper/a b;c.md", []byte("mine\n")); err != nil {
				t.Fatal(err)
			}
		}, "was edited since gragas wrote it", "move '.helper/a b;c.md' away, then", exit.Findings},
		"out of date": {func(j *journalProcess) {
			seed := agentStore(t)
			for q, rows := range seed.Selects {
				if len(rows.Columns) == 8 {
					rows.Rows[0][6] = "Wrap every error."
					seed.Selects[q] = rows
				}
			}
			j.sc.out.SeedStore(seed)
		}, file + " is out of date", "", exit.Done},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j := withHarness(t, nil, "--agents", "helper", "--apply")
			if code := j.run(); code != exit.Done {
				t.Fatalf("opt in: exit %d\n%s", code, j.told()+sayOf(j))
			}
			c.change(j)
			// check looks above the project too
			j.sc.out.Seed(filepath.FromSlash("/"), nil)
			j.sc.out.Shown = nil
			j.p.Args = []string{"check"}
			code := j.run()
			got := j.told() + sayOf(j)
			if code != c.ends {
				t.Fatalf("exit %d, want %d\n%s", code, c.ends, got)
			}
			if c.says == "" && (strings.Contains(got, ".helper/") || strings.Contains(got, "agent files")) {
				t.Errorf("fresh files are reported: %s", got)
			}
			if !strings.Contains(got, c.says) || !strings.Contains(got, c.mend) {
				t.Errorf("want %q and %q in\n%s", c.says, c.mend, got)
			}
		})
	}
}

// TestAHarnessWhoseFilesWouldNotBeMarkdownIsRefused: the rule files take the
// index's ending, and only .md and .mdc are taken, in that case (.MD is not).
// The plugin's manifest check refuses another ending before a plan is made.
// Risk: a plugin that has gragas write files something runs.
func TestAHarnessWhoseFilesWouldNotBeMarkdownIsRefused(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		index string
		code  int
		says  string
	}{
		"a script's ending is refused":     {"INDEX.sh", exit.Failed, "is INDEX.sh, and an index ends in .md or .mdc"},
		"no ending is refused":             {"INDEX", exit.Failed, "is INDEX, and an index ends in .md or .mdc"},
		"an ending in capitals is refused": {"INDEX.MD", exit.Failed, "is INDEX.MD, and an index ends in .md or .mdc"},
		"mdc is taken":                     {"INDEX.mdc", exit.Done, "files written"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j := withHarness(t, nil, "--agents", "helper", "--apply")
			module := []byte("harness module")
			manifest := strings.Replace(string(harnessManifest(module)), "RULES.md", tc.index, 1)
			j.sc.out.SeedApproval(model.Approval{Digest: seedPlugin(j, []byte(manifest), module), Ref: "helper@1.0.0"})
			code := j.run()
			if said := j.told() + sayOf(j); code != tc.code || !strings.Contains(said, tc.says) {
				t.Errorf("exit %d, want %d and %q said\n%s", code, tc.code, tc.says, said)
			}
			if tc.code != exit.Done && (j.has(".helper/"+tc.index) || j.has(agentHistoryPath)) {
				t.Error("something was written")
			}
			if tc.code == exit.Done && !j.has(".helper/"+tc.index) {
				t.Errorf("no index %s was written", tc.index)
			}
		})
	}
}

// TestNothingIsWrittenWhenTheGroundMovedSinceThePlan: the approval is asked
// again and the paths are looked at again as the run writes.
// Risk: a yes to a plan that is used for a plugin no longer approved, or
// through a link put there after it.
func TestNothingIsWrittenWhenTheGroundMovedSinceThePlan(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		move func(j *journalProcess, sum model.Digest) error
		says string
	}{
		"the approval is withdrawn": {func(j *journalProcess, sum model.Digest) error {
			return j.p.World.Trust.Revoke(context.Background(), sum)
		}, "is not approved on this machine"},
		"another bundle is under the name": {func(j *journalProcess, _ model.Digest) error {
			module := []byte("other module")
			j.sc.out.SeedApproval(model.Approval{Digest: seedPlugin(j, harnessManifest(module), module), Ref: "helper@1.0.0"})
			return nil
		}, "changed since the plan was shown"},
		"the harness's folder is a link": {func(j *journalProcess, _ model.Digest) error {
			j.sc.out.Link(j.root, ".helper", "elsewhere")
			return nil
		}, "link"},
		"a file's place is a link": {func(j *journalProcess, _ model.Digest) error {
			j.sc.out.Link(j.root, ".helper/RULES.md", "elsewhere")
			return nil
		}, "link"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j := withHarness(t, nil, "--agents", "helper")
			module := []byte("harness module")
			sum := seedPlugin(j, harnessManifest(module), module)
			lock := j.file(agentLockPath)
			ask := coreapi.ProjectAsk{Files: projectFiles(), Releases: coreapi.Releases{Cache: config.ReleasesDir(j.p.Config.CacheDir), Contracts: j.p.Contract}}
			change := coreapi.AgentsIn(t.Context(), j.p.World, j.root, []string{"helper"}, ask)(
				coreapi.Lines{Command: "gragas init", Applies: "gragas init", Who: "gragas init"}, "run-one", "1.0.0")
			if shown, ok := change.Preview(t.Context()); !ok {
				t.Fatalf("no plan was shown: %+v", shown)
			}
			if err := tc.move(j, sum); err != nil {
				t.Fatal(err)
			}
			out := change.Apply(t.Context(), "")
			said := ""
			if out.Refusal != nil {
				said = fmt.Sprintf("%+v", *out.Refusal)
			}
			if out.Word == model.Done || !strings.Contains(said+fmt.Sprint(out.Cause), tc.says) {
				t.Errorf("ended %q, want it refused saying %q: %+v", out.Word, tc.says, out)
			}
			if len(out.Changes) != 0 || j.file(agentLockPath) != lock || j.has(".helper/demo-base.md") || j.has(agentHistoryPath) {
				t.Errorf("something was written: %q", out.Changes)
			}
		})
	}
}

// TestInitLeavesAnEditedFileOfAHarness: a second opt-in names a file edited
// since gragas wrote it, leaves it and its entry of the lock, and says how to
// have gragas's own text again.
// Risk: a person's text replaced, or left with no word of it.
func TestInitLeavesAnEditedFileOfAHarness(t *testing.T) {
	t.Parallel()
	const file = ".helper/demo-base.md"
	j := withHarness(t, nil, "--agents", "helper", "--apply")
	if code := j.run(); code != exit.Done {
		t.Fatalf("opt in: exit %d\n%s", code, j.told()+sayOf(j))
	}
	lock := j.file(agentLockPath)
	if err := j.sc.out.Ports().Writer.Replace(j.root, file, []byte("mine\n")); err != nil {
		t.Fatal(err)
	}
	code := j.run()
	said := j.told() + sayOf(j)
	if code != exit.Done || j.file(file) != "mine\n" || j.file(agentLockPath) != lock {
		t.Fatalf("exit %d, want the edited file and its entry left\n%s", code, said)
	}
	for _, want := range []string{
		file + ", edited since gragas wrote it: it is left as it is",
		"delete it and run `gragas init --kind project --agents helper` again",
	} {
		if !strings.Contains(said, want) {
			t.Errorf("the run does not say %q\n%s", want, said)
		}
	}
}

// TestInitTakesOutByTheManifestOfAPluginAtHand: with the harness plugin
// installed and approved its manifest decides what an opt-out removes; with it
// unapproved the manifest decides nothing, and the plan says that the plugin
// was not there to confirm the files.
// Risk: a plugin no person approved picking what is removed or kept.
func TestInitTakesOutByTheManifestOfAPluginAtHand(t *testing.T) {
	t.Parallel()
	const file = ".helper/demo-base.md"
	for name, unapproved := range map[string]bool{"approved": false, "not approved": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j := withHarness(t, nil, "--agents", "helper", "--apply")
			if code := j.run(); code != exit.Done {
				t.Fatalf("opt in: exit %d\n%s", code, j.told()+sayOf(j))
			}
			if unapproved {
				seedPlugin(j, harnessManifest([]byte("changed")), []byte("changed"))
			}
			// the dry run prints the plan
			j.p.Args = []string{"init", "--kind", "project", "--no-agents", "helper"}
			j.run()
			said := j.told() + sayOf(j)
			j.p.Args = slices.Concat(j.p.Args, []string{"--apply", "--confirm", "helper"})
			if code := j.run(); code != exit.Done || j.has(file) {
				t.Fatalf("exit %d, want %s removed\n%s", code, file, said)
			}
			if got := strings.Contains(said, "not here to confirm"); got != unapproved {
				t.Errorf("says the plugin was not there: %t, want %t\n%s", got, unapproved, said)
			}
		})
	}
}

// TestUpgradeLeavesAnEditedFileOfAHarness: upgrade writes no edited file of a
// harness, keeps its entry of the lock as gragas wrote it and names it.
// Risk: a person's text replaced by the next release.
func TestUpgradeLeavesAnEditedFileOfAHarness(t *testing.T) {
	t.Parallel()
	const file = ".helper/demo-base.md"
	j := withHarness(t, nil, "--agents", "helper", "--apply")
	if code := j.run(); code != exit.Done {
		t.Fatalf("opt in: exit %d\n%s", code, j.told()+sayOf(j))
	}
	wrote := digest.Prefixed([]byte(j.file(file)))
	if err := j.sc.out.Ports().Writer.Replace(j.root, file, []byte("mine\n")); err != nil {
		t.Fatal(err)
	}
	nextRelease(t, j)
	j.p.Args = []string{"upgrade", "--apply"}
	code := j.run()
	said := j.told() + sayOf(j)
	if code != exit.Done || j.file(file) != "mine\n" {
		t.Fatalf("exit %d, want the edited file left\n%s", code, said)
	}
	if l := j.file(agentLockPath); !strings.Contains(l, `"version":"1.1.0"`) || !strings.Contains(l, wrote) {
		t.Errorf("the lock: %s", l)
	}
	if !strings.Contains(said, file+", edited since gragas wrote it: it is left as it is") {
		t.Errorf("the run does not name the file:\n%s", said)
	}
}

// TestAnAppliedRunNamesTheFileItLeft: a run given --apply at once prints no
// plan, so its closing words name each file of a harness it left: a refresh
// that writes another file, and an opt-out, after which no list holds it,
// and, where the plugin is gone, each file it removed with no plugin to
// confirm it.
// Risk: a person told nothing of a file that keeps old rules.
func TestAnAppliedRunNamesTheFileItLeft(t *testing.T) {
	t.Parallel()
	const file = ".helper/demo-base.md"
	t.Run("refresh", func(t *testing.T) {
		t.Parallel()
		j := withHarness(t, nil, "--agents", "helper", "--apply")
		if code := j.run(); code != exit.Done {
			t.Fatalf("opt in: exit %d\n%s", code, j.told()+sayOf(j))
		}
		w := j.sc.out.Ports().Writer
		if err := w.Replace(j.root, file, []byte("mine\n")); err != nil {
			t.Fatal(err)
		}
		if err := w.Remove(j.root, ".helper/RULES.md"); err != nil {
			t.Fatal(err)
		}
		code := j.run()
		said := j.told() + sayOf(j)
		if code != exit.Done || !j.has(".helper/RULES.md") || !strings.Contains(said, file+", edited since gragas wrote it: it is left as it is") {
			t.Errorf("exit %d, the run does not name %s\n%s", code, file, said)
		}
	})
	t.Run("opt-out", func(t *testing.T) {
		t.Parallel()
		j := optedIn(t, "--no-agents", "helper", "--apply", "--confirm", "helper")
		code := j.run()
		said := j.told() + sayOf(j)
		for _, want := range []string{".helper/go.md, edited since gragas wrote it: it is left as it is", ".helper/dir.md is a folder", "yours to keep or delete", "removed .helper/RULES.md, which the plugin helper was not here to confirm"} {
			if code != exit.Done || !strings.Contains(said, want) {
				t.Errorf("exit %d, the run does not say %q\n%s", code, want, said)
			}
		}
	})
}

// TestOptingInAndOutKeepsAnotherPluginsFiles: the list of the files written
// keeps another plugin's entry through both. Risk: a file no run can tell is
// gragas's any more.
func TestOptingInAndOutKeepsAnotherPluginsFiles(t *testing.T) {
	t.Parallel()
	const other = `{"digest":"` + "sha256:2d711642b726b04401627ca9fbac32f5c8530fb1903cc4db02258717921a4881" + `","path":"ZZ.md","plugin":"zz-helper"}`
	j := withHarness(t, nil, "--agents", "helper", "--apply")
	lock := strings.Replace(j.file(agentLockPath), `"version":"1.0.0"}],`, `"version":"1.0.0"},{"digest":"sha256:2d711642b726b04401627ca9fbac32f5c8530fb1903cc4db02258717921a4881","name":"zz-helper","version":"1.0.0"}],`, 1)
	lock = strings.Replace(lock, `"written":[]`, `"written":[`+other+`]`, 1)
	if err := j.sc.out.Ports().Writer.Replace(j.root, agentLockPath, []byte(lock)); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "--agents", "helper", "--apply"}, {"init", "--no-agents", "helper", "--apply", "--confirm", "helper"}} {
		j.p.Args = args
		if code := j.run(); code != exit.Done {
			t.Fatalf("%v: exit %d\n%s", args, code, j.told()+sayOf(j))
		}
		if got := j.file(agentLockPath); !strings.Contains(got, other) {
			t.Errorf("after %v the lock is %s", args, got)
		}
	}
}

// TestAnOptOutIsRefusedWhereThePluginCannotBeAskedAfter: a list of the
// installed plugins, or of this machine's approvals, that cannot be read ends
// the opt-out with nothing written. Risk: a harness's files left behind, or
// taken for another's, because a plugin that is here was taken as not here.
func TestAnOptOutIsRefusedWhereThePluginCannotBeAskedAfter(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		broken func(p *port.Ports)
		says   string
	}{
		"the installed plugins": {func(p *port.Ports) { p.Bundles = bundlesUnread{p.Bundles} }, "could not be listed"},
		"the approvals":         {func(p *port.Ports) { p.Trust = trustUnread{p.Trust} }, "the approvals of this machine"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j := withHarness(t, nil, "--agents", "helper", "--apply")
			if code := j.run(); code != exit.Done {
				t.Fatalf("opt in: exit %d\n%s", code, j.told()+sayOf(j))
			}
			lock := j.file(agentLockPath)
			p := j.p.World
			c.broken(&p)
			change := coreapi.AgentsOut(p, j.root, []string{"helper"}, coreapi.Lines{Command: "gragas init", Applies: "gragas init", Who: "gragas init"}, "run-out", "1.0.0")
			out, ok := change.Preview(t.Context())
			if ok || !strings.Contains(fmt.Sprint(out.Cause), c.says) {
				t.Errorf("planned %v, ended %q, want it refused saying %q: %v", ok, out.Word, c.says, out.Cause)
			}
			if j.file(agentLockPath) != lock || !j.has(".helper/demo-base.md") {
				t.Errorf("something was changed: %q", out.Changes)
			}
		})
	}
}

type bundlesUnread struct{ port.Bundles }

func (bundlesUnread) List(context.Context, string) ([]model.PluginRef, error) {
	return nil, errors.New("read refused")
}

type trustUnread struct{ port.Trust }

func (trustUnread) Approved(context.Context, model.Digest) (bool, error) {
	return false, errors.New("read refused")
}

// relock writes the project's lock again with was replaced by is, as a pull
// request can.
func relock(t *testing.T, j *journalProcess, was, is string) {
	t.Helper()
	lock := strings.ReplaceAll(j.file(agentLockPath), was, is)
	if err := j.sc.out.Ports().Writer.Replace(j.root, agentLockPath, []byte(lock)); err != nil {
		t.Fatal(err)
	}
}

// TestAgentFilesReadTheHistoryTheRunOpens: the World of the real program holds
// no history, and a run that needs one opens its own. --agents reads the
// project's tracked files, and check holds the agent files to the same ones.
// Risk: a test World that already holds a history hides a command no real
// project can run.
func TestAgentFilesReadTheHistoryTheRunOpens(t *testing.T) {
	t.Parallel()
	j := withHarness(t, nil, "--agents", "helper", "--apply")
	h := j.p.World.History
	j.p.World.History = NoHistory{}
	opens := func(string) (port.History, error) { return h, nil }
	none := func(string) (port.History, error) { return nil, ErrNoGit }
	said := func() (int, string) {
		j.sc.out.Shown = nil
		code := j.run()
		return code, j.told() + sayOf(j)
	}
	j.p.History = none
	if code, got := said(); code != exit.NotReady || !strings.Contains(got, "programs.git") || j.has(".helper/RULES.md") {
		t.Fatalf("init --agents with no git: exit %d\n%s", code, got)
	}
	j.p.History = opens
	if code, got := said(); code != exit.Done || j.file(".helper/RULES.md") == "" {
		t.Fatalf("init --agents: exit %d\n%s", code, got)
	}
	// check looks above the project too
	j.sc.out.Seed(filepath.FromSlash("/"), nil)
	j.p.Args = []string{"check"}
	if code, got := said(); code != exit.Done || strings.Contains(got, "agent files") || strings.Contains(got, "out of date") {
		t.Errorf("check of fresh files: exit %d\n%s", code, got)
	}
	seed := agentStore(t)
	for q, rows := range seed.Selects {
		if len(rows.Columns) == 8 {
			rows.Rows[0][6] = "Wrap every error."
			seed.Selects[q] = rows
		}
	}
	j.sc.out.SeedStore(seed)
	if code, got := said(); !strings.Contains(got, "demo-base.md is out of date") {
		t.Errorf("check of stale files: exit %d\n%s", code, got)
	}
	j.p.History = none
	if code, got := said(); code != exit.NotReady || !strings.Contains(got, "the agent files were not held") || strings.Contains(got, "out of date") {
		t.Errorf("check with no git: exit %d\n%s", code, got)
	}
}
