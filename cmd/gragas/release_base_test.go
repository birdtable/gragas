package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/host/jsonschema"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/model"
)

// TestAReleaseOverABaseHoldsTheBasesRulesAndItsOwn: the release of a rulebook
// on a base is read with no access to the base: it holds the base's rule, the
// line that says where it was written, and the rulebook's own.
// Risk: a project that follows it gets the rulebook's own rules alone.
func TestAReleaseOverABaseHoldsTheBasesRulesAndItsOwn(t *testing.T) {
	t.Parallel()
	_, baseDir, baseRun, _ := tablesProject(t)
	edit(t, baseDir, "rulebook.json", `"my-rules"`, `"company"`)
	// an example of the base's rule, which the release over it is proven with
	writeIn(t, baseDir, "example_pairs.jsonl", `{"rule_id":"base.general.1","number":1,"target":"source"}`+"\n")
	if err := os.MkdirAll(filepath.Join(baseDir, "pairs", "base.general.1", "1"), 0o750); err != nil {
		t.Fatal(err)
	}
	writeIn(t, baseDir, "pairs/base.general.1/1/good.txt", "why\n")
	writeIn(t, baseDir, "pairs/base.general.1/1/bad.txt", "no\n")
	released := func(run func(...string) (int, string)) string {
		t.Helper()
		out := testenv.TempDir(t)
		if code, said := run("release", "--releases", out, "--apply"); code != 0 {
			t.Fatalf("gragas release --apply: exit %d\n%s", code, said)
		}
		return out
	}
	// a rule the rulebook on it changes, and one it skips
	writeIn(t, baseDir, "rules.jsonl", readIn(t, baseDir, "rules.jsonl")+
		strings.NewReplacer("base.general.1", "base.general.3", "Say why.", "Say when.").Replace(readIn(t, baseDir, "rules.jsonl")))
	writeIn(t, baseDir, "bindings.jsonl", `{"rule_id":"base.general.1","n":1,"tool_id":"lint","target":"source","entry":"max-len","entry_value":80,"severity":"error","rung":1,"run_point":"commit"}`+"\n")
	writeIn(t, baseDir, "tools.jsonl", `{"tool_id":"lint","description":"A linter.","hand_written_presets":false}`+"\n")
	versions := released(baseRun)
	folders, err := os.ReadDir(versions)
	if err != nil || len(folders) != 1 {
		t.Fatalf("the base's releases: %v (%v)", folders, err)
	}
	version := folders[0].Name()

	_, dir, run, _ := tablesProject(t)
	rules := readIn(t, dir, "rules.jsonl")
	writeIn(t, dir, "rules.jsonl", strings.NewReplacer("base.general.1", "base.general.2", "Say why.", "Say who.").Replace(rules))
	onBase := func(fingerprint string) {
		t.Helper()
		was := readIn(t, dir, "rulebook.json")
		was = regexp.MustCompile(`\n\s*"base": \{[^}]*\},[^\n]*`).ReplaceAllString(was, "")
		base := `"base": {"name": "company", "version": "` + version + `", "source": "` + filepath.ToSlash(versions) + `", "fingerprint": "` + fingerprint + `"},` +
			`"change": [{"rule": "base.general.1", "value": 120, "reason": "long lines"}],` +
			`"skip": [{"rule": "base.general.3", "reason": "ours differs"}],`
		writeIn(t, dir, "rulebook.json", strings.Replace(was, "{", "{\n  "+base, 1))
	}
	onBase("")
	code, said := run("release", "--releases", testenv.TempDir(t), "--apply")
	printed := regexp.MustCompile(`t2:[0-9a-f]+`).FindString(said)
	if code == 0 || printed == "" {
		t.Fatalf("a base with no fingerprint: exit %d\n%s", code, said)
	}
	onBase(printed)
	// an own rule under an id the base has is refused
	own := readIn(t, dir, "rules.jsonl")
	writeIn(t, dir, "rules.jsonl", rules)
	if code, said := run("release", "--releases", testenv.TempDir(t), "--apply"); code == 0 || !strings.Contains(said, "its base has a rule under that id") {
		t.Errorf("an own rule under the base's id: exit %d\n%s", code, said)
	}
	writeIn(t, dir, "rules.jsonl", own)
	out := released(run)
	over, err := os.ReadDir(out)
	if err != nil || len(over) != 1 {
		t.Fatalf("the releases over the base: %v (%v)", over, err)
	}
	folder := filepath.Join(out, over[0].Name())
	if got := readIn(t, folder, "pairs/base.general.1/1/bad.txt"); got != "no\n" {
		t.Errorf("the base's example: %q", got)
	}
	got := readIn(t, folder, "rules.jsonl")
	for _, want := range []string{`"Say why."`, `"from":"company"`, `"Say who."`} {
		if !strings.Contains(got, want) {
			t.Errorf("the released rules.jsonl holds no %s:\n%s", want, got)
		}
	}
	if identity := readIn(t, folder, "rulebook.json"); !strings.Contains(identity, `"bases"`) || strings.Contains(identity, filepath.ToSlash(versions)) {
		t.Errorf("the released rulebook.json:\n%s", identity)
	}

	// a third rulebook on that release
	_, third, thirdRun, _ := tablesProject(t)
	edit(t, third, "rulebook.json", `"my-rules"`, `"team"`)
	edit(t, third, "rules.jsonl", "base.general.1", "base.general.4")
	edit(t, third, "rules.jsonl", "Say why.", "Say where.")
	top := releasedOn(t, thirdRun, func(fingerprint string) {
		t.Helper()
		was := regexp.MustCompile(`\n\s*"base": \{[^}]*\},`).ReplaceAllString(readIn(t, third, "rulebook.json"), "")
		base := `"base": {"name": "my-rules", "version": "` + filepath.Base(folder) + `", "source": "` + filepath.ToSlash(out) + `", "fingerprint": "` + fingerprint + `"},`
		writeIn(t, third, "rulebook.json", strings.Replace(was, "{", "{\n  "+base, 1))
	})

	// a project follows the second layer with the base gone, and one the third
	// with both layers below it gone
	if err := os.RemoveAll(versions); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"base.general.1": "Say why.", "base.general.2": "Say who."}
	followsAlone(t, folder, "my-rules", want, "base.general.1")
	if err := os.RemoveAll(out); err != nil {
		t.Fatal(err)
	}
	want["base.general.4"] = "Say where."
	followsAlone(t, top, "team", want, "base.general.1", "base.general.2")
}

