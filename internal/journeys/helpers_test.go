package journeys

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-files/treesum"
	"github.com/birdtable/go-gitrun/gitenv/gittest"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/repo/repotest"
)

// ruleEnv is the isolated environment of a rule command: fresh state folders
// and the account's git identity the history line names.
func ruleEnv(t *testing.T) map[string]string {
	t.Helper()
	env, _ := folders(t)
	git := journeyGit(t)
	home := filestest.Private(t)
	settings := filepath.Join(home, "settings.json")
	files := map[string]string{
		filepath.Join(home, ".gitconfig"): "[user]\n\tname = Test Person\n\temail = test@example.test\n",
		settings:                          settingsText(t, map[string]any{"programs": map[string]string{"git": git}}),
	}
	for p, body := range files {
		filestest.WriteFile(t, p, []byte(body))
	}
	env[homeKey], env["GRAGAS_CONFIG"] = home, settings
	return env
}

func read(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// fixtureParentPin is where fixture-base's rulebook.json says its parent,
// fixture-parent 0.9.0, is fetched from and the content hash it is held to:
// a host no journey reaches. A journey that fetches the parent points the
// pin at a release on this machine (localParent).
const fixtureParentPin = `      "source": "https://example.com/fixture-parent.git",
      "content_hash": "t2:ab78351089603a19341bd2b875a5f7348d516b1d60335727c5e54c1e62131640"
`

// overlayRepo is fixture-base, an overlay of fixture-parent 0.9.0 that
// excludes std.errors.2 and has lifted its exclusion of std.errors.3.
func overlayRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	copyTree(t, filepath.Join(moduleRoot(), "internal", "host", "assets", "fixture", "base"), dir)
	return dir
}

// parentFiles is the parent stand-in, release 0.9.0 of fixture-parent: the
// files of a release, each by its path from the release's root.
func parentFiles(t *testing.T) map[string]string {
	t.Helper()
	files := folderFiles(t, filepath.Join(moduleRoot(), "internal", "core", "api", "testdata", "parent", "release"))
	if _, ok := files["rulebook.json"]; !ok {
		t.Fatal("the parent stand-in holds no rulebook.json")
	}
	return files
}

// fingerprintOf is the t2: tree sum of files, as the release holding them at
// its root has: the content hash its publisher gives.
func fingerprintOf(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, filepath.FromSlash(name))), 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, dir, filepath.FromSlash(name), body)
	}
	root := configtest.Root(t, dir)
	skip := func(rel string) bool { return rel == ".git" || strings.HasPrefix(rel, ".git/") }
	sum, _, err := treesum.Sum(root, ".", treesum.Caps{Entries: 20_000, Bytes: 256 << 20, Skip: skip})
	if err != nil {
		t.Fatal(err)
	}
	return sum
}

// parentRepo is a bare repository on this machine whose tag v0.9.0 holds a
// release of fixture-parent as its publisher keeps one: files at the root of
// the tree, the tag annotated with the release's
// name, version and fingerprint. It answers the bare repository's path as a
// pin's source spells it, and the fingerprint, the content hash the publisher
// gives. The journeys reach gragas only as its binary, so the fingerprint is
// the tree sum of the files, worked out here by the package that links it.
func parentRepo(t *testing.T, env map[string]string, files map[string]string) (source, hash string) {
	t.Helper()
	hash = fingerprintOf(t, files)
	work := t.TempDir()
	put(t, work, files)
	gitIn(t, work, env, "init", "-q")
	gittest.SetConfig(t, work, "gc.auto", "0")
	gittest.SetConfig(t, work, "maintenance.auto", "false")
	// the bytes committed are the bytes hashed, whatever core.autocrlf the
	// machine's git has
	gitIn(t, work, env, "-c", "core.autocrlf=false", "add", "-A")
	gitIn(t, work, env, "-c", "core.autocrlf=false", "commit", "-q", "-m", "release")
	gitIn(t, work, env, "tag", "-a", "-m", "release fixture-parent 0.9.0\n\nfingerprint: "+hash, "v0.9.0")
	bare := filepath.Join(t.TempDir(), "parent.git")
	gitIn(t, work, env, "clone", "-q", "--bare", work, bare)
	gittest.SetConfig(t, bare, "gc.auto", "0")
	gittest.SetConfig(t, bare, "maintenance.auto", "false")
	return filepath.ToSlash(bare), hash
}

