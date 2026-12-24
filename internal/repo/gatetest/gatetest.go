// Package gatetest gives the gate's tests the rulebook gragas pins: the release
// .gragas/pin.json names, read from the clone's releases folder by its content hash
// (internal/dev/pinned), which task tools places. It reads no network and no account's
// cache, so a test's isolated home never hides it, and a copy that is not there is a
// failure naming the line that places it, never a skip.
// A test imports it from _test.go files only.
package gatetest

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/dev/pinned"
	"github.com/birdtable/gragas/internal/ordered"
)

// Book is the pinned rulebook, and the repository that pins it.
type Book struct {
	// Dir is the release's folder, with the rulebook in its rulebook folder.
	Dir string
	// Rulebook is that folder, as a file system.
	Rulebook fs.FS
	// Root is the repository that pins the release, whose own presets/ Shipped reads.
	Root string
	// Stated is the rules of a release that is a package, and Bundled whether
	// it is one: gate.Rules takes both, with Rulebook for a release that is not.
	Stated  []pinned.Rule
	Bundled bool
}

// Of is the rulebook the repository at root pins, from its releases folder. A pin
// with no release in that folder at its content hash fails t, naming the line that
// places it. environ is the test's own environment (configtest.Inherited), which
// may name another releases folder (pinned.ReleasesVar).
func Of(t testing.TB, root string, environ []string) Book {
	t.Helper()
	rel, err := pinned.Book(root, environ)
	if err != nil {
		t.Fatal(err)
	}
	stated, bundled, err := rel.Stated()
	if err != nil {
		t.Fatal(err)
	}
	source, err := rel.Source()
	if err != nil {
		t.Fatal(err)
	}
	return Book{Dir: rel.Dir, Rulebook: os.DirFS(filepath.Join(source, "rulebook")), Root: root, Stated: stated, Bundled: bundled}
}

// Shipped is the set of rules the repository's committed, generated presets ship: every rule id named on a line
// between a "generated:<name>:begin" line and its end in a file below presets/<tool>/ that opens
// with the generated mark (link.Mark), which is what "held" means to the register test: what the
// file enables. The plugin that serves the tool writes the file, and preset --check
// holds it byte for byte while it carries the mark, so the lines read here are the generated ones.
// A file a project took over, its mark removed, ships nothing here, and neither does a file of a
// tool the identity lists in hand_written_presets, which preset --check compares none of: the set
// read here is the set that check holds.
//
// Only a file a locked plugin writes counts (compared): the tool and preset path of its manifest, the
// files preset --check loads from plugins/lock.yaml and compares. A marked file no plugin writes is
// compared by nothing, so it fails t, naming the file, and ships nothing here.
func (b Book) Shipped(t testing.TB) map[string]bool {
	t.Helper()
	presets := os.DirFS(filepath.Join(b.Root, "presets"))
	tools, err := fs.ReadDir(presets, ".")
	if err != nil {
		t.Fatal(err)
	}
	hand := b.handWritten(t)
	compared := b.compared(t)
	out := map[string]bool{}
	for _, tool := range tools {
		if !tool.IsDir() || slices.Contains(hand, tool.Name()) {
			continue
		}
		shippedOf(t, presets, tool.Name(), compared, out)
	}
	return out
}

// shippedOf adds to out the rule ids the marked files of one tool's folder of presets ship, and fails
// t for a marked file no plugin writes.
func shippedOf(t testing.TB, presets fs.FS, tool string, compared, out map[string]bool) {
	t.Helper()
	files, err := fs.ReadDir(presets, tool)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if f.IsDir() {
			continue
		}
		rel := path.Join(tool, f.Name())
		data, err := fs.ReadFile(presets, rel)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(firstLine(string(data)), link.Mark()) {
			continue
		}
		if !compared[rel] {
			t.Errorf("presets/%s opens with the generated mark, and no plugin of the lock in plugins/ writes it, so preset --check compares nothing of it: take the file away, or list its tool in hand_written_presets", rel)
			continue
		}
		for _, id := range generatedRules(string(data)) {
			out[id] = true
		}
	}
}

// firstLine is text up to its first newline.
func firstLine(text string) string {
	first, _, _ := strings.Cut(text, "\n")
	return first
}

