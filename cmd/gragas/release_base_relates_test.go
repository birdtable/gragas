package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// wrapBinding is a rule's binding of one entry of vet at severity.
func wrapBinding(rule, severity string) string {
	return `{"rule_id":"` + rule + `","n":1,"tool_id":"vet","target":"source","entry":"wrapcheck","severity":"` + severity + `","rung":3,"run_point":"push"}` + "\n"
}

// relatedOver is a rulebook on the release of the rulebook company, whose one
// rule base.general.1 sets wrapcheck to error: its own rule base.general.2
// relates to other by relation, and sets the same entry to severity.
type relatedOver struct {
	dir    string
	run    func(...string) (int, string)
	commit func()
}

// related is what more a relatedOver is made with.
type related struct {
	// apart has the two rules apply to packages of different kinds
	apart bool
	// winner is the rule a decision gives vet wrapcheck to
	winner string
	// tamper rewrites the base's release in its folder
	tamper func(folder string)
}

func newRelatedOver(t *testing.T, lock, relation, other, severity string, more ...related) relatedOver {
	t.Helper()
	var how related
	for _, m := range more {
		how = m
	}
	const tool = `{"tool_id":"vet","description":"The compiler's own checks.","hand_written_presets":true}` + "\n"
	_, baseDir, baseRun, _ := tablesProject(t)
	edit(t, baseDir, "rulebook.json", `"my-rules"`, `"company"`)
	edit(t, baseDir, "rules.jsonl", `"proposed"`, `"active"`)
	writeIn(t, baseDir, "tools.jsonl", tool)
	writeIn(t, baseDir, "bindings.jsonl", wrapBinding("base.general.1", "error"))
	if lock != "" {
		edit(t, baseDir, "rulebook.json", "{", `{`+lock)
	}
	scoped := func(dir, rule, scope, kind string) {
		t.Helper()
		if !how.apart {
			return
		}
		tags, err := os.ReadFile(filepath.Join(dir, "tags.jsonl"))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		writeIn(t, dir, "tags.jsonl", string(tags)+`{"tag_id":"`+kind+`","dimension_id":"kind","description":"A kind."}`+"\n")
		writeIn(t, dir, "scopes.jsonl", `{"scope_id":"`+scope+`","description":"One kind."}`+"\n")
		writeIn(t, dir, "scope_tags.jsonl", `{"scope_id":"`+scope+`","tag_id":"`+kind+`","is_excluded":false}`+"\n")
		writeIn(t, dir, "rule_scopes.jsonl", `{"rule_id":"`+rule+`","scope_id":"`+scope+`"}`+"\n")
	}
	scoped(baseDir, "base.general.1", "services", "kind.service")
	// the rows above are written by hand: this puts each in its canonical form
	if code, said := baseRun("validate", "--apply"); code != 0 {
		t.Fatalf("validate of the base: exit %d\n%s", code, said)
	}
	versions := testenv.TempDir(t)
	if code, said := baseRun("release", "--releases", versions, "--apply"); code != 0 {
		t.Fatalf("the base's release: exit %d\n%s", code, said)
	}
	folders, err := os.ReadDir(versions)
	if err != nil || len(folders) != 1 {
		t.Fatalf("the base's releases: %v (%v)", folders, err)
	}
	if how.tamper != nil {
		how.tamper(filepath.Join(versions, folders[0].Name()))
	}

	_, dir, run, commit := tablesProject(t)
	edit(t, dir, "rules.jsonl", "base.general.1", "base.general.2")
	edit(t, dir, "rules.jsonl", "Say why.", "Say where.")
	edit(t, dir, "rules.jsonl", `"proposed"`, `"active"`)
	// as the base's own, which is in its canonical form
	writeIn(t, dir, "tools.jsonl", readIn(t, baseDir, "tools.jsonl"))
	writeIn(t, dir, "bindings.jsonl", wrapBinding("base.general.2", severity))
	if relation != "" {
		writeIn(t, dir, "rule_relations.jsonl", `{"rule_id":"base.general.2","relation":"`+relation+`","related_rule_id":"`+other+`"}`+"\n")
	}
	scoped(dir, "base.general.2", "libraries", "kind.library")
	if how.winner != "" {
		writeIn(t, dir, "decisions.jsonl", `{"decision_id":"wrapcheck","title":"Wrapcheck","text":"Settled.","who":"maintainers","decided_on":"2026-01-02","cited_sources":[],"cited_rules":[],"cited_bindings":["`+how.winner+` vet wrapcheck"],"rejected":[]}`+"\n")
	}
	was := regexp.MustCompile(`\n\s*"base": \{[^}]*\},`).ReplaceAllString(readIn(t, dir, "rulebook.json"), "")
	on := func(print string) {
		t.Helper()
		writeIn(t, dir, "rulebook.json", strings.Replace(was, "{", "{\n  "+`"base": {"name": "company", "version": "`+folders[0].Name()+`", "source": "`+filepath.ToSlash(versions)+`", "fingerprint": "`+print+`"},`, 1))
	}
	on("")
	_, said := run("release", "--releases", testenv.TempDir(t), "--apply")
	on(regexp.MustCompile(`t2:[0-9a-f]+`).FindString(said))
	// as for the base; where the relation is refused this ends findings, and
	// has written the rows all the same
	run("validate", "--apply")
	commit()
	return relatedOver{dir: dir, run: run, commit: commit}
}

