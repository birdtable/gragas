package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	hoststore "github.com/birdtable/gragas/internal/host/store"
)

// twoReleases is two rulebooks, each with its own made-files scope, and what
// the pin declares over both.
type twoReleases struct {
	// tag, where set, gives each rulebook a rule scoped to the scope made-files
	// and one exempt where tag alone holds
	tag string
	// kinds adds a kind dimension in the place of the tag gen
	kinds bool
	// matchers and relations are each rulebook's own rows
	matchers, relations [2]string
	// scoped are the tags the scope made-files takes
	scoped []string
	// at is the rulebook whose rule from is written to
	at       int
	from, to string
	declare  string
}

// project is a project of both declaring c.declare.
func (c twoReleases) project(t *testing.T) (config.Config, string) {
	t.Helper()
	froms := [2]string{fixtureRelease(t), fixtureRelease(t)}
	for i, from := range froms {
		release := filepath.Join(from, "1.0.0")
		add := func(file, rows string) { writeIn(t, release, file, readIn(t, release, file)+rows) }
		if c.kinds {
			add("dimensions.jsonl", `{"description":"what a project is","dimension_id":"kind","when_missing":"nothing"}`+"\n")
			add("tags.jsonl", `{"description":"Library","dimension_id":"kind","name":"Library","position":1,"tag_id":"kind.library"}`+"\n"+
				`{"description":"Service","dimension_id":"kind","name":"Service","position":2,"tag_id":"kind.service"}`+"\n")
		} else {
			add("tags.jsonl", `{"description":"A made file","dimension_id":"language","name":null,"position":2,"tag_id":"gen"}`+"\n"+
				`{"description":"A tool wrote it","dimension_id":"language","name":null,"position":3,"tag_id":"tooled"}`+"\n")
		}
		add("scopes.jsonl", `{"description":"made files","scope_id":"made-files"}`+"\n")
		for _, tag := range c.scoped {
			add("scope_tags.jsonl", `{"is_excluded":false,"scope_id":"made-files","tag_id":"`+tag+`"}`+"\n")
		}
		add("tag_matchers.jsonl", c.matchers[i])
		if c.relations[i] != "" {
			add("tag_relations.jsonl", c.relations[i])
		}
		if c.tag != "" {
			scoped := `{"id":"go.errors.1` + strconv.Itoa(i) + `","statement":"Scoped by ` + strconv.Itoa(i) + `.","strength":"must","status":"active","origin":"authored","scopes":["made-files"],"tags":["go","go.errors"],"reasoning":{"definition":"d","pros":["p"],"cons":[]}}`
			exempt := `{"id":"go.errors.2` + strconv.Itoa(i) + `","statement":"Exempt by ` + strconv.Itoa(i) + `.","strength":"must","status":"active","origin":"authored","scopes":["go-files"],"exemptions":[{"scope":"only-made","reason":"made"}],"tags":["go","go.errors"],"reasoning":{"definition":"d","pros":["p"],"cons":[]}}`
			add("scopes.jsonl", `{"description":"made alone","scope_id":"only-made"}`+"\n")
			add("scope_tags.jsonl", `{"is_excluded":false,"scope_id":"only-made","tag_id":"`+c.tag+`"}`+"\n")
			add("code/go/rules/errors.jsonl", scoped+"\n"+exempt+"\n")
		}
		if i == c.at && c.from != "" {
			edit(t, release, "code/go/rules/errors.jsonl", c.from, c.to)
		}
		if i == 1 {
			edit(t, release, "rulebook.json", `"name": "example"`, `"name": "second"`)
			edit(t, release, "code/go/rules/errors.jsonl", "handled or passed on", "never dropped")
		}
	}
	cfg, dir := projectOfReleases(t, froms[:], []string{"example", "second"})
	if c.declare != "" {
		declareTag(t, dir, c.declare)
	}
	return cfg, dir
}