// compared is the preset files below presets/ that the locked plugins write (comparedIn), and fails
// t where it cannot be read.
func (b Book) compared(t testing.TB) map[string]bool {
	t.Helper()
	out, err := comparedIn(os.DirFS(filepath.Join(b.Root, "plugins")))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// lockForms is the two forms of the plugin lock and the manifest each pins, the one read first first.
func lockForms() [2]struct{ lock, manifest string } {
	return [2]struct{ lock, manifest string }{{"lock.json", "plugin.json"}, {"lock.yaml", "plugin.yaml"}}
}

// comparedIn is the preset files, as "<tool>/<file>", that a plugin of the lock in plugins writes: the
// manifest's tool and its preset's path, read from <name>/<version>/ as preset --check reads the
// locked plugins. lock.json is read where it is, and lock.yaml where it is not; with neither it is
// an error, never an empty answer. A plugin with no preset writes none.
func comparedIn(plugins fs.FS) (map[string]bool, error) {
	var data []byte
	var err error
	lockName, manifestName := "", ""
	for _, f := range lockForms() {
		data, err = fs.ReadFile(plugins, f.lock)
		if err == nil {
			lockName, manifestName = f.lock, f.manifest
			break
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("plugins/%s: %w", f.lock, err)
		}
	}
	if lockName == "" {
		return nil, errors.New("plugins/ holds neither lock.json nor lock.yaml, so no preset is compared")
	}
	lock, err := ordered.ParseStrict(data)
	if err != nil {
		return nil, fmt.Errorf("plugins/%s: %w", lockName, err)
	}
	m, ok := lock.(*ordered.Map)
	if !ok {
		return nil, fmt.Errorf("plugins/%s is not a map", lockName)
	}
	out := map[string]bool{}
	for _, e := range m.List("plugins") {
		entry, ok := e.(*ordered.Map)
		if !ok {
			return nil, fmt.Errorf("an entry of plugins/%s is not a map", lockName)
		}
		name := path.Join(entry.Str("name"), entry.Str("version"), manifestName)
		manifest, err := fs.ReadFile(plugins, name)
		if err != nil {
			return nil, fmt.Errorf("plugins/%s: %w", name, err)
		}
		doc, err := ordered.ParseStrict(manifest)
		if err != nil {
			return nil, fmt.Errorf("plugins/%s: %w", name, err)
		}
		tool, _ := ordered.Pointer(doc, "/tool")
		file, ok := ordered.Pointer(doc, "/preset/path")
		if !ok {
			continue
		}
		out[path.Join(ordered.Str(tool), ordered.Str(file))] = true
	}
	return out, nil
}

// handWritten is the tools the book's identity lists in hand_written_presets, none when the book
// has no identity file or lists none.
func (b Book) handWritten(t testing.TB) []string {
	t.Helper()
	data, err := fs.ReadFile(b.Rulebook, format.IdentityFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	doc, err := ordered.ParseStrict(data)
	if err != nil {
		t.Fatal(err)
	}
	if m, ok := doc.(*ordered.Map); ok {
		return ordered.Strings(m.List("hand_written_presets"))
	}
	return nil
}

// ruleID is a rule id as a preset's line names it: part.concern.n.
var ruleID = regexp.MustCompile(`^[a-z]+\.[a-z][a-z0-9-]*\.[0-9]+$`)

// generatedRules is the rule ids text names on its generated lines, when its first line carries
// the generated mark: the words of the comment of each line between a "generated:<name>:begin"
// line and the next "generated:<name>:end", in the order of the file. Text with no mark names none,
// and so does a line outside a block or a block whose end never comes: what the register test
// counts as held is what the plugin wrote, never more.
func generatedRules(text string) []string {
	lines := strings.Split(text, "\n")
	if !strings.Contains(lines[0], link.Mark()) {
		return nil
	}
	var out, block []string
	end := ""
	for _, l := range lines[1:] {
		l = strings.TrimSpace(l)
		switch {
		case end == "":
			end = endOf(l)
		case l == end:
			out, block, end = append(out, block...), nil, ""
		default:
			block = append(block, commentRules(l)...)
		}
	}
	return out
}

// endOf is the line that ends the generated block l begins, or "" when l begins none.
func endOf(l string) string {
	name, ok := strings.CutPrefix(l, "# generated:")
	if !ok {
		return ""
	}
	if name, ok = strings.CutSuffix(name, ":begin"); !ok {
		return ""
	}
	return "# generated:" + name + ":end"
}

// commentRules is the rule ids the comment of line l names, in its order.
func commentRules(l string) []string {
	_, comment, ok := strings.Cut(l, "#")
	if !ok {
		return nil
	}
	var out []string
	for _, w := range strings.FieldsFunc(comment, func(r rune) bool { return r == ',' || r == ' ' || r == '(' || r == ')' }) {
		if ruleID.MatchString(w) {
			out = append(out, w)
		}
	}
	return out
}