// followsAlone makes a new project follow the release in folder of rulebook,
// and holds it to want, a statement by rule id, to the value of base.general.1
// as the second layer changed it, to no rule that layer skipped, and to a page
// that shows below, the rules of the layers under rulebook.
func followsAlone(t *testing.T, folder, rulebook string, want map[string]string, below ...string) {
	t.Helper()
	cfg := lockConfig(t)
	// The state folder is trusted only where no other account may write.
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
		return follow("init", "--kind", "project", "--rulebook", rulebook, "--from", filepath.ToSlash(filepath.Dir(folder)), "--version", filepath.Base(folder),
			"--content-hash", hash, "--tags", "part:base", "--apply")
	}
	// a folder states no fingerprint: the refusal of a wrong one names the folder's
	wrong, printed := "t2:"+strings.Repeat("0", 64), ""
	_, said := start(wrong)
	for _, h := range regexp.MustCompile(`t2:[0-9a-f]{64}`).FindAllString(said, -1) {
		if h != wrong {
			printed = h
		}
	}
	if code, said := start(printed); code != 0 {
		t.Fatalf("gragas init of a project of %s: exit %d\n%s", rulebook, code, said)
	}
	for id, statement := range want {
		if code, said := follow("explain", id); code != 0 || !strings.Contains(said, statement) {
			t.Errorf("gragas explain %s in the project of %s: exit %d\n%s", id, rulebook, code, said)
		}
	}
	// the page shows the rules of the layers below as such, beside the base
	w := testWorld(t, nil, cfg)
	tree := w.Tree.(*hostfs.Tree)
	root, err := tree.Open(folder)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := coreapi.ReleasePageRows(t.Context(), w, root, digestsOf(t, folder), model.Book{}, coreapi.ProjectAsk{Engine: "v0.0.0-dev",
		Releases: coreapi.Releases{Contracts: jsonschema.Embedded(w.Assets, contractSchemas)}})
	if err != nil {
		t.Fatalf("the rows of the release of %s: %v", rulebook, err)
	}
	// the caller removes the release next, and Windows refuses to remove a
	// folder that is held open
	if err := tree.LetGo(folder); err != nil {
		t.Fatal(err)
	}
	var page struct {
		Rows struct {
			Base     []struct{ Rulebook string } `json:"base"`
			Imported []struct{ ID string }       `json:"rules-imported"`
		} `json:"rows"`
	}
	if err := json.Unmarshal(rows, &page); err != nil {
		t.Fatal(err)
	}
	var shown []string
	for _, r := range page.Rows.Imported {
		shown = append(shown, r.ID)
	}
	if len(page.Rows.Base) != 1 || !slices.Equal(shown, below) {
		t.Errorf("the page of %s has the base %v and the rules from below %v, want one base and %v", rulebook, page.Rows.Base, shown, below)
	}
	// no plugin serves lint here, so no config is built: the value is read from
	// the release the project holds
	// loadsOf's store has no project tables, and query in a project reads them
	code, said := ranOver(t.Context(), t, cfg, project, hoststore.New(storeFiles(), nil, coreapi.StoreFill()...),
		"query", "SELECT rule_id, entry, entry_value FROM bindings ORDER BY rule_id", "--json")
	var doc struct{ Rows [][]any }
	if err := json.Unmarshal([]byte(said[strings.Index(said, "{"):]), &doc); code != 0 || err != nil || fmt.Sprint(doc.Rows) != "[[base.general.1 max-len 120]]" {
		t.Errorf("the bindings in the project of %s: exit %d: %v\n%s", rulebook, code, err, said)
	}
	if _, said := follow("explain", "base.general.3"); strings.Contains(said, "Say when.") {
		t.Errorf("a skipped rule in the project of %s:\n%s", rulebook, said)
	}
}

