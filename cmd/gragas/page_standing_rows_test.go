package main

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/host/jsonschema"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// provenKey is the proof grid's key for the first rule's binding, the rule
// and the digest of the binding (core/proof's BindingText, which this package
// may not import).
const provenKey = "base.general.1#96325e01bdf45de08e663c5dbabe6d0f5050bf578b76d818a886ed719448ca45"

// TestARulebooksPageRowsSayWhatIsProvenAndBlocked: on a real store, a rule
// with a recorded pass reads enforced and a binding in an open conflict is
// marked blocked. Without the standing facts both read planned and unproven,
// with no error.
func TestARulebooksPageRowsSayWhatIsProvenAndBlocked(t *testing.T) {
	t.Parallel()
	cfg, dir, run, _ := tablesProject(t)
	for range 2 {
		if code, said := run("rule", "new", "--concern", "base.general", "--statement", "Say how.", "--strength", "must", "--apply"); code != 0 {
			t.Fatalf("rule new: exit %d\n%s", code, said)
		}
	}
	binding := func(rule, entry, value string) string {
		return `{"rule_id":"base.general.` + rule + `","n":1,"tool_id":"t","target":"source","entry":"` + entry +
			`","entry_value":` + value + `,"severity":"error","rung":3,"run_point":"commit"}` + "\n"
	}
	writeIn(t, dir, "tools.jsonl", `{"tool_id":"t","description":"d","hand_written_presets":false}`+"\n")
	// The second and the third give one entry two values: an open conflict.
	writeIn(t, dir, "bindings.jsonl", binding("1", "proven", "1")+binding("2", "clash", "1")+binding("3", "clash", "2"))

	rules := readIn(t, dir, "rules.jsonl")
	writeIn(t, dir, "rules.jsonl", strings.ReplaceAll(rules, `"status":"proposed"`, `"status":"active"`))

	w := testWorld(t, nil, cfg)
	root, err := w.Tree.(*hostfs.Tree).Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := coreapi.LoadBook(t.Context(), w, root)
	if err != nil || len(rep.Findings) != 0 {
		t.Fatalf("load: %v %v", err, rep.Findings)
	}
	var cell model.Cell
	for _, r := range rep.Book.Rules {
		if r.ID == "base.general.1" {
			cell = model.Cell{Binding: provenKey, ToolVersion: "1.0.0", Result: model.TruthPass, Rung: 3, Level: model.RunFixture}
		}
	}
	grid, err := contract.EncodeGrid(model.ProofGrid{Cells: []model.Cell{cell}})
	if err != nil {
		t.Fatal(err)
	}
	writeIn(t, dir, "proof/grid.json", string(grid))

	doc, err := coreapi.RulebookPageRows(t.Context(), w, root, jsonschema.Embedded(w.Assets, contractSchemas), "", "v1.2.3")
	if err != nil {
		t.Fatalf("the rows: %v", err)
	}
	for _, want := range []string{
		`"program":"v1.2.3"`,
		`"released":false`,
		`{"id":"base.general.1","standing":"enforced"`,
		`{"id":"base.general.2","mark":"blocked"}`,
		`{"id":"base.general.3","mark":"blocked"}`,
	} {
		if !strings.Contains(string(doc), want) {
			t.Errorf("the rows hold no %s:\n%s", want, doc)
		}
	}

	workingNames(t, w, root, dir)
	workingLogins(t, w, root, dir)
	// The same folder with its grid at the top is a release's folder.
	releaseHalf(t, w, root, dir, string(grid))
}