// TestAnOwnRuleMayBeRelatedToARuleOfItsBase: a rulebook on a base loads its own
// files with a relation to a rule of the base, which check then reads, so a
// declared conflict and a decision settle an entry the two set.
//
// Risk: the load of the own files holds the relation's key, so such a rulebook
// never checks or releases; or a relation to no rule is passed over.
func TestAnOwnRuleMayBeRelatedToARuleOfItsBase(t *testing.T) {
	t.Parallel()
	done := func(t *testing.T, r relatedOver, args ...string) {
		t.Helper()
		if code, said := r.run(args...); code != 0 {
			t.Errorf("gragas %v: exit %d\n%s", args, code, said)
		}
	}
	t.Run("a decision for the own rule", func(t *testing.T) {
		t.Parallel()
		r := newRelatedOver(t, "", "conflicts", "base.general.1", "warning", related{winner: "base.general.2"})
		done(t, r, "check")
		done(t, r, "validate")
		releases := testenv.TempDir(t)
		done(t, r, "release", "--releases", releases, "--apply")
		if made, err := os.ReadDir(releases); err != nil || len(made) != 1 {
			t.Errorf("the releases: %v (%v), want one", made, err)
		}
		if !strings.Contains(readIn(t, r.dir, "history.jsonl"), `"release"`) {
			t.Error("the release wrote no record")
		}
		r.commit()
		done(t, r, "check")
	})
	t.Run("a looser one over a locked rule", func(t *testing.T) {
		t.Parallel()
		r := newRelatedOver(t, `"lock":["base.general.1"],`, "conflicts", "base.general.1", "warning", related{winner: "base.general.2"})
		const want = "base.general.1 is locked by the rulebook company"
		for _, args := range [][]string{{"check"}, {"release", "--releases", testenv.TempDir(t), "--apply"}} {
			if code, said := r.run(args...); code == 0 || !strings.Contains(said, want) {
				t.Errorf("gragas %v: exit %d, want %q\n%s", args, code, want, said)
			}
		}
	})
	// the value the preset then holds is judged with a plugin's stand-in, in
	// internal/core/api
	t.Run("a decision for the base's rule", func(t *testing.T) {
		t.Parallel()
		r := newRelatedOver(t, "", "conflicts", "base.general.1", "warning", related{winner: "base.general.1"})
		done(t, r, "check")
		done(t, r, "validate")
		releases := testenv.TempDir(t)
		done(t, r, "release", "--releases", releases, "--apply")
		r.commit()
		done(t, r, "check")
	})
	for name, other := range map[string]string{"a rule nobody has": "base.general.9", "a rule of the base it skips": "base.general.1"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newRelatedOver(t, "", "relates", other, "error")
			if other == "base.general.1" {
				edit(t, r.dir, "rulebook.json", "{", `{"skip":[{"rule":"base.general.1","reason":"r"}],`)
			}
			for _, args := range [][]string{{"check"}, {"validate"}, {"release", "--releases", testenv.TempDir(t), "--apply"}} {
				code, said := r.run(args...)
				if code == 0 || !strings.Contains(said, other) || !strings.Contains(said, "relates") || !strings.Contains(said, "base.general.2") {
					t.Errorf("gragas %v: exit %d, want the relation of base.general.2 to %s\n%s", args, code, other, said)
				}
			}
		})
	}
	t.Run("a release of the base that names a base and lists none", func(t *testing.T) {
		t.Parallel()
		// its own rule is related to the base's, so check reads the base
		r := newRelatedOver(t, "", "relates", "base.general.1", "error", related{tamper: func(folder string) {
			edit(t, folder, "rulebook.json", "{", `{"base":{"name":"group","version":"0.1.0","source":"https://example.com/group","fingerprint":"t2:`+strings.Repeat("0", 64)+`"},`)
			edit(t, folder, "core/base/rules/general.jsonl", `"statement":`, `"relations":{"relates":["base.general.9"]},"statement":`)
		}})
		for _, args := range [][]string{{"check"}, {"release", "--releases", testenv.TempDir(t), "--apply"}} {
			if code, said := r.run(args...); code == 0 || !strings.Contains(said, "base.general.9") {
				t.Errorf("gragas %v: exit %d, want base.general.9 refused\n%s", args, code, said)
			}
		}
	})
	t.Run("a rulebook on no base", func(t *testing.T) {
		t.Parallel()
		_, dir, run, _ := tablesProject(t)
		writeIn(t, dir, "rule_relations.jsonl", `{"rule_id":"base.general.1","relation":"relates","related_rule_id":"base.general.9"}`+"\n")
		for _, args := range [][]string{{"check"}, {"validate"}} {
			if code, said := run(args...); code == 0 || !strings.Contains(said, "base.general.9") {
				t.Errorf("gragas %v: exit %d, want base.general.9 refused\n%s", args, code, said)
			}
		}
	})
}

