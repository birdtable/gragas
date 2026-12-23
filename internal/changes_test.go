package internal

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/ordered"
)

// quoteIt ends a red that is about reading the file.
const quoteIt = `write the body in double quotes, with \" for a quote in it and \\ for a backslash: body: "a word: and more"`

func changeMap(data []byte) (*ordered.Map, error) {
	v, err := ordered.ParseTextKeys(data)
	if err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}
	m, ok := v.(*ordered.Map)
	if !ok {
		return nil, fmt.Errorf("not a mapping")
	}
	return m, nil
}

// unreadEntries says what is wrong with each entry of .changes/unreleased, by
// the kinds .changie.yaml lists.
func unreadEntries(repo fs.FS) ([]string, error) {
	data, err := fs.ReadFile(repo, ".changie.yaml")
	if err != nil {
		return nil, fmt.Errorf("read: %w", err)
	}
	config, err := changeMap(data)
	if err != nil {
		return nil, fmt.Errorf(".changie.yaml: %w", err)
	}
	var kinds []string
	for _, k := range config.List("kinds") {
		if m, ok := k.(*ordered.Map); ok {
			kinds = append(kinds, m.Str("label"))
		}
	}
	names, err := fs.Glob(repo, ".changes/unreleased/*")
	if err != nil {
		return nil, fmt.Errorf("glob: %w", err)
	}
	// The keys changie writes into an entry.
	keys := []string{"project", "component", "kind", "body", "time", "custom"}
	var out []string
	for _, name := range names {
		if path.Base(name) == ".gitkeep" {
			continue
		}
		bad := func(format string, args ...any) {
			out = append(out, name+": "+fmt.Sprintf(format, args...))
		}
		if path.Ext(name) != ".yaml" {
			bad("changie reads no file but a .yaml one here")
			continue
		}
		data, err := fs.ReadFile(repo, name)
		if err != nil {
			return nil, fmt.Errorf("read: %w", err)
		}
		entry, err := changeMap(data)
		if err != nil {
			bad("%v; %s", err, quoteIt)
			continue
		}
		for _, key := range entry.Keys() {
			if !slices.Contains(keys, key) {
				bad("changie knows no key %q", key)
			}
		}
		for _, r := range entry.Repeats() {
			bad("the key %q is written twice", r.Key)
		}
		if kind := entry.Str("kind"); !slices.Contains(kinds, kind) {
			bad("the kind %q is none of %s", kind, strings.Join(kinds, ", "))
		}
		if strings.TrimSpace(entry.Str("body")) == "" {
			bad("the body is empty or is not text")
		}
	}
	return out, nil
}

// TestEveryChangeEntryCanBeRead: an entry no parser reads is found only when
// the release notes are made.
func TestEveryChangeEntryCanBeRead(t *testing.T) {
	t.Parallel()
	found, err := unreadEntries(os.DirFS(root))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range found {
		t.Error(f)
	}

	config := &fstest.MapFile{Data: []byte("kinds:\n  - label: Fixed\n")}
	for _, plant := range []struct{ name, entry, want string }{
		{"an unquoted colon", "kind: Fixed\nbody: a word: and more\n", "double quotes"},
		{"an unknown kind", "kind: Mended\nbody: words\n", `the kind "Mended"`},
		{"an empty body", "kind: Fixed\nbody: \"\"\n", "the body is empty"},
		{"an unknown key", "kind: Fixed\nbody: words\nbdoy: words\n", `no key "bdoy"`},
		{"a key twice", "kind: Fixed\nbody: words\nbody: more\n", "written twice"},
	} {
		got, err := unreadEntries(fstest.MapFS{
			".changie.yaml":                 config,
			".changes/unreleased/made.yaml": {Data: []byte(plant.entry)},
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || !strings.HasPrefix(got[0], ".changes/unreleased/made.yaml: ") || !strings.Contains(got[0], plant.want) {
			t.Errorf("%s: got %q, want one red with %q", plant.name, got, plant.want)
		}
	}
}
