package coreapi_test

import (
	"encoding/json"
	"maps"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAProjectThatNamesThePlaceIsBuiltTheFileItsReleaseShipsNone: every binding
// of the tool waits for a place, so the release ships no file for it; a project
// that names the place is held to the file its plugin builds, and one that
// names none has no file of the tool. A rule of the project's own is no part of
// what the release held, and two waiting rules that stand apart in the
// project's book are no refusal. A release whose book has no entry of the tool
// ships no file for it either, whether the tool builds or not: a project is not
// asked for one, and has what the plugin builds. Refused: an answer with no
// file where an entry is on, entries left to a project whose tool builds
// nothing, and a file the release should list and doesn't.
//
// Risk: the release has no file to place, and no project can use the tool.
func TestAProjectThatNamesThePlaceIsBuiltTheFileItsReleaseShipsNone(t *testing.T) {
	t.Parallel()
	const built = "deny ui/**\n"
	const named = `"places":{"views":["ui/**"]},`
	one := oneStandinRule(t)
	waits := func(book string) string {
		const was = `"key": "a", "target": "source", "severity": "error",`
		return strings.Replace(one(book), was, was+` "options": {"deny": [null]}, "fills": {"/deny/0": "views"},`, 1)
	}
	// a second rule waits on the same key and brings other options, which stand
	// apart in a book that holds nothing of the plugin's members_add
	twice := func(book string) string {
		var read map[string]any
		if err := json.Unmarshal([]byte(waits(book)), &read); err != nil {
			t.Fatal(err)
		}
		in, _ := read["book"].(map[string]any)
		rules, _ := in["rules"].([]any)
		for _, r := range rules {
			if rule, _ := r.(map[string]any); rule["id"] == "go.errors.1" {
				data, err := json.Marshal(rule)
				if err != nil {
					t.Fatal(err)
				}
				var second any
				other := strings.NewReplacer(`"go.errors.1"`, `"go.errors.2"`, `{"deny":[null]}`, `{"deny":[null,"x"]}`).Replace(string(data))
				if err := json.Unmarshal([]byte(other), &second); err != nil {
					t.Fatal(err)
				}
				in["rules"] = append(rules, second)
			}
		}
		data, err := json.Marshal(read)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	// two rules that wait for nothing and join by the plugin's members_add, so
	// the release holds an entry of them
	plain := func(book string) string {
		return strings.NewReplacer(`[null,"x"]`, `{"x":true}`, `[null]`, `{"y":true}`, `"fills":{"/deny/0":"views"},`, "").Replace(twice(book))
	}
	// the tool's one rule is proposed, which a release holds no entry of
	proposed := func(book string) string {
		return inRule(t, one(book), "go.errors.1", func(rule map[string]any) { rule["status"] = "proposed" })
	}
	// of two rules that wait for nothing, one is proposed and one in force
	beside := func(book string) string {
		return inRule(t, plain(book), "go.errors.2", func(rule map[string]any) { rule["status"] = "proposed" })
	}
	// the tool's one rule binds it at a target its plugin doesn't serve
	unserved := func(book string) string {
		return strings.Replace(one(book), `"key": "a", "target": "source"`, `"key": "a", "target": "migration"`, 1)
	}
	const inputs = `"inputs": ["standin.conf"]`
	adds := []string{`"needs": []`, `"needs": ["members-add"], "members_add": [{"key": "a", "options": ["deny"]}]`}
	const build = `"provides": ["entries", "build"], "build": {"names": ["standin.conf"], "inputs": [], "mark": false, "own": "project.json"}`
	// a rule of the project's own, with a plain entry of the tool
	own := ownRuleProject(t)
	delete(own, verifyPin)
	const ownAtRules = "own/language/acme/rules/errors.jsonl"
	own[ownAtRules] = strings.Replace(own[ownAtRules], `"tool":"lint-b","target":"source","entry":"own-wrap"`, `"tool":"standin","target":"source","entry":"d"`, 1)
	own["own/tools.jsonl"] = strings.ReplaceAll(own["own/tools.jsonl"], "lint-b", "standin")
	installs := func(w *porttest.World, root model.Root, mute, defaults bool) *porttest.StandinPlugin {
		w.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
			read, ok := bookIn(data)
			read.Vocabulary.Places = []model.Place{{ID: "views", Shape: "paths", Line: "where the views lie", Example: `["a/**"]`}}
			return read, ok
		})
		p := reads(w, root)
		p.Facts.Build.Inputs = nil
		p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
			return plugin.EntriesResponse{Entries: entriesIn(presetKeys)}, nil
		}
		p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
			out := plugin.BuildResponse{Files: []plugin.BuiltFile{}}
			if defaults || !mute && len(in.Packages) > 0 && len(in.Packages[0].Entries) > 0 {
				out.Files = append(out.Files, plugin.BuiltFile{Path: "standin.conf", Role: plugin.RoleBuilt, Text: built})
			}
			return out, nil
		}
		return p
	}
	for name, c := range map[string]struct {
		members, have string
		gone, differs bool
		bare          bool
		bundle        func(string) string
		files         map[string]string
		pinTop        string
		placed, mute  bool
		manifest      []string
		refused       string
		// unbound says no rule in force binds the tool, so nothing is said of
		// it; defaults has its plugin answer a file with no entry given.
		unbound, defaults bool
	}{
		"the built file":    {members: named, have: built},
		"another file":      {members: named, have: "deny nothing\n", differs: true},
		"no place is named": {gone: true, bare: true},
		"a rule of the project's own binds the tool": {pinTop: `"own":"own","name":"acme",`, have: built, files: own, placed: true},
		"two waiting rules stand apart":              {gone: true, bare: true, bundle: twice},
		"no file for an entry that is on":            {members: named, gone: true, bare: true, mute: true, refused: "builds no standin.conf"},
		"the tool builds nothing":                    {gone: true, bare: true, manifest: []string{build, `"provides": ["entries"]`}, refused: "presets/standin/standin.conf"},
		"the release lost a file it should list":     {gone: true, bare: true, bundle: plain, manifest: adds, refused: "presets/standin/standin.conf"},
		"a proposed rule alone":                      {gone: true, bare: true, bundle: proposed, unbound: true},
		"a proposed rule alone, and a file is built": {have: built, bundle: proposed, unbound: true, defaults: true},
		"no rule":                               {gone: true, bare: true, bundle: oneGoRule(t), unbound: true},
		"no rule, and a file is built":          {have: built, bundle: oneGoRule(t), unbound: true, defaults: true},
		"no entry, and the tool builds nothing": {gone: true, bare: true, bundle: proposed, unbound: true, manifest: []string{build, `"provides": ["entries"]`}},
		"a target the plugin does not serve":    {gone: true, bare: true, bundle: unserved},
		"a proposed rule beside one in force":   {gone: true, bare: true, bundle: beside, refused: "the release lists no presets/standin/standin.conf"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"ui/a.go": "package ui\n"}
			maps.Copy(files, c.files)
			bundle := c.bundle
			if bundle == nil {
				bundle = waits
			}
			got, _, err := placedProject{
				bundle: bundle, unshipped: true, members: c.members, pinTop: c.pinTop, have: c.have, held: built, gone: c.gone, bare: c.bare,
				files:    files,
				manifest: append([]string{inputs, `"inputs": []`}, c.manifest...),
				install: runsBy(func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
					return installs(w, root, c.mute, c.defaults)
				}, "standin run"),
			}.check(t)
			if err != nil {
				t.Fatal(err)
			}
			said := everythingSaid(got)
			if c.refused != "" {
				if !strings.Contains(said, c.refused) {
					t.Errorf("check does not refuse with %q: %s", c.refused, said)
				}
				return
			}
			if strings.Contains(said, "were not held to release") {
				t.Errorf("check did not hold the placed files: %s", said)
			}
			if c.members == "" && !c.placed && strings.Contains(said, "standin run") {
				t.Errorf("check asks for the run line of a tool with no file: %s", said)
			}
			if says := strings.Contains(said, "no file is placed for standin: "); c.members == "" && !c.placed && says == c.unbound {
				t.Errorf("that no file is placed is said: %t, want %t: %s", says, !c.unbound, said)
			}
			if strings.Contains(said, "standin.conf") != c.differs {
				t.Errorf("that the file differs is said: %t, want %t: %s", !c.differs, c.differs, said)
			}
		})
	}
}

// inRule is the rulebook file book with its rule id as change leaves it.
func inRule(t *testing.T, book, id string, change func(rule map[string]any)) string {
	t.Helper()
	var read map[string]any
	if err := json.Unmarshal([]byte(book), &read); err != nil {
		t.Fatal(err)
	}
	in, _ := read["book"].(map[string]any)
	rules, _ := in["rules"].([]any)
	found := false
	for _, r := range rules {
		if rule, _ := r.(map[string]any); rule["id"] == id {
			change(rule)
			found = true
		}
	}
	if !found {
		t.Fatalf("the bundle holds no rule %s", id)
	}
	data, err := json.Marshal(read)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