// TestAReleaseOverABaseTakesTheCheckARuleStillBinds: the release of a rulebook
// on a base holds the files and the row of a check of the base, saying from
// whom, only where a rule it keeps binds it, and the rulebook's own row or
// folder of that check is refused.
// Risk: code goes out under a rulebook that nobody held to the base's release,
// or a project is asked about a publisher whose code nothing uses.
func TestAReleaseOverABaseTakesTheCheckARuleStillBinds(t *testing.T) {
	t.Parallel()
	baseDir, baseRun := lineBook(t)
	edit(t, baseDir, "rulebook.json", `"my-rules"`, `"company"`)
	writeIn(t, baseDir, "checkers.jsonl", `{"name":"no-loops","tool":"lint","publisher":"me","licence":"MIT","tests":"testdata"}`+"\n")
	checkedBy(t, baseDir, "no-loops")
	writeIn(t, baseDir, "bindings.jsonl", `{"rule_id":"base.general.1","n":1,"tool_id":"lint","target":"source","entry":"no-loops","entry_value":"strict","severity":"off","reason":"not yet on","rung":1,"run_point":"commit","checker":"no-loops"}`+"\n")
	proveNoLoops(t, baseDir)
	writeIn(t, baseDir, "tools.jsonl", `{"tool_id":"lint","description":"A linter.","hand_written_presets":false}`+"\n")
	built, versions := testenv.TempDir(t), testenv.TempDir(t)
	if err := os.Mkdir(filepath.Join(built, "no-loops"), 0o750); err != nil {
		t.Fatal(err)
	}
	writeIn(t, built, "no-loops/index.js", noLoopsCode)
	if code, said := baseRun("release", "--releases", versions, "--checkers", built, "--apply"); code != 0 {
		t.Fatalf("the base's release: exit %d\n%s", code, said)
	}
	folders, err := os.ReadDir(versions)
	if err != nil || len(folders) != 1 {
		t.Fatalf("the base's releases: %v (%v)", folders, err)
	}

	_, dir, run, _ := tablesProject(t)
	rules := readIn(t, dir, "rules.jsonl")
	writeIn(t, dir, "rules.jsonl", strings.NewReplacer("base.general.1", "base.general.2", "Say why.", "Say who.").Replace(rules))
	was := readIn(t, dir, "rulebook.json")
	was = regexp.MustCompile(`\n\s*"base": \{[^}]*\},`).ReplaceAllString(was, "")
	named := `["me"]`
	onBase := func(fingerprint, lines string) {
		t.Helper()
		base := `"base": {"name": "company", "version": "` + folders[0].Name() + `", "source": "` + filepath.ToSlash(versions) + `", "fingerprint": "` + fingerprint + `", "publishers": ` + named + `},` + lines
		writeIn(t, dir, "rulebook.json", strings.Replace(was, "{", "{\n  "+base, 1))
	}
	onBase("", "")
	_, said := run("release", "--releases", testenv.TempDir(t), "--apply")
	printed := regexp.MustCompile(`t2:[0-9a-f]+`).FindString(said)
	released := func() string {
		t.Helper()
		out := testenv.TempDir(t)
		if code, said := run("release", "--releases", out, "--apply"); code != 0 {
			t.Fatalf("the release over the base: exit %d\n%s", code, said)
		}
		over, err := os.ReadDir(out)
		if err != nil || len(over) != 1 {
			t.Fatalf("the releases over the base: %v (%v)", over, err)
		}
		return filepath.Join(out, over[0].Name())
	}

	named = `["someone-else"]`
	onBase(printed, "")
	refusesAnUnnamedPublisher(t, run)
	named = `["me"]`
	onBase(printed, "")
	folder := released()
	// the base's check isn't run here, so a dry run has nothing to prove
	readsOverTheBase(t, run, 6, "its check is a base's, so its proof is the base's")
	if got := readIn(t, folder, "checkers/no-loops/index.js"); got != noLoopsCode {
		t.Errorf("the taken check's file: %q", got)
	}
	if rows := readIn(t, folder, "checkers.jsonl"); !strings.Contains(rows, `"from":"company"`) || !strings.Contains(rows, noLoopsDigest) {
		t.Errorf("the taken check's row:\n%s", rows)
	}
	// the base proved the binding, and no code of it runs here
	const proven = `"binding": "base.general.1#`
	holdsProof := func(at string, want bool) {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(at, "proof.json"))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if strings.Contains(string(data), proven) != want {
			t.Errorf("proof.json of %s holds the base's check: want %v\n%s", at, want, data)
		}
	}
	holdsProof(folder, true)
	_, said = run("release", "--releases", testenv.TempDir(t))
	if want := "their proof taken from release " + folders[0].Name() + " of company"; !strings.Contains(strings.Join(strings.Fields(said), " "), want) {
		t.Errorf("the plan does not say %q:\n%s", want, said)
	}

	// a third rulebook, on that release, carries the first one's check as the first's
	_, third, thirdRun, _ := tablesProject(t)
	edit(t, third, "rulebook.json", `"my-rules"`, `"team"`)
	edit(t, third, "rules.jsonl", "base.general.1", "base.general.3")
	thirdNamed := `[]`
	on := func(at string) func(string) {
		return func(fingerprint string) {
			t.Helper()
			own := regexp.MustCompile(`\n\s*"base": \{[^}]*\},`).ReplaceAllString(readIn(t, third, "rulebook.json"), "")
			base := `"base": {"name": "my-rules", "version": "` + filepath.Base(at) + `", "source": "` + filepath.ToSlash(filepath.Dir(at)) + `", "fingerprint": "` + fingerprint + `", "publishers": ` + thirdNamed + `},`
			writeIn(t, third, "rulebook.json", strings.Replace(own, "{", "{\n  "+base, 1))
		}
	}
	on(folder)(printedOf(t, thirdRun, on(folder)))
	refusesAnUnnamedPublisher(t, thirdRun)
	thirdNamed = `["me"]`
	top := releasedOn(t, thirdRun, on(folder))
	if rows := readIn(t, top, "differences.json"); !strings.Contains(rows, `"differences": []`) {
		t.Errorf("the differences of a rulebook that changes nothing:\n%s", rows)
	}
	if rows := readIn(t, top, "checkers.jsonl"); !strings.Contains(rows, `"from":"company"`) {
		t.Errorf("the check's row in the third rulebook:\n%s", rows)
	}
	holdsProof(top, true)

	refusesToTouchTheTakenCheck(t, dir, run)

	refusesAnOwnCheckAgainstTheTakenOne(t, dir, run)

	// the check only a skipped rule binds isn't taken, so it isn't asked for
	// a base that proved nothing leaves the binding unproven here
	versions1, folders1 := versions, folders
	versions = testenv.TempDir(t)
	if err := os.Remove(filepath.Join(baseDir, "proof", "grid.json")); err != nil {
		t.Fatal(err)
	}
	if code, said := baseRun("release", "--releases", versions, "--checkers", built, "--apply"); code != 0 {
		t.Fatalf("the base's release with no proof: exit %d\n%s", code, said)
	}
	if folders, err = os.ReadDir(versions); err != nil || len(folders) != 1 {
		t.Fatalf("the releases of the base with no proof: %v (%v)", folders, err)
	}
	onBase("", "")
	_, said = run("release", "--releases", testenv.TempDir(t), "--apply")
	onBase(regexp.MustCompile(`t2:[0-9a-f]+`).FindString(said), "")
	holdsProof(released(), false)
	versions, folders = versions1, folders1

	named = `[]`
	onBase(printed, `"skip": [{"rule": "base.general.1", "reason": "ours differs"}],`)
	folder = released()
	row := []string{`"rulebook": "my-rules"`, `"rule": "base.general.1"`, `"kind": "left_out"`, `"reason": "ours differs"`}
	differs := func(at string) {
		t.Helper()
		got := readIn(t, at, "differences.json")
		for _, want := range row {
			if !strings.Contains(got, want) {
				t.Errorf("differences.json of %s holds no %s:\n%s", at, want, got)
			}
		}
	}
	differs(folder)
	// the layer above keeps the row of the one that made it
	differs(releasedOn(t, thirdRun, on(folder)))
	for _, gone := range []string{"checkers/no-loops/index.js", "checkers.jsonl"} {
		if data, err := os.ReadFile(filepath.Join(folder, filepath.FromSlash(gone))); !os.IsNotExist(err) {
			t.Errorf("a check no rule binds: the release holds %s: %q (%v)", gone, data, err)
		}
	}
}

