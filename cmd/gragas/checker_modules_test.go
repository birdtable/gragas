package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	hoststore "github.com/birdtable/gragas/internal/host/store"
)

// TestARulebooksCheckerModulesAreRead: a rulebook.json that holds
// checker_modules loads, and an item that is not whole, names no checker or is
// a second one for its checker is refused.
// Risk: an engine refuses every release made with the list, or takes a module
// no reader can use.
func TestARulebooksCheckerModulesAreRead(t *testing.T) {
	t.Parallel()
	cfg := lockConfig(t)
	// The state folder is trusted only where no other account may write.
	if err := os.Chmod(filepath.Dir(cfg.StateDir), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg.Settings.Programs.Git = configtest.Git(t)
	dir := testenv.TempDir(t)
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.email", "a@example.com"}, {"config", "user.name", "a"}, {"commit", "-qm", "start", "--allow-empty"}} {
		configtest.MustGit(t, dir, nil, args...)
	}
	// The store main wires: it fills the tables from rulebook.json.
	if code, said := ranOver(t.Context(), t, cfg, dir, hoststore.New(storeFiles(), nil, coreapi.StoreFill()...),
		"init", "--kind", "rulebook", "--name", "my-rules", "--owner", "me", "--apply"); code != 0 {
		t.Fatalf("gragas init: exit %d\n%s", code, said)
	}
	writeIn(t, dir, "checkers.jsonl", `{"licence":"MIT","name":"go-analyzers","publisher":"example","tool":"go"}`+"\n")
	source := readIn(t, dir, "rulebook.json")

	// load reads the rulebook with the items given as its list, keys in order
	// and no space, the form gragas writes.
	load := func(items string) (coreapi.BookReport, error) {
		t.Helper()
		var doc map[string]json.RawMessage
		if err := json.Unmarshal([]byte(source), &doc); err != nil {
			t.Fatal(err)
		}
		doc["checker_modules"] = json.RawMessage("[" + items + "]")
		keys := make([]string, 0, len(doc))
		for _, key := range slices.Sorted(maps.Keys(doc)) {
			keys = append(keys, `"`+key+`":`+string(doc[key]))
		}
		writeIn(t, dir, "rulebook.json", "{"+strings.Join(keys, ",")+"}\n")
		p := testWorld(t, nil, cfg)
		p.Store = hoststore.New(storeFiles(), nil, coreapi.StoreFill()...)
		root, err := p.Tree.(*hostfs.Tree).Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		return coreapi.LoadBook(t.Context(), p, root)
	}
	const whole = `{"checker":"go-analyzers","module":"example.com/a","requires":[{"module":"example.com/b","sum":"h1:y","version":"v1.0.0"}],"sum":"h1:x","version":"v1.0.0"}`
	// requiring is whole with the modules given as what it requires.
	requiring := func(modules string) string {
		return `{"checker":"go-analyzers","module":"example.com/a","requires":[` + modules + `],"sum":"h1:x","version":"v1.0.0"}`
	}
	for _, items := range []string{"", whole} {
		if rep, err := load(items); err != nil || len(rep.Findings) != 0 {
			t.Fatalf("the list [%s] is not taken: %v %v", items, err, rep.Findings)
		}
	}

	for check, items := range map[string]string{
		"and no more":                          `{"checker":"go-analyzers","module":"example.com/a","requires":[],"sum":"h1:x","version":"v1.0.0","zone":"x"}`,
		"leaves none of":                       `{"checker":"go-analyzers","module":"example.com/a","requires":[],"version":"v1.0.0"}`,
		"names a checker checkers.jsonl holds": `{"checker":"nobody","module":"example.com/a","requires":[],"sum":"h1:x","version":"v1.0.0"}`,
		"holds one row for a checker":          whole + "," + whole,
		"holds module, version and sum":        requiring(`{"module":"example.com/b","sum":"h1:y","version":"v1.0.0","zone":"x"}`),
		"leaves none of module, version":       requiring(`"example.com/b"`),
		"requires a module once":               requiring(`{"module":"example.com/b","sum":"h1:y","version":"v1.0.0"},{"module":"example.com/b","sum":"h1:z","version":"v1.0.0"}`),
	} {
		rep, err := load(items)
		if said := fmt.Sprint(err, rep.Findings); !strings.Contains(said, check) {
			t.Errorf("the check %q does not refuse its item: %s", check, said)
		}
	}
}