// pinParent points the extends of the overlay in dir at source, held to
// hash.
func pinParent(t *testing.T, dir, source, hash string) {
	t.Helper()
	id := read(t, dir, "rulebook.json")
	if !strings.Contains(id, fixtureParentPin) {
		t.Fatalf("rulebook.json does not pin the parent as fixture-base does:\n%s", id)
	}
	pin := fmt.Sprintf("      \"source\": %q,\n      \"content_hash\": %q\n", source, hash)
	write(t, dir, "rulebook.json", strings.Replace(id, fixtureParentPin, pin, 1))
}

// localParent points the overlay in dir at a release of the parent stand-in
// on this machine, held to its content hash, and answers its source. The
// releases cache holds nothing of it yet. A journey that fetches keeps env's
// folders short (shortFolders).
func localParent(t *testing.T, dir string, env map[string]string) string {
	t.Helper()
	source, hash := parentRepo(t, env, parentFiles(t))
	pinParent(t, dir, source, hash)
	return source
}

// cachedParent says whether the releases cache holds a release:
// a folder a fetch kept.
func cachedParent(t *testing.T, env map[string]string) bool {
	t.Helper()
	found := false
	releases := filepath.Join(appFolders(t, env).Cache, "releases")
	if _, err := os.Stat(releases); os.IsNotExist(err) {
		return false
	}
	for _, e := range repotest.ListOrNone(t, releases, "") {
		if !e.Dir && path.Base(e.Path) == "rulebook.json" {
			found = true
		}
	}
	return found
}

// flat is s with every run of spaces and line breaks one space, so a check
// reads a message whatever the width wrapped it at.
func flat(s string) string { return strings.Join(strings.Fields(s), " ") }

const promoteRules = `{"id":"go.errors.1","statement":"Wrap an error.","strength":"must","status":"proposed","origin":"authored","tags":["go","go.errors"],"sources":[{"ref":"effective-go","backs":"statement"}],"pairs":[{"number":1,"target":"source"}]}
{"id":"go.errors.2","statement":"Log an error once.","strength":"may","status":"proposed","origin":"authored","tags":["go","go.errors"],"sources":[{"ref":"effective-go","backs":"statement"}]}
{"id":"go.errors.3","statement":"Return an error.","strength":"must","status":"proposed","origin":"authored","tags":["go","go.errors"],"sources":[{"ref":"effective-go","backs":"statement"}]}
`

const promoteSources = `{"kind":"guide","locator":"https://go.dev/doc/effective_go","source_id":"effective-go","title":"Effective Go"}
`

// promoteRepo is the history rulebook with three proposed rules of its own: a
// must with its source and pair, a may with its source, and a must with no pair.
func promoteRepo(t *testing.T) string {
	t.Helper()
	dir := historyRepo(t, "")
	for name, body := range map[string]string{rulesFile: promoteRules, "sources.jsonl": promoteSources} {
		filestest.WriteFile(t, filepath.Join(dir, name), []byte(body))
	}
	return dir
}

// bindRepo is the promote book with go.errors.2 active, since a proposed rule
// is in no preset and a binding of it moves no entry.
func bindRepo(t *testing.T) string {
	t.Helper()
	dir := promoteRepo(t)
	rules := strings.Replace(promoteRules, `"strength":"may","status":"proposed"`, `"strength":"may","status":"active"`, 1)
	if rules == promoteRules {
		t.Fatal("the fixture's may rule was not made active")
	}
	filestest.WriteFile(t, filepath.Join(dir, filepath.FromSlash(rulesFile)), []byte(rules))
	return dir
}

// handLine appends one well-formed line to dir's history.jsonl, as a person
// writes it who has no command to: the next number, the digest of the line
// before it as previous (the line's canonical form, keys in order and no
// space), and a plan digest that no command planned, so only a gate that
// reads the line's fields, never one that makes the plan again, takes it as
// one. before and after are the lifecycle fields as a status line holds them.
// handEntry is what handLine writes: the kind and entity of the line, the
// lifecycle fields before and after, the decision slug and the command text.
type handEntry struct {
	kind, entity      string
	before, after     map[string]string
	decision, command string
}