// noLoopsKey is the proof grid's key for the no-loops binding of
// base.general.1: the rule and the digest of the binding (core/proof's
// BindingText, which this package may not import).
const noLoopsKey = "base.general.1#c7e8e0726c1a407e2d338ec577d58138e0a31282137435c318778e9cf404c8ef"

// proveNoLoops writes the grid of dir: a pass of the binding of base.general.1
// on the check no-loops.
func proveNoLoops(t *testing.T, dir string) {
	t.Helper()
	grid, err := contract.EncodeGrid(model.ProofGrid{Cells: []model.Cell{{Binding: noLoopsKey, ToolVersion: "1.0.0", Result: "pass", Rung: 1, Level: model.RunPair}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "proof"), 0o750); err != nil {
		t.Fatal(err)
	}
	writeIn(t, dir, "proof/grid.json", string(grid))
}

// refusesToTouchTheTakenCheck releases the rulebook in dir with a rule of its
// own on the check it takes from its base, which is refused.
func refusesToTouchTheTakenCheck(t *testing.T, dir string, run func(...string) (int, string)) {
	t.Helper()
	refused := func(what string) {
		t.Helper()
		code, said := run("release", "--releases", testenv.TempDir(t), "--apply")
		flat := strings.Join(strings.Fields(said), " ")
		if code == 0 || !strings.Contains(flat, what) || !strings.Contains(flat, "bind an own check instead") {
			t.Errorf("want a refusal that says %q: exit %d\n%s", what, code, said)
		}
	}
	writeIn(t, dir, "bindings.jsonl", `{"rule_id":"base.general.2","n":1,"tool_id":"lint","target":"source","entry":"no-loops","severity":"error","rung":1,"run_point":"commit","checker":"no-loops"}`+"\n")
	refused("binds the check no-loops of its base")
	writeIn(t, dir, "bindings.jsonl", "")
}

// refusesAnOwnCheckAgainstTheTakenOne releases the rulebook in dir with own
// checks that would stand for, or beside, the one it takes from its base, each
// of them refused, and leaves dir as it was.
func refusesAnOwnCheckAgainstTheTakenOne(t *testing.T, dir string, run func(...string) (int, string)) {
	t.Helper()
	writeIn(t, dir, "checkers.jsonl", `{"name":"no-loops","tool":"lint","publisher":"me","licence":"MIT","from":"company"}`+"\n")
	if code, said := run("release", "--releases", testenv.TempDir(t), "--apply"); code == 0 || !strings.Contains(said, "which a release over a base writes") {
		t.Errorf("an own row that says from: exit %d\n%s", code, said)
	}
	writeIn(t, dir, "checkers.jsonl", `{"name":"no-loops","tool":"lint","publisher":"me","licence":"MIT"}`+"\n")
	if code, said := run("release", "--releases", testenv.TempDir(t), "--apply"); code == 0 || !strings.Contains(said, "also its base's") {
		t.Errorf("an own row under the taken check's name: exit %d\n%s", code, said)
	}
	if err := os.Remove(filepath.Join(dir, "checkers.jsonl")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "checkers", "no-loops"), 0o750); err != nil {
		t.Fatal(err)
	}
	writeIn(t, dir, "checkers/no-loops/index.js", "export default [1]\n")
	if code, said := run("release", "--releases", testenv.TempDir(t), "--apply"); code == 0 || !strings.Contains(said, "is its base's: rename yours") {
		t.Errorf("an own folder under the taken check's name: exit %d\n%s", code, said)
	}
	if err := os.Remove(filepath.Join(dir, "checkers", "no-loops", "index.js")); err != nil {
		t.Fatal(err)
	}
	for _, empty := range []string{filepath.Join(dir, "checkers", "no-loops"), filepath.Join(dir, "checkers")} {
		if err := os.Remove(empty); err != nil {
			t.Fatal(err)
		}
	}

	// an own check says no from, so the base's publisher buys it nothing: it is
	// held to this rulebook's governance like any
	writeIn(t, dir, "checkers.jsonl", `{"name":"ours","tool":"lint","publisher":"me","licence":"MIT","tests":"testdata"}`+"\n")
	checkedBy(t, dir, "ours")
	// the helper names the owner a publisher: here the governance names none
	edit(t, dir, "rulebook.json", `"checker_publishers": true`, `"checker_publishers": false`)
	writeIn(t, dir, "bindings.jsonl", `{"rule_id":"base.general.2","n":1,"tool_id":"lint","target":"source","entry":"ours","severity":"off","reason":"not yet on","rung":1,"run_point":"commit","checker":"ours"}`+"\n")
	writeIn(t, dir, "tools.jsonl", `{"tool_id":"lint","description":"A linter.","hand_written_presets":false}`+"\n")
	ours := testenv.TempDir(t)
	if err := os.Mkdir(filepath.Join(ours, "ours"), 0o750); err != nil {
		t.Fatal(err)
	}
	writeIn(t, ours, "ours/index.js", noLoopsCode)
	if code, said := run("release", "--releases", testenv.TempDir(t), "--checkers", ours, "--apply"); code == 0 || !strings.Contains(said, "its publisher me is not among the governance's checker publishers") {
		t.Errorf("an own check under the base's publisher: exit %d\n%s", code, said)
	}
	writeIn(t, dir, "bindings.jsonl", "")
	writeIn(t, dir, "tools.jsonl", "")
	for _, own := range []string{"checkers.jsonl", "checkers"} {
		if err := os.RemoveAll(filepath.Join(dir, own)); err != nil {
			t.Fatal(err)
		}
	}
}

