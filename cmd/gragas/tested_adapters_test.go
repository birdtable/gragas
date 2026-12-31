package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/model"
)

// TestAReleaseKeepsItsTestedAdapters: the adapters a rulebook names as tested
// reach the release's rulebook.json and are read back from it, and a row with
// no version or with a key too many is refused.
// Risk: a release drops the adapters it was tested on, or a row is loaded in
// part without a word.
func TestAReleaseKeepsItsTestedAdapters(t *testing.T) {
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
	run := func(args ...string) (int, string) {
		t.Helper()
		// The store main wires: it fills the tables from rulebook.json.
		return ranOver(t.Context(), t, cfg, dir, hoststore.New(storeFiles(), nil, coreapi.StoreFill()...), args...)
	}
	if code, said := run("init", "--kind", "rulebook", "--name", "my-rules", "--owner", "me", "--apply"); code != 0 {
		t.Fatalf("gragas init: exit %d\n%s", code, said)
	}
	if code, said := run("rule", "new", "--concern", "base.general", "--statement", "Say why.", "--strength", "must", "--apply"); code != 0 {
		t.Fatalf("gragas rule new: exit %d\n%s", code, said)
	}
	source := readIn(t, dir, "rulebook.json")
	// No command but a plugin's proof names an adapter, so the test does.
	// Keys in order and no space, the form gragas writes.
	with := func(rows string) string {
		t.Helper()
		var doc map[string]json.RawMessage
		if err := json.Unmarshal([]byte(source), &doc); err != nil {
			t.Fatal(err)
		}
		doc["tested_adapters"] = json.RawMessage("[" + rows + "]")
		keys := make([]string, 0, len(doc))
		for _, key := range slices.Sorted(maps.Keys(doc)) {
			keys = append(keys, `"`+key+`":`+string(doc[key]))
		}
		return "{" + strings.Join(keys, ",") + "}\n"
	}
	writeIn(t, dir, "rulebook.json", with(`{"name":"vet-adapter","version":"3.0.0"},{"name":"lint-adapter","version":"1.0.0"}`))
	out := testenv.TempDir(t)
	if code, said := run("release", "--releases", out, "--apply"); code != 0 {
		t.Fatalf("gragas release: exit %d\n%s", code, said)
	}
	folders, err := os.ReadDir(out)
	if err != nil || len(folders) != 1 {
		t.Fatalf("the releases folder holds %d entries (%v), want the one version", len(folders), err)
	}
	released := readIn(t, filepath.Join(out, folders[0].Name()), "rulebook.json")

	writeIn(t, dir, "rulebook.json", released)

	// load reads the rulebook as gragas does, over the store main wires.
	load := func() (coreapi.BookReport, error) {
		t.Helper()
		p := testWorld(t, nil, cfg)
		p.Store = hoststore.New(storeFiles(), nil, coreapi.StoreFill()...)
		root, err := p.Tree.(*hostfs.Tree).Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		return coreapi.LoadBook(t.Context(), p, root)
	}
	rep, err := load()
	if err != nil || len(rep.Findings) != 0 || rep.Book.Identity.Tested == nil {
		t.Fatalf("the released rulebook.json is not read back: %v %v", err, rep.Findings)
	}
	want := []model.Version{{Name: "lint-adapter", Version: "1.0.0"}, {Name: "vet-adapter", Version: "3.0.0"}}
	if got := rep.Book.Identity.Tested.Adapters; !reflect.DeepEqual(got, want) {
		t.Errorf("the released adapters read back as %v, want %v", got, want)
	}

	for what, row := range map[string]string{
		"no version":     `{"name":"lint-adapter"}`,
		"a key too many": `{"name":"lint-adapter","version":"1.0.0","zone":"x"}`,
	} {
		writeIn(t, dir, "rulebook.json", with(row))
		rep, err := load()
		if said := fmt.Sprint(err, rep.Findings); !strings.Contains(said, "tested_adapters") {
			t.Errorf("a row with %s is loaded: %s", what, said)
		}
	}
}
