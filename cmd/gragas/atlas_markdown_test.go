package main

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/host/jsonschema"
	"github.com/birdtable/gragas/internal/model"
)

// markdownView is a view of the atlas with the cell that says which pages the
// docs command writes for it.
type markdownView struct {
	View  string `json:"view"`
	Shows []struct {
		ID    string `json:"id"`
		Waits string `json:"waits"`
	} `json:"shows"`
	Markdown markdownCell `json:"markdown"`
}

type markdownCell struct {
	Pages []string          `json:"pages"`
	Cant  map[string]string `json:"cant"`
	None  string            `json:"none"`
}

// markdownSays is what one page says of a line a view shows.
type markdownSays struct {
	view, show, page string
	says, never      []string
}

// markdownChecks are the lines each page is held to.
func markdownChecks() []markdownSays {
	return []markdownSays{
		{"rules", "filters", "tags/owner~platform.md", []string{"](../rules/go.errors.1.md)"}, []string{"go.errors.3"}},
		{"rules", "no-rules", "tags/owner~docs.md", []string{"No rule in force is filed under this tag."}, nil},
		{"rules", "no-rules", "nav.md", []string{"](handbook/"}, nil},
		{"rules", "marks", "tags/owner~web.md", []string{"](../rules/go.errors.3.md)", "planned", "trial"}, nil},
		{"rule", "anatomy", "rules/go.errors.1.md", []string{"Wrap an error with its cause.", "Strength: must", "Status: active", "Owner: owner:platform", "A wrapped error still answers errors.Is for its cause.", `return fmt.Errorf("open the file: %w", err)`}, nil},
		{"rule", "bindings", "rules/go.errors.1.md", []string{"Enforced by: review"}, []string{"Is the cause kept?"}},
		{"rule", "bindings", "rules/go.errors.1.md", nil, []string{"wrapcheck-cause", "Rung", "rung", "deploy", "Wrap it where it returns."}},
		{"rule", "history", "rules/go.errors.1.md", nil, []string{"release-steward", "2026-01-03", "promote"}},
		{"rule", "relations", "rules/go.errors.2.md", []string{"Replaced by [go.errors.1](go.errors.1.md)"}, nil},
		{"rule", "marks", "rules/go.errors.3.md", []string{"planned", "trial"}, nil},
		{"relations", "any-entity", "decisions/wrap-errors.md", []string{"](../rules/go.errors.1.md)", "](../sources/wrapping.md)"}, nil},
		{"relations", "any-entity", "sources/wrapping.md", []string{"](../rules/go.errors.1.md)"}, nil},
		{"terms", "definition", "terms/cause.md", []string{"The error an error came from."}, nil},
		{"terms", "literal", "terms/cause.md", []string{"Literal: errors.Unwrap"}, nil},
	}
}

// markdownOthers are the files an export writes that are no view's page.
func markdownOthers() []string {
	return []string{
		"rendering-manifest.json", // what was written
		"rows.json",               // every rule's fields, for a host
		"nav.md",                  // the list of the pages
		"guides.md",               // the list of the guides
		"guides/*.md",             // a rulebook's own guides
		"blocks/*.md",             // the rule blocks of a guide
		"handbook/*.md",           // the program's book, no rulebook's
	}
}