// said is what the command of args says over the project at dir.
func said(t *testing.T, cfg config.Config, dir string, args ...string) (int, string) {
	t.Helper()
	return ranOver(t.Context(), t, cfg, dir, hoststore.New(storeFiles(), nil, coreapi.StoreFill()...), args...)
}

// rules is what agent-rules says of the two.
func (c twoReleases) rules(t *testing.T) (int, string) {
	t.Helper()
	cfg, dir := c.project(t)
	return said(t, cfg, dir, "query", "agent-rules", "--json")
}

// declareTag adds tag to the pin of the project at dir, and commits it.
func declareTag(t *testing.T, dir, tag string) {
	t.Helper()
	for _, p := range []string{".gragas/rulebook.json", ".gragas/pin.json"} {
		b, err := os.ReadFile(filepath.Join(dir, p))
		if err != nil || !strings.Contains(string(b), `"part:go"`) {
			continue
		}
		data := strings.Replace(string(b), `"part:go"`, `"part:go", "`+tag+`"`, 1)
		if err := os.WriteFile(filepath.Join(dir, p), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		configtest.MustGit(t, dir, nil, "commit", "-q", "-am", "declare")
		return
	}
	t.Fatal("no pin that declares part:go")
}

// TestEachRulebooksScopeIsReadByItsOwnTags: with two rulebooks a rule holds
// where check holds it: its scope and exemptions are its own release's, a tag
// the pin declares reaches both, and a tag that is one in every rulebook is
// refused where the two give it by other paths. Planted failure: the scopes are
// read from the summed tables, and a rule leaves the agent files without a word.
func TestEachRulebooksScopeIsReadByItsOwnTags(t *testing.T) {
	t.Parallel()
	const (
		made     = `{"matcher_kind":"path","name":null,"pattern":"**/*.gen.go","tag_id":"gen"}` + "\n"
		byDep    = `{"matcher_kind":"dependency","name":"example.com/gen","pattern":null,"tag_id":"gen"}` + "\n"
		declared = `{"matcher_kind":"declared","name":"gen","pattern":null,"tag_id":"gen"}` + "\n"
		library  = `{"matcher_kind":"path","name":null,"pattern":"library/**","tag_id":"kind.library"}` + "\n"
		everyGo  = `{"matcher_kind":"path","name":null,"pattern":"**/*.go","tag_id":"kind.library"}` + "\n"
		ofPart   = `{"matcher_kind":"path","name":null,"pattern":"lib/**","tag_id":"go"}` + "\n"
		implies  = `{"related_tag_id":"tooled","relation":"implies","tag_id":"gen"}` + "\n"
		must     = `"strength":"must"`
		exempt   = must + `,"exemptions":[{"scope":"made-files","reason":"a tool made it"}]`
		goFiles  = `"scopes":["go-files"]`
		madeOnly = `"scopes":["made-files"]`
	)
	gen, tooled, kind := []string{"gen", "lang-go"}, []string{"tooled", "lang-go"}, []string{"kind.library"}
	none := [2]string{}
	for name, c := range map[string]struct {
		twoReleases
		// refused is the tag the two are refused by, "" where they load
		refused string
	}{
		"control: the pin declares it":  {twoReleases{matchers: none, scoped: gen, at: 1, from: goFiles, to: madeOnly, declare: "language:gen"}, ""},
		"path, then declared":           {twoReleases{matchers: [2]string{made, declared}, scoped: gen, at: 1, from: goFiles, to: madeOnly, declare: "language:gen"}, ""},
		"path, then nothing":            {twoReleases{matchers: [2]string{made, ""}, scoped: gen, at: 1, from: goFiles, to: madeOnly, declare: "language:gen"}, ""},
		"path, then a tag that implies": {twoReleases{matchers: [2]string{made, ""}, relations: [2]string{"", implies}, scoped: tooled, at: 1, from: goFiles, to: madeOnly, declare: "language:gen"}, ""},
		"a dependency beside the path":  {twoReleases{matchers: [2]string{made, made + byDep}, scoped: []string{"gen"}, from: must, to: exempt}, ""},
		"control: a kind":               {twoReleases{kinds: true, matchers: none, scoped: kind, from: must, to: exempt, declare: "kind:service"}, ""},
		"a kind by path in one":         {twoReleases{kinds: true, matchers: [2]string{"", everyGo}, scoped: kind, from: must, to: exempt, declare: "kind:service"}, "kind.library"},
		"a kind by other paths":         {twoReleases{kinds: true, matchers: [2]string{library, everyGo}, scoped: kind, from: must, to: exempt, declare: "kind:service"}, "kind.library"},
		"a part by path in one":         {twoReleases{matchers: [2]string{"", ofPart}, scoped: gen, from: must, to: exempt}, "go"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			code, said := c.rules(t)
			if c.refused != "" {
				if want := "give the tag " + c.refused + " by other paths"; code == 0 || !strings.Contains(said, want) {
					t.Errorf("exit %d, no refusal %q in\n%s", code, want, said)
				}
				return
			}
			for _, want := range []string{"handled or passed on", "never dropped"} {
				if code != 0 || !strings.Contains(said, want) {
					t.Errorf("exit %d, no %q in\n%s", code, want, said)
				}
			}
		})
	}
}

