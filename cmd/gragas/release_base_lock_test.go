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

// TestWhatABaseLocksHoldsTheRulebooksOverItAndTheirProjects: a rulebook on a
// base that goes round a locked rule fails check and release; the locks, allows
// and require of the base are handed on through two more layers, to a project
// that reads the top release alone.
//
// Risk: a lock ends at the next layer, so whoever wants out of it writes a
// rulebook on the one that locks.
func TestWhatABaseLocksHoldsTheRulebooksOverItAndTheirProjects(t *testing.T) {
	t.Parallel()
	_, baseDir, baseRun, _ := tablesProject(t)
	edit(t, baseDir, "rulebook.json", `"my-rules"`, `"company"`)
	edit(t, baseDir, "rules.jsonl", `"proposed"`, `"active"`)
	writeIn(t, baseDir, "rules.jsonl", readIn(t, baseDir, "rules.jsonl")+
		strings.NewReplacer("base.general.1", "base.general.3", "Say why.", "Say when.").Replace(readIn(t, baseDir, "rules.jsonl")))
	edit(t, baseDir, "rulebook.json", "{", `{"lock":["base.general.1"],"require":["owner"],`+
		`"allow":[{"rule":"base.general.1","project":"letoff","reason":"a move","until":"9999-12-31","owner":"o"},`+
		`{"rule":"base.general.1","project":"ended","reason":"a move","until":"2000-01-01","owner":"o"},`+
		// a row for the name of the rulebook over it opens nothing for that one
		`{"rule":"base.general.1","project":"my-rules","reason":"r","until":"9999-12-31","owner":"o"}],`)
	versions := testenv.TempDir(t)
	if code, said := baseRun("release", "--releases", versions, "--apply"); code != 0 {
		t.Fatalf("the base's release: exit %d\n%s", code, said)
	}

	// over builds the rulebook name, with one own rule, on the release in from
	over := func(name, on, from, own, lines string) (func(string), func(...string) (int, string), func(string), string) {
		t.Helper()
		folders, err := os.ReadDir(from)
		if err != nil || len(folders) != 1 {
			t.Fatalf("the releases of %s: %v (%v)", on, folders, err)
		}
		_, dir, run, commit := tablesProject(t)
		if name != "my-rules" {
			edit(t, dir, "rulebook.json", `"my-rules"`, `"`+name+`"`)
		}
		edit(t, dir, "rules.jsonl", "base.general.1", own)
		was := regexp.MustCompile(`\n\s*"base": \{[^}]*\},`).ReplaceAllString(readIn(t, dir, "rulebook.json"), "")
		var print string
		write := func(lines string) {
			t.Helper()
			base := `"base": {"name": "` + on + `", "version": "` + folders[0].Name() + `", "source": "` + filepath.ToSlash(from) + `", "fingerprint": "` + print + `"},` + lines
			writeIn(t, dir, "rulebook.json", strings.Replace(was, "{", "{\n  "+base, 1))
			if print != "" {
				commit()
			}
		}
		write(lines)
		_, said := run("release", "--releases", testenv.TempDir(t), "--apply")
		print = regexp.MustCompile(`t2:[0-9a-f]+`).FindString(said)
		write(lines)
		release := func(out string) {
			t.Helper()
			if code, said := run("release", "--releases", out, "--apply"); code != 0 {
				t.Fatalf("the release of %s: exit %d\n%s", name, code, said)
			}
		}
		return write, run, release, dir
	}

	write, run, release, ruleDir := over("my-rules", "company", versions, "base.general.2", "")
	goesRound(t, write, run, ruleDir)
	// the upper rulebook locks the same rule and opens it for two projects
	write(`"lock":["base.general.1"],"allow":[{"rule":"base.general.1","project":"upperonly","reason":"r","until":"9999-12-31"},` +
		`{"rule":"base.general.1","project":"both","reason":"r","until":"9999-12-31"}],`)
	second := testenv.TempDir(t)
	release(second)
	_, _, releaseThird, _ := over("team", "my-rules", second, "base.general.4", "")
	third := testenv.TempDir(t)
	releaseThird(third)
	for _, gone := range []string{versions, second} {
		if err := os.RemoveAll(gone); err != nil {
			t.Fatal(err)
		}
	}

	made, err := os.ReadDir(third)
	if err != nil || len(made) != 1 {
		t.Fatalf("the releases of team: %v (%v)", made, err)
	}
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
		return follow("init", "--kind", "project", "--rulebook", "team", "--from", filepath.ToSlash(third), "--version", made[0].Name(),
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
		t.Fatalf("gragas init of a project of team: exit %d\n%s", code, said)
	}
	pin := readIn(t, project, ".gragas/pin.json")
	if err := os.MkdirAll(filepath.Join(project, "own"), 0o700); err != nil {
		t.Fatal(err)
	}
	const (
		byBase  = "base.general.1 is locked by the rulebook company, and "
		byUpper = "base.general.1 is locked by the rulebook my-rules, and "
		opened  = "base.general.1 is locked by the rulebook company and opened for this project until 9999-12-31"
	)
	for name, c := range map[string]struct{ want, not []string }{
		"billing":   {want: []string{byBase, byUpper, "holds no owner, which the rulebook company asks for"}},
		"letoff":    {want: []string{opened, byUpper}, not: []string{byBase}},
		"upperonly": {want: []string{byBase}, not: []string{byUpper}},
		"both":      {want: []string{byBase}, not: []string{byUpper}},
		"ended":     {want: []string{byBase, byUpper}},
	} {
		writeIn(t, project, ".gragas/pin.json", strings.Replace(pin, "{", `{"name":"`+name+`","own":"own","skip":[{"rule":"base.general.1","reason":"r"}],`, 1))
		code, said := follow("check")
		for _, want := range c.want {
			if !strings.Contains(said, want) {
				t.Errorf("check of %s: exit %d, no %q\n%s", name, code, want, said)
			}
		}
		for _, not := range c.not {
			if strings.Contains(said, not) {
				t.Errorf("check of %s: %q\n%s", name, not, said)
			}
		}
	}
	packagePinsHeld(t, project, pin, byBase, follow)
}