// markdownFaults is each way the cells and the written files disagree.
func markdownFaults(views []markdownView, written map[string]string, checks []markdownSays) []string {
	var out []string
	fault := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }
	named := markdownOthers()
	shows := map[string]bool{}
	for _, v := range views {
		cell := v.Markdown
		if (len(cell.Pages) == 0) == (cell.None == "") {
			fault("%s: its cell names pages or says it has none, one of the two", v.View)
		}
		named = append(named, cell.Pages...)
		for _, pattern := range cell.Pages {
			if !slices.ContainsFunc(slices.Collect(maps.Keys(written)), func(p string) bool { return matched(pattern, p) }) {
				fault("%s: names %s, which the command does not write", v.View, pattern)
			}
		}
		if cell.None != "" {
			for p := range written {
				if first, _, _ := strings.Cut(p, "/"); strings.TrimSuffix(first, ".md") == v.View {
					fault("%s: said to have no page, and %s is written", v.View, p)
				}
			}
		}
		for _, line := range v.Shows {
			shows[v.View+" "+line.ID] = true
			held := slices.ContainsFunc(checks, func(c markdownSays) bool { return c.view == v.View && c.show == line.ID })
			if len(cell.Pages) > 0 && line.Waits == "" && !held && cell.Cant[line.ID] == "" {
				fault("%s: %s is neither held on a page nor said to be one it can't show", v.View, line.ID)
			}
		}
		for id := range cell.Cant {
			if !shows[v.View+" "+id] {
				fault("%s: can't %s, which it does not show", v.View, id)
			}
		}
	}
	for _, c := range checks {
		i := slices.IndexFunc(views, func(v markdownView) bool { return v.View == c.view })
		if !shows[c.view+" "+c.show] || !slices.ContainsFunc(views[max(i, 0)].Markdown.Pages, func(p string) bool { return matched(p, c.page) }) {
			fault("%s: %s is held on %s, which the atlas does not name for it", c.view, c.show, c.page)
			continue
		}
		for _, want := range c.says {
			if !strings.Contains(written[c.page], want) {
				fault("%s: %s does not say %q of %s:\n%s", c.view, c.page, want, c.show, written[c.page])
			}
		}
		for _, lacks := range c.never {
			if strings.Contains(written[c.page], lacks) {
				fault("%s: %s says %q of %s, so its cell is out of date", c.view, c.page, lacks, c.show)
			}
		}
	}
	for _, p := range slices.Sorted(maps.Keys(written)) {
		if !slices.ContainsFunc(named, func(pattern string) bool { return matched(pattern, p) }) {
			fault("%s is written, and no view and no exception names it", p)
		}
	}
	return out
}

// matched says whether name is pattern, where one "*" stands for part of a name.
func matched(pattern, name string) bool {
	before, after, star := strings.Cut(pattern, "*")
	if !star {
		return pattern == name
	}
	rest, ok := strings.CutPrefix(name, before)
	part, end := strings.CutSuffix(rest, after)
	return ok && end && !strings.Contains(part, "/")
}

