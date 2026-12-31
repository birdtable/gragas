package journeys

import (
	"github.com/birdtable/gragas/internal/repo/repotest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// twelveOwnRules is a project's folder of twelve own rules, and their ids:
// three drafts, eight with a setting of the stand-in, one of them the
// rulebook's own, and one that replaces base.errors.2.
func twelveOwnRules() (files map[string]string, ids []string) {
	var rules strings.Builder
	files = map[string]string{}
	for n := 1; n <= 12; n++ {
		id := "acme.errors." + strconv.Itoa(n)
		ids = append(ids, id)
		rule := `{"id":"` + id + `","statement":"Name the caller ` + strconv.Itoa(n) + `."`
		switch {
		case n == 12:
			rule += `,"replaces":{"rule":"base.errors.2","reason":"ours says more"},"strength":"may","status":"active","origin":"authored","tags":["acme","acme.errors"]`
		case n > 3:
			entry := "own" + strconv.Itoa(n)
			if n == 4 {
				entry = "errcheck"
			}
			rule += `,"strength":"must","status":"active","origin":"authored","tags":["acme","acme.errors"],"pairs":[{"number":1,"target":"source"}],` +
				`"sources":[{"ref":"effective-go","backs":"statement"}],"bindings":[{"tool":"standin","target":"source","entry":"` + entry + `","severity":"error","rung":2,"run_point":"push","pair":1}]`
			files["own/pairs/"+id+"/1/good.txt"] = "good\n"
			files["own/pairs/"+id+"/1/bad.txt"] = "bad\n"
		}
		rules.WriteString(rule + "}\n")
	}
	return plus(plus(ownTables(rules.String()), files), map[string]string{
		"own/sources.jsonl": goSource, "own/tools.jsonl": toolRows("standin"),
	}), ids
}

// ownSaidIn is the text of every file below dir, outside the own folder and
// git's, that names an own rule.
func ownSaidIn(t *testing.T, dir string) string {
	t.Helper()
	var out strings.Builder
	for _, e := range repotest.ListOrNone(t, dir, "") {
		parts := strings.Split(e.Path, "/")
		if e.Dir || parts[0] == "own" || slices.Contains(parts, ".git") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(e.Path)))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "acme.") {
			out.Write(b)
		}
	}
	return out.String()
}

// TestAProjectWithTwelveOwnRules: all twelve are in check --list and in the
// text for agents, the built config holds the own settings beside the
// rulebook's, and a new version touches none of the own files.
//
// Risk: an upgrade writes the built files without the project's own rules.
func TestAProjectWithTwelveOwnRules(t *testing.T) {
	t.Parallel()
	// standinBound commits the source itself, so the harness goes after it: its
	// files are what the setup commits
	env, source, first, dir := initOnBuiltRelease(t, takesFromNone, standinBound, harnessAdded)
	env["COLUMNS"] = "200"
	pin := filepath.Join(".gragas", "pin.json")
	write(t, dir, pin, strings.Replace(read(t, dir, pin), "{", `{"own":"own","name":"acme",`, 1))
	files, ids := twelveOwnRules()
	put(t, dir, files)
	commitAll(t, dir, env)

	listed := func(when, base string) {
		t.Helper()
		r := run(t, dir, env, "check", "--list")
		for _, id := range append([]string{base}, ids...) {
			if !strings.Contains(r.stdout, id+" (") {
				t.Errorf("%s: exit %d, check --list lacks %s\n%s%s", when, r.code, id, r.stdout, r.stderr)
			}
		}
	}
	listed("on the first release", "base.errors.1")

	asPlanned(t, dir, env, "init --agents", "init", "--agents", moveHarness)
	said := ownSaidIn(t, dir)
	for _, id := range ids {
		if !strings.Contains(said, id) {
			t.Errorf("the text for agents lacks %s\n%s", id, said)
		}
	}

	built := filepath.Join(".gragas", "presets", "standin", "standin.conf")
	held := func(when string) {
		t.Helper()
		text := "\n" + read(t, dir, built)
		for _, line := range []string{"errcheck error", "own5 error", "own11 error"} {
			if !strings.Contains(text, "\n"+line+"\n") {
				t.Errorf("%s: the built config lacks %q\n%s", when, line, text)
			}
		}
	}
	ends(t, "preset --apply", run(t, dir, env, "preset", "--apply"), 0, "done")
	held("on the first release")
	commitAll(t, dir, env)

	movedRelease(t, source, first)
	ends(t, "upgrade --apply", run(t, dir, env, "upgrade", "--apply"), 0, "done")
	// the next release retires base.errors.1 for base.errors.3
	listed("after the upgrade", "base.errors.3")
	if r := run(t, dir, env, "check", "--list"); strings.Contains(r.stdout, "base.errors.1 (") {
		t.Errorf("after the upgrade: check --list still holds base.errors.1\n%s", r.stdout)
	}
	held("after the upgrade")
	for p, want := range files {
		if got := read(t, dir, filepath.FromSlash(p)); got != want {
			t.Errorf("the upgrade changed %s:\n%s", p, got)
		}
	}
}
