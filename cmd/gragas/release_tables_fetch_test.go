package main

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	hoststore "github.com/birdtable/gragas/internal/host/store"
)

// TestAProjectReadsAReleaseOfTableFilesHeldFileByFile: a release with table
// files and no bundle.json is taken by a project, its lock holds a digest for
// each table file, its rules are read from them, and a table file edited in
// the cache is refused against the lock's digest for that file.
// Risk: a release without a bundle cannot be used, or an edited table is read
// as the release the lock names.
func TestAProjectReadsAReleaseOfTableFilesHeldFileByFile(t *testing.T) {
	t.Parallel()
	p := projectOfTables(t, nil)
	cfg, dir, versions, release, hash, run := p.cfg, p.dir, p.versions, p.release, p.hash, p.run
	wrong := "t2:" + strings.Repeat("0", 64)
	var said string
	lock := readIn(t, dir, ".gragas/lock.json")
	tables, err := filepath.Glob(filepath.Join(release, "*.jsonl"))
	if err != nil || len(tables) == 0 {
		t.Fatalf("the fixture's tables: %v (%v)", tables, err)
	}
	rules, err := filepath.Glob(filepath.Join(release, "*", "*", "rules", "*.jsonl"))
	if err != nil || len(rules) == 0 {
		t.Fatalf("the fixture's rule files: %v (%v)", rules, err)
	}
	// that each digest is its file's is held below, by the file edited
	for _, at := range append(tables, rules...) {
		name, err := filepath.Rel(release, at)
		if err != nil {
			t.Fatal(err)
		}
		entry := `"digest":"sha256:[0-9a-f]{64}","path":"` + regexp.QuoteMeta(filepath.ToSlash(name)) + `"`
		if !regexp.MustCompile(entry).MatchString(lock) {
			t.Errorf("the lock holds no digest for %s:\n%s", name, lock)
		}
	}
	if code, said := run("explain", "go.errors.1"); code != 0 || !strings.Contains(said, "A returned error is handled or passed on.") {
		t.Fatalf("gragas explain: exit %d\n%s", code, said)
	}

	var held string
	err = filepath.WalkDir(cfg.CacheDir, func(at string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Base(filepath.Dir(at)) != "rules" {
			return err
		}
		data, err := os.ReadFile(at)
		if strings.Contains(string(data), "handled or passed on") {
			held = at
		}
		return err
	})
	if err != nil || held == "" {
		t.Fatalf("no rule file in the cache holds the rule: %v", err)
	}
	if err := os.Chmod(held, 0o600); err != nil {
		t.Fatal(err)
	}
	edit(t, filepath.Dir(held), filepath.Base(held), "handled or passed on", "ignored")
	// a pin that has moved on reads the lock's release, each file held to the
	// lock's own digest of it
	next := filepath.Join(versions, "1.1.0")
	if err := os.CopyFS(next, os.DirFS(release)); err != nil {
		t.Fatal(err)
	}
	edit(t, next, "rulebook.json", `"version": "1.0.0"`, `"version": "1.1.0"`)
	pin := strings.Replace(readIn(t, dir, ".gragas/pin.json"), `"version":"1.0.0"`, `"version":"1.1.0"`, 1)
	writeIn(t, dir, ".gragas/pin.json", strings.Replace(pin, hash, wrong, 1))
	_, said = run("fetch", "--apply")
	moved := ""
	for _, h := range regexp.MustCompile(`t2:[0-9a-f]{64}`).FindAllString(said, -1) {
		if h != wrong {
			moved = h
		}
	}
	writeIn(t, dir, ".gragas/pin.json", strings.Replace(pin, hash, moved, 1))
	code, said := run("explain", "go.errors.1")
	if code == 0 || !strings.Contains(said, "rules/errors.jsonl has the digest") || !strings.Contains(said, "lock holds") || strings.Contains(said, "ignored") {
		t.Errorf("gragas explain over an edited table: exit %d\n%s", code, said)
	}
}

// TestAQuerySaysATableReleasesTrialsWereNotCounted: a release with tables and
// no changelog.json and no bundle lists no release of a rule on trial and no
// history, and a query of rule_trials says they were not counted.
// Risk: no row is read as a count of none.
func TestAQuerySaysATableReleasesTrialsWereNotCounted(t *testing.T) {
	t.Parallel()
	p := projectOfTables(t, func(release string) {
		rules := readIn(t, release, "rules.jsonl")
		trial := strings.Replace(rules, `"status":"active"`, `"status":"trial"`, 1)
		if trial == rules {
			t.Fatal("the fixture holds no active rule")
		}
		writeIn(t, release, "rules.jsonl", trial)
	})
	for _, table := range []string{"rule_trials", "rule_history"} {
		// The store main wires: it knows the project's tables too.
		code, said := ranOver(t.Context(), t, p.cfg, p.dir, hoststore.New(storeFiles(), nil, coreapi.StoreFill()...),
			"query", "SELECT rule_id FROM "+table, "--json")
		var doc struct {
			Rows       [][]any
			NotChecked []string `json:"not_checked"`
		}
		if err := json.Unmarshal([]byte(said), &doc); code != 0 || err != nil {
			t.Fatalf("%s: exit %d, %v\n%s", table, code, err, said)
		}
		why := "the releases that shipped a rule on trial: not counted, since the pinned release holds no changelog.json"
		if table == "rule_history" {
			why = "the history: not read, since the pinned release holds no bundle"
		}
		if len(doc.Rows) != 0 || len(doc.NotChecked) != 1 || !strings.HasPrefix(doc.NotChecked[0], why) {
			t.Errorf("%s: %d rows and %q", table, len(doc.Rows), doc.NotChecked)
		}
	}
}