// markdownPages are the files `gragas docs` writes of the fixture's tables,
// with a decision, a term, a review binding and a rule on trial beside them.
func markdownPages(t *testing.T) map[string]string {
	t.Helper()
	cfg, dir, run, _ := tablesProject(t)
	old, err := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range old {
		if err := os.Remove(f); err != nil {
			t.Fatal(err)
		}
	}
	more := map[string]string{
		"rules.jsonl": `{"rule_id":"go.errors.3","statement":"Name the failed step.","strength":"must","status":"trial","origin":"authored"}`,
		"tags.jsonl": `{"tag_id":"owner:web","dimension_id":"owner","description":"The web team."}` + "\n" +
			`{"tag_id":"owner:docs","dimension_id":"owner","description":"The docs team."}`,
		"rule_tags.jsonl": `{"rule_id":"go.errors.3","tag_id":"owner:web"}`,
		"decisions.jsonl": `{"decision_id":"wrap-errors","title":"Wrap errors","text":"A cause is kept.","who":"maintainers","decided_on":"2026-01-02","cited_sources":["wrapping"],"cited_rules":["go.errors.1"],"cited_bindings":[],"rejected":[]}`,
		"terms.jsonl":     `{"term_id":"cause","definition":"The error an error came from.","literal":"errors.Unwrap","status":"active"}`,
		"tools.jsonl": `{"tool_id":"review","description":"A person reviews the change.","hand_written_presets":false}` + "\n" +
			`{"tool_id":"vet","description":"The compiler's own checks.","hand_written_presets":false}`,
		"example_pairs.jsonl": `{"rule_id":"go.errors.1","number":1,"target":"source"}`,
		"bindings.jsonl": `{"rule_id":"go.errors.1","n":1,"tool_id":"review","target":"source","entry":"Is the cause kept?","severity":"warning","rung":6,"run_point":"review","pair":1}` + "\n" +
			`{"rule_id":"go.errors.1","n":2,"tool_id":"vet","target":"source","entry":"wrapcheck-cause","severity":"error","rung":3,"run_point":"deploy","remedy":"Wrap it where it returns."}`,
		"history.jsonl": `{"format":3,"number":1,"kind":"promote","entity":"rule:go.errors.1","who":"release-steward","when":"2026-01-03T04:05:06Z","plan":"sha256:` + strings.Repeat("0", 64) + `"}`,
	}
	fixture, err := filepath.Glob(filepath.Join("testdata", "docs-export", "*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range fixture {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		name := filepath.Base(f)
		if row, ok := more[name]; ok {
			data = append(data, row+"\n"...)
			delete(more, name)
		}
		writeIn(t, dir, name, string(data))
	}
	for name, row := range more {
		writeIn(t, dir, name, row+"\n")
	}
	if err := os.CopyFS(filepath.Join(dir, "pairs"), os.DirFS(filepath.Join("testdata", "docs-export", "pairs"))); err != nil {
		t.Fatal(err)
	}
	// the rows above are written by hand: this puts each in its canonical form
	if code, said := run("validate", "--apply"); code != 0 {
		t.Fatalf("validate: exit %d\n%s", code, said)
	}
	w := worldOver(&hostfs.Tree{Mounts: cfg.Mounts}, nil, cfg)
	t.Cleanup(func() {
		if err := w.Store.(io.Closer).Close(); err != nil {
			t.Errorf("close the store: %v", err)
		}
	})
	root, err := w.Tree.(*hostfs.Tree).Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "pages")
	got, err := coreapi.DocsExport(t.Context(), w, model.DocsRequest{Profile: "markdown", Out: filepath.ToSlash(out), Here: root, Engine: "v1.2.3", Run: "r" + strings.ToLower(rand.Text())},
		coreapi.Releases{}, jsonschema.Embedded(w.Assets, contractSchemas), func([]string) (string, error) { return "", nil })
	if err != nil || got.Word != model.Done && got.Word != model.Findings {
		t.Fatalf("docs: %v %+v", err, got)
	}
	written := map[string]string{}
	err = fs.WalkDir(os.DirFS(out), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		written[p] = outFile(t, out, p)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return written
}

// TestTheAtlasNamesTheDocsPagesOfEachView: risk: the atlas names a page the
// docs command does not write, or says of a page what it does not say.
func TestTheAtlasNamesTheDocsPagesOfEachView(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("..", "..", "explorer", "conformance", "atlas.json"))
	if err != nil {
		t.Fatal(err)
	}
	read := func() []markdownView {
		var atlas struct {
			Views []markdownView `json:"views"`
		}
		if err := json.Unmarshal(data, &atlas); err != nil {
			t.Fatal(err)
		}
		return atlas.Views
	}
	written := markdownPages(t)
	for _, fault := range markdownFaults(read(), written, markdownChecks()) {
		t.Error(fault)
	}
	// the faults it has to find, each planted in the atlas or in what is written
	for name, c := range map[string]struct {
		plant func(views []markdownView, written map[string]string)
		want  string
	}{
		"a page not written":                 {func(v []markdownView, _ map[string]string) { v[0].Markdown.Pages = []string{"parts/*.md"} }, "which the command does not write"},
		"a view with no cell":                {func(v []markdownView, _ map[string]string) { v[0].Markdown = markdownCell{} }, "one of the two"},
		"a page of no view":                  {func(_ []markdownView, w map[string]string) { w["extra/x.md"] = "" }, "no view and no exception names it"},
		"a page of a view said to have none": {func(_ []markdownView, w map[string]string) { w["changelog.md"] = "" }, "said to have no page"},
		"a line left unsaid":                 {func(v []markdownView, _ map[string]string) { v[0].Markdown.Cant = nil }, "neither held on a page"},
		"a page that gains a line":           {func(_ []markdownView, w map[string]string) { w["rules/go.errors.1.md"] += "Rung: 3" }, "its cell is out of date"},
		"a page that says less":              {func(_ []markdownView, w map[string]string) { w["terms/cause.md"] = "" }, "does not say"},
	} {
		views, copied := read(), maps.Clone(written)
		c.plant(views, copied)
		if got := markdownFaults(views, copied, markdownChecks()); !slices.ContainsFunc(got, func(f string) bool { return strings.Contains(f, c.want) }) {
			t.Errorf("%s: not found, faults %v", name, got)
		}
	}
}