// TestTheAgentFilesOfTwoHoldTheRulesExplainHolds: whatever kind of matcher each
// of two rulebooks gives a tag they share, a rule scoped to it and one exempt in
// it are in the agent files exactly where explain, which reads the joined book
// as check does, holds them for a file; a kind a path gives in one rulebook alone is refused.
// Planted failure: the scopes are read from the summed tables.
func TestTheAgentFilesOfTwoHoldTheRulesExplainHolds(t *testing.T) {
	t.Parallel()
	kinds := []string{"path", "dependency", "declared", "none"}
	row := func(kind, tag string) string {
		switch kind {
		case "path":
			return `{"matcher_kind":"path","name":null,"pattern":"**/*.gen.go","tag_id":"` + tag + `"}` + "\n"
		case "dependency":
			return `{"matcher_kind":"dependency","name":"example.com/gen","pattern":null,"tag_id":"` + tag + `"}` + "\n"
		case "declared":
			return `{"matcher_kind":"declared","name":"gen","pattern":null,"tag_id":"` + tag + `"}` + "\n"
		}
		return ""
	}
	for _, of := range []struct {
		tag, declare string
		oneTag       bool
	}{{"gen", "language:gen", false}, {"kind.library", "kind:library", true}} {
		for _, first := range kinds {
			for _, second := range kinds {
				t.Run(of.tag+"/"+first+"/"+second, func(t *testing.T) {
					t.Parallel()
					c := twoReleases{kinds: of.oneTag, matchers: [2]string{row(first, of.tag), row(second, of.tag)}, scoped: []string{of.tag, "lang-go"}, tag: of.tag, declare: of.declare}
					cfg, dir := c.project(t)
					code, files := said(t, cfg, dir, "query", "agent-rules", "--json")
					if of.oneTag && (first == "path") != (second == "path") {
						if want := "give the tag " + of.tag + " by other paths"; code == 0 || !strings.Contains(files, want) {
							t.Errorf("exit %d, no refusal %q in\n%s", code, want, files)
						}
						return
					}
					stated, held := said(t, cfg, dir, "explain", "main.go", "--json")
					if code != 0 || stated != 0 {
						t.Fatalf("agent-rules exit %d, status exit %d:\n%s\n%s", code, stated, files, held)
					}
					for i := range 2 {
						n := strconv.Itoa(i)
						for id, statement := range map[string]string{"go.errors.1" + n: "Scoped by " + n, "go.errors.2" + n: "Exempt by " + n} {
							if holds := strings.Contains(held, id+`"`); holds != strings.Contains(files, statement) {
								t.Errorf("explain holds %s for main.go: %t, the agent files: %t\n%s", id, holds, !holds, files)
							}
						}
					}
				})
			}
		}
	}
}
