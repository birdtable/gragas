package journeys

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-files/treesum"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// ruleEnv is the isolated environment of a rule command: fresh state folders
// and the account's git identity the history line names.
func ruleEnv(t *testing.T) map[string]string {
	t.Helper()
	env, _ := folders(t)
	git := journeyGit(t)
	home := filestest.Private(t)
	settings := filepath.Join(home, "settings.yaml")
	files := map[string]string{
		filepath.Join(home, ".gitconfig"): "[user]\n\tname = Test Person\n\temail = test@example.test\n",
		settings:                          "version: 1\nprograms: {git: " + git + "}\n",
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

func why() []string {
	return []string{"--decision-title", "It no longer holds", "--decision-text", "The rule says what the code stopped doing."}
}

func with(args []string, more ...string) []string {
	return append(append([]string{}, args...), more...)
}

func hist(t *testing.T, dir string) int {
	t.Helper()
	b := strings.TrimSpace(read(t, dir, "history.jsonl"))
	if b == "" {
		return 0
	}
	return strings.Count(b, "\n") + 1
}

// fixtureParentPin is where fixture-base's rulebook.yaml says its parent,
// fixture-parent 0.9.0, is fetched from and the content hash it is held to:
// a host no journey reaches. A journey that fetches the parent points the
// pin at a release on this machine (localParent).
const fixtureParentPin = "  source: https://example.com/fixture-parent.git\n  content_hash: t2:ab78351089603a19341bd2b875a5f7348d516b1d60335727c5e54c1e62131640\n"

// overlayRepo is fixture-base, an overlay of fixture-parent 0.9.0 that
// excludes std.errors.2 and has lifted its exclusion of std.errors.3.
func overlayRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	copyTree(t, filepath.Join(moduleRoot(), "internal/host/assets/fixture/base"), dir)
	return dir
}

// parentBundle is the parent stand-in, the bundle of fixture-parent 0.9.0.
func parentBundle(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(moduleRoot(), "internal/core/api/testdata/parent/bundle.json"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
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
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	skip := func(rel string) bool { return rel == ".git" || strings.HasPrefix(rel, ".git/") }
	sum, _, err := treesum.Sum(root, ".", treesum.Caps{Entries: 20_000, Bytes: 256 << 20, Skip: skip})
	if err != nil {
		t.Fatal(err)
	}
	return sum
}

// parentRepo is a bare repository on this machine whose tag v0.9.0 holds a
// release of fixture-parent as its publisher keeps one: bundle as
// bundle.json at the root of the tree, the tag annotated with the release's
// name, version and fingerprint. It answers the bare repository's path as a
// pin's source spells it, and the fingerprint, the content hash the publisher
// gives. The journeys reach gragas only as its binary, so the fingerprint is
// the tree sum of the files, worked out here by the package that links it.
func parentRepo(t *testing.T, env map[string]string, bundle string) (source, hash string) {
	t.Helper()
	hash = fingerprintOf(t, map[string]string{"bundle.json": bundle})
	work := t.TempDir()
	write(t, work, "bundle.json", bundle)
	gitIn(t, work, env, "init", "-q")
	configtest.QuietRepo(t, work)
	// the bytes committed are the bytes hashed, whatever core.autocrlf the
	// machine's git has
	gitIn(t, work, env, "-c", "core.autocrlf=false", "add", "-A")
	gitIn(t, work, env, "-c", "core.autocrlf=false", "commit", "-q", "-m", "release")
	gitIn(t, work, env, "tag", "-a", "-m", "release fixture-parent 0.9.0\n\nfingerprint: "+hash, "v0.9.0")
	bare := filepath.Join(t.TempDir(), "parent.git")
	gitIn(t, work, env, "clone", "-q", "--bare", work, bare)
	configtest.QuietRepo(t, bare)
	return filepath.ToSlash(bare), hash
}

// pinParent points the extends of the overlay in dir at source, held to
// hash.
func pinParent(t *testing.T, dir, source, hash string) {
	t.Helper()
	id := read(t, dir, "rulebook.yaml")
	if !strings.Contains(id, fixtureParentPin) {
		t.Fatalf("rulebook.yaml does not pin the parent as fixture-base does:\n%s", id)
	}
	write(t, dir, "rulebook.yaml", strings.Replace(id, fixtureParentPin, "  source: "+source+"\n  content_hash: "+hash+"\n", 1))
}

// localParent points the overlay in dir at a release of the parent stand-in
// on this machine, held to its content hash, and answers its source. The
// releases cache holds nothing of it yet. A journey that fetches keeps env's
// folders short (shortFolders).
func localParent(t *testing.T, dir string, env map[string]string) string {
	t.Helper()
	source, hash := parentRepo(t, env, parentBundle(t))
	pinParent(t, dir, source, hash)
	return source
}

// fetchParent fetches the parent localParent pinned, as a person does, by
// fetch --apply, so the release is in the cache.
func fetchParent(t *testing.T, dir string, env map[string]string) {
	t.Helper()
	r := run(t, dir, env, "fetch", "--apply")
	if r.code != 0 || !cachedParent(t, env) {
		t.Fatalf("fetch --apply did not keep the parent: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
}

// squeezed is s with no white space at all, so a check reads a message
// whatever the width wrapped it at, a path longer than a line cut in two
// among it.
func squeezed(s string) string { return strings.Join(strings.Fields(s), "") }

// says fails the journey unless r said want, wherever its lines broke.
func says(t *testing.T, what string, r result, want string) {
	t.Helper()
	if !strings.Contains(squeezed(r.stdout+r.stderr), squeezed(want)) {
		t.Fatalf("%s: lacks %q\n%s%s", what, want, r.stdout, r.stderr)
	}
}

// cachedParent says whether the releases cache holds a release's bundle:
// a folder a fetch kept.
func cachedParent(t *testing.T, env map[string]string) bool {
	t.Helper()
	found := false
	err := filepath.WalkDir(filepath.Join(appFolders(t, env).Cache, "releases"), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && d.Name() == "bundle.json" {
			found = true
		}
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return found
}

// lastEnding is the closing word the run log holds for the last run.
func lastEnding(t *testing.T, env map[string]string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(appFolders(t, env).State, "runs.jsonl"))
	if err != nil {
		t.Fatalf("no run record: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	// go-run's runlog calls the closing word outcome.
	var r struct {
		Ending string `json:"outcome"`
	}
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &r); err != nil {
		t.Fatal(err)
	}
	return r.Ending
}

// flat is s with every run of spaces and line breaks one space, so a check
// reads a message whatever the width wrapped it at.
func flat(s string) string { return strings.Join(strings.Fields(s), " ") }

const promoteRules = `format: 3
part: go
concern: errors
rules:
  - id: go.errors.1
    statement: Wrap an error.
    strength: must
    status: proposed
    origin: authored
    sources:
      - ref: effective-go
        backs: rule
    pairs:
      - number: 1
        target: source
  - id: go.errors.2
    statement: Log an error once.
    strength: may
    status: proposed
    origin: authored
    sources:
      - ref: effective-go
        backs: rule
  - id: go.errors.3
    statement: Return an error.
    strength: must
    status: proposed
    origin: authored
    sources:
      - ref: effective-go
        backs: rule
`

const promoteSources = "format: 3\nsources:\n  - slug: effective-go\n    kind: guide\n    title: Effective Go\n    locator: https://go.dev/doc/effective_go\n"

// promoteRepo is the history rulebook with three proposed rules of its own: a
// must with its source and pair, a may with its source, and a must with no pair.
func promoteRepo(t *testing.T) string {
	t.Helper()
	dir := historyRepo(t, "")
	for name, body := range map[string]string{"language/go/rules/errors.yaml": promoteRules, "sources.yaml": promoteSources} {
		filestest.WriteFile(t, filepath.Join(dir, name), []byte(body))
	}
	return dir
}

func decide() []string {
	return []string{"--decision-title", "Try it", "--decision-text", "Let it run a release."}
}

func newArgs() []string {
	return []string{"rule", "new", "--concern", "go.errors", "--statement", "Return errors, do not panic.",
		"--strength", "must", "--own", "--decision-title", "Errors are returned", "--decision-text", "Panics hide failures from the caller."}
}

// bindRepo is the promote book with go.errors.2 active, since a proposed rule
// is in no preset and a binding of it moves no entry.
func bindRepo(t *testing.T) string {
	t.Helper()
	dir := promoteRepo(t)
	rules := strings.Replace(promoteRules, "    strength: may\n    status: proposed\n", "    strength: may\n    status: active\n", 1)
	if rules == promoteRules {
		t.Fatal("the fixture's may rule was not made active")
	}
	filestest.WriteFile(t, filepath.Join(dir, "language", "go", "rules", "errors.yaml"), []byte(rules))
	return dir
}

// handLine appends one well-formed line to dir's history.jsonl, as a person
// writes it who has no command to: the next number, the digest of the line
// before it as previous (the line's canonical form, keys in order and no
// space), and a plan digest that no command planned, so only a gate that
// reads the line's fields, never one that makes the plan again, takes it as
// one. before and after are the lifecycle fields as a status line holds them.
func handLine(t *testing.T, dir, kind, entity string, before map[string]string, after map[string]string, decision, command string) {
	t.Helper()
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

// ruleStatus is errors.yaml with the status of rule id changed from old to
// new, and nothing else; it fails the test when the rule is not at old.
func ruleStatus(t *testing.T, dir, id, old, new string) {
	t.Helper()
	const name = "language/go/rules/errors.yaml"
	s := read(t, dir, name)
	at := strings.Index(s, "  - id: "+id+"\n")
	if at < 0 {
		t.Fatalf("%s holds no rule %s", name, id)
	}
	rest := s[at:]
	i := strings.Index(rest, "    status: "+old+"\n")
	if next := strings.Index(rest[1:], "  - id: "); i < 0 || (next >= 0 && i > next) {
		t.Fatalf("%s is not %s in %s", id, old, name)
	}
	write(t, dir, name, s[:at]+rest[:i]+"    status: "+new+"\n"+rest[i+len("    status: "+old+"\n"):])
}

// handDecision adds a decision of the slug to decisions.yaml, making the file
// when the rulebook has none.
func handDecision(t *testing.T, dir, slug string) {
	t.Helper()
	body := read2(dir, "decisions.yaml")
	if body == "" {
		body = "format: 3\ndecisions:\n"
	}
	if strings.Contains(body, "slug: "+slug+"\n") {
		return
	}
	write(t, dir, "decisions.yaml", body+"  - slug: "+slug+"\n    title: Keep "+slug+"\n    text: Let it run a release.\n    rejected: [wait]\n    who: Test Person <test@example.test>\n    date: \"2026-12-01\"\n")
}

// ruleIsMust is whether rule id of errors.yaml is a must.
func ruleIsMust(t *testing.T, dir, id string) bool {
	t.Helper()
	s := read(t, dir, "language/go/rules/errors.yaml")
	at := strings.Index(s, "  - id: "+id+"\n")
	if at < 0 {
		t.Fatalf("errors.yaml holds no rule %s", id)
	}
	rest := s[at+1:]
	if next := strings.Index(rest, "  - id: "); next >= 0 {
		rest = rest[:next]
	}
	return strings.Contains(rest, "    strength: must\n")
}

// handDecisionNew is what decision new wrote: the decision of the slug in
// decisions.yaml and one history line of its own.
func handDecisionNew(t *testing.T, dir, slug string) {
	t.Helper()
	handDecision(t, dir, slug)
	handLine(t, dir, "new", "decision:"+slug, nil, map[string]string{"literal": "head"}, "", "gragas decision new --decision-slug "+slug)
}

// historyRepo is a rulebook repository whose history is the named file of
// testdata/history, or none: the rulebook itself is the same each time.
func historyRepo(t *testing.T, history string) string {
	t.Helper()
	dir := t.TempDir()
	copyTree(t, filepath.Join(moduleRoot(), "internal/journeys/testdata/history/rulebook"), dir)
	if history != "" {
		copyFile(t, filepath.Join(moduleRoot(), "internal/journeys/testdata/history", history), filepath.Join(dir, "history.jsonl"))
	}
	return dir
}
