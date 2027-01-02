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
	"time"

	"github.com/birdtable/go-proc/proc"

	configtest "github.com/birdtable/gragas/internal/config/testing"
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

// scalarText is the text of a time as written, quoted or not, and "" for any
// other value.
func scalarText(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case ordered.Timestamp:
		return string(v)
	}
	return ""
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
		at, _ := entry.Get("time")
		if _, err := time.Parse(time.RFC3339, scalarText(at)); err != nil {
			bad("the time is missing or is no RFC 3339 time, as 2026-01-02T15:04:05Z")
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
	const at = "time: 2026-01-02T15:04:05.5Z\n"
	for _, plant := range []struct{ file, name, entry, want string }{
		{"made.yaml", "an unquoted colon", "kind: Fixed\nbody: a word: and more\n" + at, "double quotes"},
		{"made.yaml", "an unknown kind", "kind: Mended\nbody: words\n" + at, `the kind "Mended"`},
		{"made.yaml", "an empty body", "kind: Fixed\nbody: \"\"\n" + at, "the body is empty"},
		{"made.yaml", "an unknown key", "kind: Fixed\nbody: words\nbdoy: words\n" + at, `no key "bdoy"`},
		{"made.yaml", "a key twice", "kind: Fixed\nbody: words\nbody: more\n" + at, "written twice"},
		{"made.yaml", "no time", "kind: Fixed\nbody: words\n", "RFC 3339"},
		{"made.yaml", "a time with no clock", "kind: Fixed\nbody: words\ntime: 2026-01-02\n", "RFC 3339"},
		{"made.yml", "another extension", "kind: Fixed\nbody: words\n" + at, "no file but a .yaml one"},
	} {
		name := ".changes/unreleased/" + plant.file
		got, err := unreadEntries(fstest.MapFS{
			".changie.yaml": config,
			name:            {Data: []byte(plant.entry)},
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || !strings.HasPrefix(got[0], name+": ") || !strings.Contains(got[0], plant.want) {
			t.Errorf("%s: got %q, want one red with %q", plant.name, got, plant.want)
		}
	}
}

// changie holds the pinned changie to its pin, and answers how to run it in a
// folder.
func changie(t *testing.T) func(dir string, args ...string) (string, error) {
	t.Helper()
	bin, says := pinnedProgram(t, "changie")
	run := func(dir string, args ...string) (string, error) {
		res, err := proc.Run(t.Context(), proc.Cmd{Path: bin, Args: args, Dir: dir, Env: configtest.Inherited(),
			Timeout: time.Minute, MaxOutput: 1 << 20, Drain: 10 * time.Second})
		out := string(res.Stdout) + string(res.Stderr)
		if err == nil && res.Code != 0 {
			err = fmt.Errorf("exit %d", res.Code)
		}
		return out, err
	}
	if out, err := run("", "--version"); err != nil || !strings.Contains(out, says) {
		t.Fatalf("%s does not say tools.yaml's %q: %v\n%s", bin, says, err, out)
	}
	return run
}

// TestTheChangelogTemplateWritesLintedLists: changie writes a change as an item of a dash list, with a blank line on
// each side of the list, as markdownlint's MD004 and MD032 want a list that holds lists of its own.
// Risk: every release writes a changelog that fails the lint a project's Markdown is held to.
func TestTheChangelogTemplateWritesLintedLists(t *testing.T) {
	t.Parallel()
	data, err := fs.ReadFile(os.DirFS(root), ".changie.yaml")
	if err != nil {
		t.Fatal(err)
	}
	config, err := changeMap(data)
	if err != nil {
		t.Fatal(err)
	}
	if got := config.Str("changeFormat"); got != "- {{.Body}}" {
		t.Errorf("changeFormat is %q, want a dash item, the marker the changes' own lists use", got)
	}
	newlines, ok := config.Get("newlines")
	if !ok {
		t.Fatal(".changie.yaml holds no newlines")
	}
	for _, key := range []string{"beforeKind", "afterKind"} {
		if got, _ := newlines.(*ordered.Map).Get(key); fmt.Sprint(got) != "1" {
			t.Errorf("newlines.%s is %v, want 1: a list stands between blank lines", key, got)
		}
	}
}

// TestTheChangelogChangieMergesHasNoStrayBlankLines merges one made-up release under the repository's own header and
// settings.
// Risk: every release writes a changelog with a heading against its text, or two blank lines in a row.
func TestTheChangelogChangieMergesHasNoStrayBlankLines(t *testing.T) {
	run := changie(t)
	files := map[string]string{".changes/v0.9.0.md": "## v0.9.0 - 2026-01-02\n\n### Fixed\n\n- words\n"}
	for _, name := range []string{".changie.yaml", ".changes/header.tpl.md"} {
		data, err := fs.ReadFile(os.DirFS(root), name)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = string(data)
	}
	dir := writeModule(t, files)
	if out, err := run(dir, "merge"); err != nil {
		t.Fatalf("changie merge: %v\n%s", err, out)
	}
	got, err := fs.ReadFile(os.DirFS(dir), "CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(got), "# Changelog\n\n") || strings.Contains(string(got), "\n\n\n") ||
		!strings.Contains(string(got), ").\n\n## v0.9.0 ") {
		t.Errorf("the merged changelog starts %q", got)
	}
}

// TestTheNextNumberBeforeOne asks the pinned changie for the number after 0.9.0 over one made-up entry of each kind,
// by the repository's own .changie.yaml.
// Risk: one noted change answers 1.0.0, a number only the maintainers choose (docs/checks.md, Releases).
func TestTheNextNumberBeforeOne(t *testing.T) {
	run := changie(t)
	config, err := fs.ReadFile(os.DirFS(root), ".changie.yaml")
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := changeMap(config)
	if err != nil {
		t.Fatal(err)
	}
	next := map[string]string{
		"Added": "v0.10.0", "Changed": "v0.10.0", "Deprecated": "v0.10.0", "Removed": "v0.10.0",
		"Fixed": "v0.9.1", "Security": "v0.9.1",
	}
	kinds := parsed.List("kinds")
	if len(kinds) != len(next) {
		t.Errorf(".changie.yaml lists %d kinds, and %d are asked here", len(kinds), len(next))
	}
	for _, k := range kinds {
		m, ok := k.(*ordered.Map)
		if !ok {
			t.Fatalf("a kind is no mapping: %v", k)
		}
		kind := m.Str("label")
		dir := writeModule(t, map[string]string{
			".changie.yaml":                string(config),
			".changes/v0.9.0.md":           "",
			".changes/unreleased/one.yaml": "kind: " + kind + "\nbody: words\ntime: 2026-01-02T15:04:05Z\n",
		})
		got, err := run(dir, "next", "auto")
		if err != nil || strings.TrimSpace(got) != next[kind] {
			t.Errorf("after one %s change changie answers %q (%v), want %s", kind, strings.TrimSpace(got), err, next[kind])
		}
	}
}