// TestAProjectsExplainSaysNothingAgainstALockedStatementItsReleaseHolds: the
// release over a base keeps the locked statement of an entry an own rule apart
// from it states otherwise, and explain in a project of that release does not
// say the statement is left out.
//
// Risk: explain judges the preset again without the lock, and tells a project
// the locked entry it is held to is not there.
func TestAProjectsExplainSaysNothingAgainstALockedStatementItsReleaseHolds(t *testing.T) {
	t.Parallel()
	r := newRelatedOver(t, `"lock":["base.general.1"],`, "", "", "warning", related{apart: true})
	releases := testenv.TempDir(t)
	code, said := r.run("release", "--releases", releases, "--apply")
	if code != 0 || !strings.Contains(said, "base.general.1") || !strings.Contains(said, "which the rulebook company locks") {
		t.Fatalf("the release: exit %d, want the note of the locked statement\n%s", code, said)
	}
	made, err := os.ReadDir(releases)
	if err != nil || len(made) != 1 {
		t.Fatalf("the releases: %v (%v)", made, err)
	}
	_, follow := projectOfMyRules(t, releases, made[0].Name())
	for _, args := range [][]string{{"explain", "base.general.1"}, {"explain", "vet", "wrapcheck"}} {
		code, said := follow(args...)
		if code != 0 || !strings.Contains(said, args[1]) || against(said) {
			t.Errorf("gragas %v: exit %d, want the locked entry and nothing against it\n%s", args, code, said)
		}
	}
	// a tool written by hand places no file, so preset has none to say a thing of
	if code, said := follow("preset"); code != 4 || !strings.Contains(said, "places no file") || against(said) {
		t.Errorf("gragas preset: exit %d, want no file to place and nothing against the locked entry\n%s", code, said)
	}
}