// TestAReleaseOverABaseCountsItsLevelLines: a line of level added, made
// louder or taken out after a release is a release of its own, sized as a check
// that got looser or stricter, and nothing moved is no release.
// Risk: a rulebook quiets a rule and no release says so, or says it as a patch.
func TestAReleaseOverABaseCountsItsLevelLines(t *testing.T) {
	t.Parallel()
	_, baseDir, baseRun, _ := tablesProject(t)
	// a second rule, which the rulebook over it skips, so the base can move
	// without any rule of the release moving
	rule := readIn(t, baseDir, "rules.jsonl")
	writeIn(t, baseDir, "rules.jsonl", rule+strings.NewReplacer("base.general.1", "base.general.3", "Say why.", "Say where.").Replace(rule))
	versions := testenv.TempDir(t)
	if code, said := baseRun("release", "--releases", versions, "--apply"); code != 0 {
		t.Fatalf("the base's release: exit %d\n%s", code, said)
	}
	folders, err := os.ReadDir(versions)
	if err != nil || len(folders) != 1 {
		t.Fatalf("the base's releases: %v (%v)", folders, err)
	}
	version := folders[0].Name()
	_, dir, run, _ := tablesProject(t)
	edit(t, dir, "rulebook.json", `"my-rules"`, `"team"`)
	writeIn(t, dir, "rules.jsonl", strings.NewReplacer("base.general.1", "base.general.2", "Say why.", "Say who.").Replace(readIn(t, dir, "rules.jsonl")))
	fingerprint := ""
	onBase := func(lines string) {
		t.Helper()
		base := `"base": {"name": "my-rules", "version": "` + version + `", "source": "` + filepath.ToSlash(versions) + `", "fingerprint": "` + fingerprint + `"},` + "\n  " + `"skip": [{"rule": "base.general.3", "reason": "not ours"}],` + "\n  " + lines
		// read again each time: a release writes its version there
		now := regexp.MustCompile(`\n\s*"base": \{[^}]*\},|\n\s*"(level|skip)": \[[^\]]*\],`).ReplaceAllString(readIn(t, dir, "rulebook.json"), "")
		writeIn(t, dir, "rulebook.json", strings.Replace(now, "{", "{\n  "+base, 1))
	}
	fingerprint = printedOf(t, run, func(string) { onBase("") })
	out := testenv.TempDir(t)
	quiet := func(is string) string {
		return `"level": [{"for": "rule:base.general.1", "is": "` + is + `", "reason": "not yet"}],`
	}
	last := ""
	for _, row := range []struct{ name, lines, version string }{
		{"the first", "", "1.0.0"},
		{"nothing moved", "", "1.0.0"},
		{"a must quieted", quiet("report"), "2.0.0"},
		{"louder", quiet("warn"), "2.1.0"},
		{"taken out", "", "2.2.0"},
		{"quieted beside another change", quiet("warn"), "3.0.0"},
		{"the base moved alone", quiet("warn"), "3.0.1"},
	} {
		if row.name == "quieted beside another change" {
			edit(t, dir, "rules.jsonl", "Say who.", "Say when.")
		}
		if row.name == "the base moved alone" {
			edit(t, baseDir, "rules.jsonl", "Say where.", "Say how.")
			if code, said := baseRun("release", "--releases", versions, "--previous", filepath.Join(versions, version), "--apply"); code != 0 {
				t.Fatalf("the base's next release: exit %d\n%s", code, said)
			}
			next, err := os.ReadDir(versions)
			if err != nil || len(next) != 2 {
				t.Fatalf("the base's releases: %v (%v)", next, err)
			}
			version = next[1].Name()
			fingerprint = printedOf(t, run, func(string) { fingerprint = ""; onBase(row.lines) })
		}
		onBase(row.lines)
		args := []string{"release", "--releases", out, "--apply"}
		if last != "" {
			args = append(args, "--previous", filepath.Join(out, last))
		}
		code, printed := run(args...)
		if code != 0 {
			t.Fatalf("%s: exit %d\n%s", row.name, code, printed)
		}
		made, err := os.ReadDir(out)
		if err != nil || len(made) == 0 {
			t.Fatalf("%s: the releases: %v (%v)", row.name, made, err)
		}
		if last = made[len(made)-1].Name(); last != row.version {
			t.Fatalf("%s: the last release is %s, want %s", row.name, last, row.version)
		}
	}
	log := readIn(t, out, "3.0.1/changelog.json")
	for _, want := range []string{"quieter", "the base my-rules 1.0.0 to 1.1.0"} {
		if !strings.Contains(log, want) {
			t.Errorf("the changelog holds no %q:\n%s", want, log)
		}
	}
}