// releaseHalf holds a held release's rows: the same standing, the listed files
// on the page and no other, each held to its digest, and no name of the list in
// the rows or an error.
func releaseHalf(t *testing.T, w port.Ports, root model.Root, dir, grid string) {
	t.Helper()
	// the last name is spelled with a JSON escape
	const health = `{"numbers":[{"name":"held-by-the-release","of":"zorbquux"},{"name":"zorb\u0071uux"}]}`
	const checker = "format: 3\nname: kept\ntool: golangci-lint\npublisher: alex\ntests: testdata\nlicence: Apache-2.0\n# kept for zorbquux\n"
	const declared = "checkers/kept/checker.yaml"
	writeIn(t, dir, "rules.jsonl", strings.Replace(readIn(t, dir, "rules.jsonl"), "Say how.", "Ask zorbquux.", 1))
	writeIn(t, dir, declared, checker)
	// read before the release's own files, which a rulebook's folder holds none of
	rep, err := coreapi.LoadBook(t.Context(), w, root)
	if err != nil || len(rep.Findings) != 0 {
		t.Fatalf("load: %v %v", err, rep.Findings)
	}
	writeIn(t, dir, "proof.json", grid)
	writeIn(t, dir, "health.json", health)
	list := filepath.Join(t.TempDir(), "names")
	if err := os.WriteFile(list, []byte("zorbquux\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	listed := digestsOf(t, dir)
	ask := coreapi.ProjectAsk{NamesFile: list, Engine: "v1.2.3",
		Releases: coreapi.Releases{Contracts: jsonschema.Embedded(w.Assets, contractSchemas)}}
	rows := func(without ...string) (string, error) {
		given := maps.Clone(listed)
		for _, at := range without {
			delete(given, at)
		}
		out, err := coreapi.ReleasePageRows(t.Context(), w, root, given, rep.Book, ask)
		return string(out), err
	}

	released, err := rows()
	if err != nil {
		t.Fatalf("the release's rows: %v", err)
	}
	for _, want := range []string{
		`"released":true`,
		`{"id":"base.general.1","standing":"enforced"`,
		`{"id":"base.general.2","mark":"blocked"}`,
		`held-by-the-release`,
		declared,
		provenKey,
	} {
		if !strings.Contains(released, want) {
			t.Errorf("the release's rows hold no %s:\n%s", want, released)
		}
	}
	// A listed name in a rule's prose, a checker file and the health numbers.
	if strings.Contains(released, "zorbquux") {
		t.Errorf("a listed name is in the rows:\n%s", released)
	}

	// A file the list does not name was put there after the release was held:
	// it refuses the page, by its name.
	for _, at := range []string{"health.json", declared} {
		if out, err := rows(at); err == nil || out != "" || !strings.Contains(err.Error(), at) || strings.Contains(err.Error(), "zorbquux") {
			t.Errorf("an unlisted %s: %q, %v; want it refused by name", at, out, err)
		}
	}
	if out, err := rows("proof.json"); err == nil || out != "" || !strings.Contains(err.Error(), "proof.json") {
		t.Errorf("an unlisted grid: %q, %v; want it refused by name", out, err)
	}
	// A table the list does not name would be loaded with the others.
	if out, err := rows(ruleRows); err == nil || out != "" || !strings.Contains(err.Error(), ruleRows) {
		t.Errorf("an unlisted table: %q, %v; want it refused by name", out, err)
	}
	for _, at := range []string{"proof.json", "health.json", ruleRows} {
		was := readIn(t, dir, at)
		writeIn(t, dir, at, was+"\n")
		if out, err := rows(); err == nil || out != "" || !strings.Contains(err.Error(), at) || strings.Contains(err.Error(), "zorbquux") {
			t.Errorf("%s changed since the list: %q, %v; want it refused by name", at, out, err)
		}
		writeIn(t, dir, at, was)
	}
}

// digestsOf is the digest list of every file below dir, as a release's is.
func digestsOf(t *testing.T, dir string) map[string]string {
	t.Helper()
	listed := map[string]string{}
	err := fs.WalkDir(os.DirFS(dir), ".", func(at string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && at != "." && strings.HasPrefix(at, "."):
			return fs.SkipDir
		case !d.IsDir():
			listed[at] = strings.TrimPrefix(coreapi.RenderingDigest([]byte(readIn(t, dir, at))), "sha256:")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return listed
}

// workingLogins holds the page's rows to a login in an address: with a list and
// with none it is not in them, and an ssh user with no password stands.
//
// Risk: a password in a rule's words is published on a page.
func workingLogins(t *testing.T, w port.Ports, root model.Root, dir string) {
	t.Helper()
	list := filepath.Join(t.TempDir(), "names")
	if err := os.WriteFile(list, []byte("zorbquux\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	was := readIn(t, dir, "rules.jsonl")
	text := strings.Replace(was, "Say how.", "See https://someone:kumquat@host.example/r and ssh://git@host.example/r now.", 1)
	if was == text {
		t.Fatal("the plant changes nothing")
	}
	writeIn(t, dir, "rules.jsonl", text)
	defer writeIn(t, dir, "rules.jsonl", was)
	for _, names := range []string{"", list} {
		out, err := coreapi.RulebookPageRows(t.Context(), w, root, jsonschema.Embedded(w.Assets, contractSchemas), names, "v1.2.3")
		if err != nil {
			t.Errorf("list %q: %v", names, err)
			continue
		}
		if doc := string(out); strings.Contains(doc, "kumquat") || !strings.Contains(doc, "See (not shown: it may hold a login) and ssh://git@host.example/r now.") {
			t.Errorf("list %q: the rows hold a login, or not the rest of the words:\n%s", names, doc)
		}
	}
}

// workingNames holds the working rulebook to the list: a listed name in a
// rule's prose or a checker file ends with no page, and no error says it.
func workingNames(t *testing.T, w port.Ports, root model.Root, dir string) {
	t.Helper()
	list := filepath.Join(t.TempDir(), "names")
	if err := os.WriteFile(list, []byte("zorbquux\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	const declared = "checkers/kept/checker.yaml"
	const checker = "format: 3\nname: kept\ntool: golangci-lint\npublisher: alex\ntests: testdata\nlicence: Apache-2.0\n"
	writeIn(t, dir, declared, checker)
	writeIn(t, dir, "checkers/kept/testdata/case.txt", "one case\n")
	writeIn(t, dir, "checkers.jsonl", `{"name":"kept","tool":"golangci-lint","publisher":"alex","licence":"Apache-2.0","tests":"testdata"}`+"\n")
	rows := func() (string, error) {
		out, err := coreapi.RulebookPageRows(t.Context(), w, root, jsonschema.Embedded(w.Assets, contractSchemas), list, "v1.2.3")
		return string(out), err
	}
	if _, err := rows(); err != nil {
		t.Fatalf("the rows with no name planted: %v", err)
	}
	for at, text := range map[string]string{
		"rules.jsonl": strings.Replace(readIn(t, dir, "rules.jsonl"), "Say how.", "Ask zorbquux.", 1),
		declared:      checker + "# kept for zorbquux\n",
	} {
		was := readIn(t, dir, at)
		if was == text {
			t.Fatalf("the plant changes nothing in %s", at)
		}
		writeIn(t, dir, at, text)
		if out, err := rows(); err == nil || out != "" || strings.Contains(err.Error(), "zorbquux") {
			t.Errorf("a listed name in %s: %q, %v; want no page and no name", at, out, err)
		}
		writeIn(t, dir, at, was)
	}
}