// TestAQuerySaysATableReleasesHistoryWasNotRead: a release with tables and no
// bundle holds no history, and a query that reads rule_history, itself or
// through a name of its own, says it was not read; a query of another table says nothing of it.
// Risk: no row is read as no history.
func TestAQuerySaysATableReleasesHistoryWasNotRead(t *testing.T) {
	t.Parallel()
	p := projectOfTables(t, nil)
	const why = "the history: not read, since the pinned release holds no bundle"
	for _, c := range []struct {
		query string
		says  bool
	}{
		{"SELECT rule_id FROM rule_history", true},
		{"WITH past AS (SELECT rule_id FROM rule_history) SELECT rule_id FROM past", true},
		{"SELECT rule_id FROM rules WHERE rule_id = 'no.such.1'", false},
	} {
		// The store main wires: it knows the project's tables too.
		code, said := ranOver(t.Context(), t, p.cfg, p.dir, hoststore.New(storeFiles(), nil, coreapi.StoreFill()...),
			"query", c.query, "--json")
		var doc struct {
			Rows       [][]any
			NotChecked []string `json:"not_checked"`
		}
		if err := json.Unmarshal([]byte(said), &doc); code != 0 || err != nil {
			t.Fatalf("%s: exit %d, %v\n%s", c.query, code, err, said)
		}
		says := len(doc.NotChecked) == 1 && strings.HasPrefix(doc.NotChecked[0], why)
		if len(doc.Rows) != 0 || says != c.says || (!c.says && len(doc.NotChecked) != 0) {
			t.Errorf("%s: %d rows and %q", c.query, len(doc.Rows), doc.NotChecked)
		}
	}
}

// fetchedProject is a project pinned to a release of table files alone.
type fetchedProject struct {
	cfg                          config.Config
	dir, versions, release, hash string
	run                          func(args ...string) (int, string)
}

// projectOfTables inits a project on a copy of the fixture release, after
// change, if any, edits the copy.
func projectOfTables(t *testing.T, change func(release string)) fetchedProject {
	t.Helper()
	const fixture = "../../internal/core/release/testdata/folder/1.0.0"
	versions := t.TempDir()
	if err := os.CopyFS(filepath.Join(versions, "1.0.0"), os.DirFS(fixture)); err != nil {
		t.Fatal(err)
	}
	release := filepath.Join(versions, "1.0.0")
	if change != nil {
		change(release)
	}
	// the table loader reads no scope of a package yet, so the copy drops it
	scopes := readIn(t, release, "rule_scopes.jsonl")
	writeIn(t, release, "rule_scopes.jsonl", strings.Replace(scopes, `{"rule_id":"go.server.1","scope_id":"http-servers"}`+"\n", "", 1))
	cfg := lockConfig(t)
	// The state folder is trusted only where no other account may write.
	if err := os.Chmod(filepath.Dir(cfg.StateDir), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg.Settings.Programs.Git = configtest.Git(t)
	dir := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.email", "a@example.com"}, {"config", "user.name", "a"}} {
		configtest.MustGit(t, dir, nil, args...)
	}
	run := func(args ...string) (int, string) {
		t.Helper()
		_, code, said := loadsOf(t, cfg, dir, args...)
		return code, said
	}
	init := func(hash string) []string {
		return []string{"init", "--kind", "project", "--rulebook", "example", "--from", filepath.ToSlash(versions), "--version", "1.0.0",
			"--content-hash", hash, "--parts", "go", "--apply"}
	}
	// a folder states no fingerprint: the refusal of a wrong one names the folder's
	wrong := "t2:" + strings.Repeat("0", 64)
	_, said := run(init(wrong)...)
	hash := ""
	for _, h := range regexp.MustCompile(`t2:[0-9a-f]{64}`).FindAllString(said, -1) {
		if h != wrong {
			hash = h
		}
	}
	if code, said := run(init(hash)...); code != 0 {
		t.Fatalf("gragas init --apply: exit %d\n%s", code, said)
	}
	return fetchedProject{cfg: cfg, dir: dir, versions: versions, release: release, hash: hash, run: run}
}