// releasedOn writes the base of the rulebook run is in by on, with the
// fingerprint the refusal of an empty one gives, releases it, and answers the
// release's folder.
func releasedOn(t *testing.T, run func(...string) (int, string), on func(fingerprint string)) string {
	t.Helper()
	on("")
	_, said := run("release", "--releases", testenv.TempDir(t), "--apply")
	on(regexp.MustCompile(`t2:[0-9a-f]+`).FindString(said))
	out := testenv.TempDir(t)
	if code, said := run("release", "--releases", out, "--apply"); code != 0 {
		t.Fatalf("the release over the base: exit %d\n%s", code, said)
	}
	made, err := os.ReadDir(out)
	if err != nil || len(made) != 1 {
		t.Fatalf("the releases over the base: %v (%v)", made, err)
	}
	return filepath.Join(out, made[0].Name())
}

// readsOverTheBase checks that the verbs that read a rulebook on a base read
// it over the base, from run's folder.
func readsOverTheBase(t *testing.T, run func(...string) (int, string), exit int, says string) {
	t.Helper()
	// validate reads the rulebook over its base: the base's rule and its own
	if code, said := run("validate"); code != 0 || !strings.Contains(said, "2 rules, 0 findings") {
		t.Errorf("validate over the base: exit %d\n%s", code, said)
	}
	// prove runs over the same rules, so a base's rule can be named
	if code, said := run("prove", "base.general.1"); code != exit || !strings.Contains(said, says) {
		t.Errorf("prove of a base's rule: exit %d\n%s", code, said)
	}
}