// against is whether said has a statement left out of the release.
func against(said string) bool {
	return strings.Contains(said, "not shipped") || strings.Contains(said, "not in the") || strings.Contains(said, "left out") || strings.Contains(said, "leaves out")
}

// projectOfMyRules is a new project pinned to the release version of my-rules
// in releases: its folder, and how a command runs in it.
func projectOfMyRules(t *testing.T, releases, version string) (string, func(...string) (int, string)) {
	t.Helper()
	cfg := lockConfig(t)
	if err := os.Chmod(filepath.Dir(cfg.StateDir), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg.Settings.Programs.Git = configtest.Git(t)
	project := testenv.TempDir(t)
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.email", "a@example.com"}, {"config", "user.name", "a"}} {
		configtest.MustGit(t, project, nil, args...)
	}
	follow := func(args ...string) (int, string) {
		t.Helper()
		_, code, said := loadsOf(t, cfg, project, args...)
		return code, said
	}
	start := func(hash string) (int, string) {
		t.Helper()
		return follow("init", "--kind", "project", "--rulebook", "my-rules", "--from", filepath.ToSlash(releases), "--version", version,
			"--content-hash", hash, "--tags", "part:base", "--apply")
	}
	wrong, printed := "t2:"+strings.Repeat("0", 64), ""
	_, said := start(wrong)
	for _, h := range regexp.MustCompile(`t2:[0-9a-f]{64}`).FindAllString(said, -1) {
		if h != wrong {
			printed = h
		}
	}
	if code, said := start(printed); code != 0 {
		t.Fatalf("gragas init of the project: exit %d\n%s", code, said)
	}
	return project, follow
}

// TestAProjectsOwnFolderMayNotRelateToARuleItDoesNotHold: the folder of a
// project's own rules names a base and a relation to a rule it does not hold,
// and is refused, as a release is.
//
// Risk: the load of a rulebook's own files is taken for any folder with a base.
func TestAProjectsOwnFolderMayNotRelateToARuleItDoesNotHold(t *testing.T) {
	t.Parallel()
	r := newRelatedOver(t, "", "relates", "base.general.1", "error")
	releases := testenv.TempDir(t)
	if code, said := r.run("release", "--releases", releases, "--apply"); code != 0 {
		t.Fatalf("the release: exit %d\n%s", code, said)
	}
	made, err := os.ReadDir(releases)
	if err != nil || len(made) != 1 {
		t.Fatalf("the releases: %v (%v)", made, err)
	}
	project, follow := projectOfMyRules(t, releases, made[0].Name())
	own := filepath.Join(project, "own")
	if err := os.MkdirAll(own, 0o700); err != nil {
		t.Fatal(err)
	}
	// rules first: a row of another table names one
	for _, name := range []string{"rulebook.json", "rules.jsonl", "tags.jsonl", "dimensions.jsonl", "tools.jsonl"} {
		writeIn(t, own, name, strings.ReplaceAll(readIn(t, r.dir, name), "base.general.2", "acme.general.1"))
	}
	writeIn(t, own, "rule_relations.jsonl", `{"rule_id":"acme.general.1","relation":"relates","related_rule_id":"base.general.9"}`+"\n")
	writeIn(t, project, ".gragas/pin.json", strings.Replace(readIn(t, project, ".gragas/pin.json"), "{", `{"name":"acme","own":"own",`, 1))
	code, said := follow("check")
	if code == 0 || !strings.Contains(said, "base.general.9") {
		t.Errorf("gragas check: exit %d, want base.general.9 refused\n%s", code, said)
	}
}