// goesRound: each line of the rulebook in dir that goes round a locked rule of
// its base fails check and release, and write sets those lines.
func goesRound(t *testing.T, write func(string), run func(...string) (int, string), dir string) {
	t.Helper()
	for lines, want := range map[string]string{
		`"skip": [{"rule": "base.general.1", "reason": "ours differs", "owner": "o"}],`: "base.general.1 is locked by the rulebook company",
		`"skip": [{"rule": "base.general.3", "reason": "ours differs"}],`:               "holds no owner, which the rulebook company asks for",
		// a line that states no reason is read by nothing, so it is not passed
		`"skip": [{"rule": "base.general.1"}],`: "reason",
	} {
		write(lines)
		// check has judged a line that goes round: a finding, and the rest of
		// what it says stands beside it
		code, said := run("check")
		if judged := want != "reason"; judged && (code != 1 || !strings.Contains(said, "findings")) || code == 0 || !strings.Contains(said, want) {
			t.Errorf("gragas check with %s: exit %d, want %q\n%s", lines, code, want, said)
		}
		if code, said := run("release", "--releases", testenv.TempDir(t), "--apply"); code == 0 || !strings.Contains(said, want) {
			t.Errorf("gragas release with %s: exit %d, want %q\n%s", lines, code, want, said)
		}
	}
	// a lock or an allow of no rule of its own is judged over the base, with no
	// other line on it
	for lines, want := range map[string]string{
		`"lock":["base.general.9"],`: "base.general.9",
		`"allow":[{"rule":"base.general.9","project":"p","reason":"r","until":"9999-12-31"}],`: "base.general.9",
	} {
		write(lines)
		if code, said := run("check"); code != 1 || !strings.Contains(said, want) {
			t.Errorf("gragas check with %s: exit %d, want 1 and %q\n%s", lines, code, want, said)
		}
	}
	// a base that is not fetched leaves nothing judged
	write(`"lock":["base.general.1"],`)
	writeIn(t, dir, "rulebook.json", regexp.MustCompile(`("base": \{"name": "company", "version": )"[^"]*"`).
		ReplaceAllString(readIn(t, dir, "rulebook.json"), `${1}"999.0.0"`))
	if code, said := run("check"); code != 4 || !strings.Contains(said, "is fetched by a command") {
		t.Errorf("gragas check with the base not fetched: exit %d, want 4 and how it is fetched\n%s", code, said)
	}
}

// packagePinsHeld: a package's pin in project is under the base's lock, and
// byBase is how a finding of that lock begins.
func packagePinsHeld(t *testing.T, project, pin, byBase string, follow func(...string) (int, string)) {
	t.Helper()
	// a package's pin is under the lock as the project's is: its skip is a
	// finding at its own file, and its lift neither ends the finding of the
	// project's skip nor is one itself
	if err := os.MkdirAll(filepath.Join(project, "web", ".gragas"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeIn(t, project, "web/a.go", "package a\n")
	const (
		skips   = `"skip":[{"rule":"base.general.1","reason":"r"}]`
		lifts   = `"skip":[{"rule":"base.general.1","lift":true,"reason":"r"}]`
		atRoot  = "the line of skip for base.general.1 leaves it out"
		inWeb   = "the line of skip for base.general.1 leaves it out in web"
		ofWeb   = "take that line of skip out of web/.gragas/pin.json"
		ofFirst = "take that line of skip out of .gragas/pin.json"
	)
	for name, c := range map[string]struct {
		root, web string
		want, not []string
	}{
		"the project skips":                     {root: skips, want: []string{byBase, atRoot, ofFirst}, not: []string{inWeb, ofWeb}},
		"the project skips and a package lifts": {root: skips, web: lifts, want: []string{byBase, atRoot, ofFirst}, not: []string{inWeb, ofWeb}},
		"a package skips":                       {web: skips, want: []string{byBase, inWeb, ofWeb}, not: []string{ofFirst}},
		"a package lifts nothing":               {web: lifts, not: []string{byBase, atRoot}},
	} {
		root := `{"name":"billing","own":"own",`
		if c.root != "" {
			root += c.root + ","
		}
		web := `{"format":1}`
		if c.web != "" {
			web = `{"format":1,` + c.web + `}`
		}
		writeIn(t, project, ".gragas/pin.json", strings.Replace(pin, "{", root, 1))
		writeIn(t, project, "web/.gragas/pin.json", web+"\n")
		configtest.MustGit(t, project, nil, "add", "web")
		code, said := follow("check")
		// the report wraps its lines
		flat := strings.Join(strings.Fields(said), " ")
		for _, want := range c.want {
			if !strings.Contains(flat, want) {
				t.Errorf("check where %s: exit %d, no %q\n%s", name, code, want, said)
			}
		}
		for _, not := range c.not {
			if strings.Contains(flat, not) {
				t.Errorf("check where %s: %q\n%s", name, not, said)
			}
		}
	}
}