// printedOf is the fingerprint the refusal of an empty one prints.
func printedOf(t *testing.T, run func(...string) (int, string), on func(fingerprint string)) string {
	t.Helper()
	on("")
	_, said := run("release", "--releases", testenv.TempDir(t), "--apply")
	return regexp.MustCompile(`t2:[0-9a-f]+`).FindString(said)
}

// refusesAnUnnamedPublisher checks that code of the base by a publisher the
// rulebook doesn't name is neither proved nor released, and writes nothing.
func refusesAnUnnamedPublisher(t *testing.T, run func(...string) (int, string)) {
	t.Helper()
	out := testenv.TempDir(t)
	for _, args := range [][]string{{"prove"}, {"release", "--releases", out}, {"release", "--releases", out, "--apply"}} {
		code, said := run(args...)
		if code == 0 || !strings.Contains(said, "no-loops by me") || !strings.Contains(said, `"me"`) {
			t.Errorf("%v with its publisher unnamed: exit %d\n%s", args, code, said)
		}
	}
	if made, err := os.ReadDir(out); err != nil || len(made) != 0 {
		t.Errorf("a release was written with a publisher unnamed: %v (%v)", made, err)
	}
}

// TestARulebookOnABaseInASubfolderIsReadOverIt: a rulebook that stands on a
// base and is kept in a folder of its repository, not at the top of it, is
// validated, proven and released over the base.
// Risk: the base's rules are looked for at the repository's root, and the
// rulebook is read or released with its own rules alone.
func TestARulebookOnABaseInASubfolderIsReadOverIt(t *testing.T) {
	t.Parallel()
	_, baseDir, baseRun, _ := tablesProject(t)
	edit(t, baseDir, "rulebook.json", `"my-rules"`, `"company"`)
	writeIn(t, baseDir, "bindings.jsonl", `{"rule_id":"base.general.1","n":1,"tool_id":"lint","target":"source","entry":"max-len","entry_value":80,"severity":"error","rung":1,"run_point":"commit"}`+"\n")
	writeIn(t, baseDir, "tools.jsonl", `{"tool_id":"lint","description":"A linter.","hand_written_presets":false}`+"\n")
	versions := testenv.TempDir(t)
	if code, said := baseRun("release", "--releases", versions, "--apply"); code != 0 {
		t.Fatalf("the base's release: exit %d\n%s", code, said)
	}
	folders, err := os.ReadDir(versions)
	if err != nil || len(folders) != 1 {
		t.Fatalf("the base's releases: %v (%v)", folders, err)
	}

	cfg, repository, _, _ := tablesProject(t)
	// the repository's own rulebook makes way for one a folder down
	dir := filepath.Join(repository, "books", "ours")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(repository)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() == ".git" || e.Name() == "books" {
			continue
		}
		if err := os.Rename(filepath.Join(repository, e.Name()), filepath.Join(dir, e.Name())); err != nil {
			t.Fatal(err)
		}
	}
	writeIn(t, dir, "rules.jsonl", strings.NewReplacer("base.general.1", "base.general.2", "Say why.", "Say who.").Replace(readIn(t, dir, "rules.jsonl")))
	run := func(args ...string) (int, string) {
		t.Helper()
		// run at the top, and the rulebook is found below it
		_, code, said := loadsOf(t, cfg, repository, args...)
		return code, said
	}
	folder := releasedOn(t, run, func(fingerprint string) {
		t.Helper()
		was := regexp.MustCompile(`\n\s*"base": \{[^}]*\},`).ReplaceAllString(readIn(t, dir, "rulebook.json"), "")
		base := `"base": {"name": "company", "version": "` + folders[0].Name() + `", "source": "` + filepath.ToSlash(versions) + `", "fingerprint": "` + fingerprint + `"},`
		writeIn(t, dir, "rulebook.json", strings.Replace(was, "{", "{\n  "+base, 1))
	})
	rules := readIn(t, folder, "rules.jsonl")
	for _, want := range []string{`"Say why."`, `"Say who."`} {
		if !strings.Contains(rules, want) {
			t.Errorf("the released rules.jsonl holds no %s:\n%s", want, rules)
		}
	}
	// prove gets as far as the tool this machine has no plugin for
	readsOverTheBase(t, run, 4, "no tool the book binds can be run")
}