func handLine(t *testing.T, dir string, e handEntry) {
	t.Helper()
	kind, entity, before, after, decision, command := e.kind, e.entity, e.before, e.after, e.decision, e.command
	old := strings.TrimSpace(read2(dir, "history.jsonl"))
	line := map[string]any{
		"format": 3, "kind": kind, "entity": entity, "after": after,
		"who": "Test Person <test@example.test>", "when": "2026-12-01T09:00:00Z", "number": 1,
	}
	if before != nil {
		line["before"] = before
	}
	if decision != "" {
		line["decision"] = decision
	}
	if command != "" {
		line["command"] = command
	}
	if old != "" {
		rows := strings.Split(old, "\n")
		var last map[string]any
		dec := json.NewDecoder(strings.NewReader(rows[len(rows)-1]))
		dec.UseNumber()
		if err := dec.Decode(&last); err != nil {
			t.Fatalf("the last line of history.jsonl is not JSON: %v", err)
		}
		line["number"] = len(rows) + 1
		line["previous"] = canonDigest(t, last)
	}
	line["plan"] = "sha256:" + hex.EncodeToString(sumOf(kind+entity+decision+old))
	body, err := marshalLine(line)
	if err != nil {
		t.Fatal(err)
	}
	if old != "" {
		old += "\n"
	}
	write(t, dir, "history.jsonl", old+string(body)+"\n")
}

func read2(dir, name string) string {
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return ""
	}
	return string(b)
}

func sumOf(s string) []byte {
	h := sha256.Sum256([]byte(s))
	return h[:]
}

// marshalLine is v as one line of JSON, keys in order and no space.
func marshalLine(v any) ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSpace(b.Bytes()), nil
}

// canonDigest is the digest the next line names a line by: the SHA-256 of the
// line's RFC 8785 form, which for these lines (strings, whole numbers, flat
// maps) is the JSON of marshalLine.
func canonDigest(t *testing.T, line map[string]any) string {
	t.Helper()
	b, err := marshalLine(line)
	if err != nil {
		t.Fatal(err)
	}
	return "sha256:" + hex.EncodeToString(sumOf(string(b)))
}

// ruleStatus is the rule file with the status of rule id changed from old to
// new, and nothing else; it fails the test when the rule is not at old.
func ruleStatus(t *testing.T, dir, id, old, new string) {
	t.Helper()
	line := ruleLine(t, dir, id)
	was := `"status":"` + old + `"`
	if !strings.Contains(line, was) {
		t.Fatalf("%s is not %s in %s", id, old, rulesFile)
	}
	write(t, dir, rulesFile, strings.Replace(read(t, dir, rulesFile), line, strings.Replace(line, was, `"status":"`+new+`"`, 1), 1))
}

// ruleLine is the line of the rule file that is the rule id.
func ruleLine(t *testing.T, dir, id string) string {
	t.Helper()
	for line := range strings.Lines(read(t, dir, rulesFile)) {
		if strings.HasPrefix(line, `{"id":"`+id+`",`) {
			return line
		}
	}
	t.Fatalf("%s holds no rule %s", rulesFile, id)
	return ""
}

// handDecision adds a decision of the slug to decisions.jsonl, making the file
// when the rulebook has none.
func handDecision(t *testing.T, dir, slug string) {
	t.Helper()
	body := read2(dir, "decisions.jsonl")
	if strings.Contains(body, `"decision_id":"`+slug+`"`) {
		return
	}
	write(t, dir, "decisions.jsonl", body+fmt.Sprintf(`{"cited_bindings":[],"cited_rules":[],"cited_sources":[],"decided_on":"2026-12-01","decision_id":%q,"rejected":["wait"],"text":"Let it run a release.","title":"Keep %s","who":"Test Person <test@example.test>"}`+"\n", slug, slug))
}

// ruleIsMust is whether rule id of the rule file is a must.
func ruleIsMust(t *testing.T, dir, id string) bool {
	t.Helper()
	return strings.Contains(ruleLine(t, dir, id), `"strength":"must"`)
}

// handDecisionNew is what decision new wrote: the decision of the slug in
// decisions.jsonl and one history line of its own.
func handDecisionNew(t *testing.T, dir, slug string) {
	t.Helper()
	handDecision(t, dir, slug)
	handLine(t, dir, handEntry{kind: "new", entity: "decision:" + slug, after: map[string]string{"literal": "head"}, command: "gragas decision new --decision-slug " + slug})
}

// historyRepo is a rulebook repository whose history is the named file of
// testdata/history, or none: the rulebook itself is the same each time.
func historyRepo(t *testing.T, history string) string {
	t.Helper()
	dir := t.TempDir()
	copyTree(t, filepath.Join(moduleRoot(), "internal", "journeys", "testdata", "history", "rulebook"), dir)
	if history != "" {
		copyFile(t, filepath.Join(moduleRoot(), "internal", "journeys", "testdata", "history", history), filepath.Join(dir, "history.jsonl"))
	}
	return dir
}
