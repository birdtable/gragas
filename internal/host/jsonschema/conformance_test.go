package jsonschema_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"

	"github.com/birdtable/gragas/internal/ordered"
)

// A second implementation of the conformance suite: it reads the committed
// list of cases, the schemas and the fixture, with none of the program's own
// code but the one door to the YAML library, and agrees with every case. The
// base fixture's rule ids, read from its tables, are the list's and the
// fixture facts'. The schemas that hold a YAML document keep their valid cases
// beside core/format's tests, as the YAML form of a fixture.

const (
	casesFile    = "fixture/cases.json"
	fixtureFacts = "../../core/api/testdata/fixture_facts.json"
	yamlDir      = "../../core/format/testdata/yaml"
)

type suite struct {
	Rules struct {
		Of  string   `json:"of"`
		IDs []string `json:"ids"`
	} `json:"rules"`
	Cases []suiteCase `json:"cases"`
}

type suiteCase struct {
	Path   string `json:"path"`
	Schema string `json:"schema"`
	Expect string `json:"expect"`
	Field  string `json:"field"`
}

// second is one run of the suite over files, the folder of the assets.
type second struct {
	files    fs.FS
	compiled map[string]*jsonschema.Schema
}

// caseSchema compiles the schema at name, with those beside it to refer to.
func (s *second) caseSchema(name string) (*jsonschema.Schema, error) {
	if got := s.compiled[name]; got != nil {
		return got, nil
	}
	c := jsonschema.NewCompiler()
	beside, err := fs.Glob(s.files, path.Dir(name)+"/*.json")
	if err != nil {
		return nil, err
	}
	for _, p := range beside {
		data, err := fs.ReadFile(s.files, p)
		if err != nil {
			return nil, err
		}
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		if err := c.AddResource("file:///suite/"+p, doc); err != nil {
			return nil, err
		}
	}
	got, err := c.Compile("file:///suite/" + name)
	s.compiled[name] = got
	return got, err
}

var fencedBlock = regexp.MustCompile("(?ms)^```gragas\n(.*?)^```")

// documentsOf are the documents of the file at name: each line of JSON Lines,
// each fenced block of a guide, or the one YAML or JSON document.
func documentsOf(name string, data []byte) ([][]byte, error) {
	switch path.Ext(name) {
	case ".jsonl":
		return slices.Collect(bytes.SplitSeq(bytes.TrimSpace(data), []byte("\n"))), nil
	case ".md":
		var out [][]byte
		for _, m := range fencedBlock.FindAllSubmatch(data, -1) {
			out = append(out, m[1])
		}
		if len(out) == 0 {
			return nil, errors.New("the guide has no fenced block")
		}
		return out, nil
	}
	return [][]byte{data}, nil
}

func decoded(doc []byte) (any, error) {
	v, err := ordered.ParseYAML(doc)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(ordered.Plain(v))
	if err != nil {
		return nil, err
	}
	return jsonschema.UnmarshalJSON(bytes.NewReader(data))
}

// fieldName writes a place as the format's pages do: a[0].b.
func fieldName(at []string) string {
	var b strings.Builder
	for _, k := range at {
		if _, err := strconv.Atoi(k); err == nil {
			b.WriteString("[" + k + "]")
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('.')
		}
		b.WriteString(k)
	}
	return b.String()
}

// refusedFields are the fields the leaves of e refuse.
func refusedFields(e *jsonschema.ValidationError, out map[string]bool) {
	for _, c := range e.Causes {
		refusedFields(c, out)
	}
	if len(e.Causes) > 0 {
		return
	}
	var named []string
	switch k := e.ErrorKind.(type) {
	case *kind.Required:
		named = k.Missing
	case *kind.AdditionalProperties:
		named = k.Properties
	default:
		out[fieldName(e.InstanceLocation)] = true
		return
	}
	for _, n := range named {
		out[fieldName(append(slices.Clone(e.InstanceLocation), n))] = true
	}
}

// held holds the file at name to the schema and gives the fields refused.
func (s *second) held(name string, schema *jsonschema.Schema) ([]string, error) {
	data, err := fs.ReadFile(s.files, name)
	if err != nil {
		return nil, err
	}
	docs, err := documentsOf(name, data)
	if err != nil {
		return nil, err
	}
	refused := map[string]bool{}
	for _, doc := range docs {
		v, err := decoded(doc)
		if err != nil {
			return nil, err
		}
		if e, ok := errors.AsType[*jsonschema.ValidationError](schema.Validate(v)); ok {
			refusedFields(e, refused)
		}
	}
	return slices.Sorted(maps.Keys(refused)), nil
}

// ruleIDs are the ids of the lines of the base fixture's rule tables.
func (s *second) ruleIDs() ([]string, error) {
	all, err := s.filesOf("fixture/base")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, f := range all {
		if path.Base(path.Dir(f)) != "rules" || path.Ext(f) != ".jsonl" {
			continue
		}
		data, err := fs.ReadFile(s.files, f)
		if err != nil {
			return nil, err
		}
		for line := range bytes.SplitSeq(bytes.TrimSpace(data), []byte("\n")) {
			var rule struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal(line, &rule); err != nil {
				return nil, fmt.Errorf("%s: %w", f, err)
			}
			out = append(out, rule.ID)
		}
	}
	slices.Sort(out)
	return out, nil
}

// isTable reports a table of a fixture rulebook, or its guide. They have no
// schema; the program's own reader holds them.
func isTable(name string) bool {
	if !strings.HasPrefix(name, "fixture/base/") && !strings.HasPrefix(name, "fixture/other/") {
		return false
	}
	switch path.Base(name) {
	case "rulebook.json", "guide.md":
		return true
	case "history.jsonl":
		return false
	}
	return path.Ext(name) == ".jsonl"
}

// filesOf are the file of a case, or every file of its folder.
func (s *second) filesOf(name string) ([]string, error) {
	var out []string
	err := fs.WalkDir(s.files, name, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out = append(out, p)
		}
		return err
	})
	return out, err
}

// disagreements runs one case and says where the file and the case differ.
func (s *second) disagreements(c suiteCase) []string {
	schema, err := s.caseSchema(c.Schema)
	if err != nil {
		return []string{c.Path + ": " + err.Error()}
	}
	files, err := s.filesOf("fixture/" + c.Path)
	if err != nil {
		return []string{c.Path + ": " + err.Error()}
	}
	var want []string
	switch {
	case c.Expect == "refused" && c.Field != "":
		want = []string{c.Field}
	case c.Expect != "valid" || c.Field != "":
		return []string{c.Path + ": a case expects valid, or refused with a field"}
	}
	if len(files) == 0 {
		return []string{c.Path + ": the folder holds no file"}
	}
	var out []string
	for _, f := range files {
		got, err := s.held(f, schema)
		if err != nil {
			out = append(out, f+": "+err.Error())
		} else if !slices.Equal(got, want) {
			out = append(out, fmt.Sprintf("%s: refused fields %q, the case says %q", f, got, want))
		}
	}
	return out
}

// unlisted are the documents of the fixture that no case holds. Tables,
// examples, presets, test data and the files of other tools have no schema.
func (s *second) unlisted(cases []suiteCase) ([]string, error) {
	all, err := s.filesOf("fixture")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, f := range all {
		ext := path.Ext(f)
		if ext != ".yaml" && ext != ".jsonl" && ext != ".json" && ext != ".md" {
			continue
		}
		if f == casesFile || path.Base(f) == "README.md" || path.Base(f) == "REVIEW.md" ||
			path.Base(f) == ".golangci-baseline.json" || strings.Contains(f, "/pairs/") || strings.Contains(f, "/presets/") || isTable(f) {
			continue
		}
		if !slices.ContainsFunc(cases, func(c suiteCase) bool {
			name := "fixture/" + c.Path
			return f == name || strings.HasPrefix(f, name+"/")
		}) {
			out = append(out, f+": no case holds it")
		}
	}
	return out, nil
}

// referredOnly are the schemas of the format no file is held to alone, each
// with the reason.
func referredOnly() map[string]string {
	return map[string]string{
		"defs.schema.json": "shapes the other schemas use by name",
		"rule.schema.json": "a rule stands inside a rules file or a block, never alone",
	}
}

// uncased are the schemas of the format without a valid and a refused case.
func (s *second) uncased(cases []suiteCase) ([]string, error) {
	all, err := fs.Glob(s.files, "format/schema/v3/*.schema.json")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, schema := range all {
		if referredOnly()[path.Base(schema)] != "" {
			continue
		}
		for _, expect := range []string{"valid", "refused"} {
			if !slices.ContainsFunc(cases, func(c suiteCase) bool { return c.Schema == schema && c.Expect == expect }) {
				out = append(out, path.Base(schema)+": no "+expect+" case")
			}
		}
	}
	return out, nil
}

// runSuite is every way the fixture in files differs from the list and from
// the fixture facts' rule ids.
func runSuite(files fs.FS, golden []string) []string {
	data, err := fs.ReadFile(files, casesFile)
	if err != nil {
		return []string{err.Error()}
	}
	var list suite
	if err := json.Unmarshal(data, &list); err != nil {
		return []string{err.Error()}
	}
	s := &second{files: files, compiled: map[string]*jsonschema.Schema{}}
	var out []string
	for _, c := range list.Cases {
		out = append(out, s.disagreements(c)...)
	}
	loose, err := s.unlisted(list.Cases)
	if err != nil {
		return append(out, err.Error())
	}
	out = append(out, loose...)
	ids, err := s.ruleIDs()
	if err != nil {
		return append(out, err.Error())
	}
	for _, want := range [][]string{list.Rules.IDs, golden} {
		if !slices.Equal(ids, want) {
			out = append(out, fmt.Sprintf("the rules of %s are %q, not %q", list.Rules.Of, ids, want))
		}
	}
	return out
}

func goldenRules(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(fixtureFacts)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Rules []struct {
			ID string `json:"id"`
		} `json:"rules"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range doc.Rules {
		out = append(out, r.ID)
	}
	slices.Sort(out)
	return out
}

// patched is files with one file's text changed.
type patched struct {
	fs.FS
	name, from, to string
	t              *testing.T
}

func (p patched) Open(name string) (fs.File, error) {
	if name != p.name {
		return p.FS.Open(name)
	}
	data, err := fs.ReadFile(p.FS, name)
	if err != nil {
		return nil, err
	}
	text := strings.Replace(string(data), p.from, p.to, 1)
	if text == string(data) {
		p.t.Errorf("the plant found nothing to change in %s: %q", name, p.from)
	}
	return fstest.MapFS{"f": {Data: []byte(text)}}.Open("f")
}

func TestASecondImplementationAgreesWithEveryConformanceCase(t *testing.T) {
	t.Parallel()
	for _, p := range runSuite(os.DirFS(assetsDir), goldenRules(t)) {
		t.Error(p)
	}
}

// What \`contract fixture\` writes of the suite is these three folders (the
// command's journey holds that), so the second reader needs nothing else.
func TestTheSuitesFoldersAloneAreEnoughForASecondReader(t *testing.T) {
	t.Parallel()
	alone := fstest.MapFS{}
	for _, dir := range []string{"fixture", "format/schema", "project/schema"} {
		err := fs.WalkDir(os.DirFS(assetsDir), dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			data, err := fs.ReadFile(os.DirFS(assetsDir), p)
			alone[p] = &fstest.MapFile{Data: data}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range runSuite(alone, goldenRules(t)) {
		t.Error(p)
	}
}

func TestTheSecondImplementationFiresOnAPlantedBreach(t *testing.T) {
	t.Parallel()
	golden := goldenRules(t)
	tests := []struct {
		name, file, from, to, says string
	}{
		{"a valid file expected to be refused", casesFile, `"path": "base/history.jsonl", "schema": "format/schema/v3/history.schema.json", "expect": "valid"`, `"path": "base/history.jsonl", "schema": "format/schema/v3/history.schema.json", "expect": "refused", "field": "who"`, "base/history.jsonl: refused fields []"},
		{"a refusal with the wrong field", casesFile, `"field": "terms[0].colour"`, `"field": "terms[0].slug"`, `refused fields ["terms[0].colour"]`},
		{"a rule taken out", "fixture/base/language/web/rules/forms.jsonl", `"id":"web.forms.2"`, `"alias":"web.forms.2"`, "the rules of base are"},
		{"a document no case holds", casesFile, `"path": "other/history.jsonl"`, `"path": "base/history.jsonl"`, "other/history.jsonl: no case holds it"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := runSuite(patched{FS: os.DirFS(assetsDir), name: tc.file, from: tc.from, to: tc.to, t: t}, golden)
			if !slices.ContainsFunc(got, func(s string) bool { return strings.Contains(s, tc.says) }) {
				t.Errorf("said %q, want a problem saying %q", got, tc.says)
			}
		})
	}
}

// yamlSuite is the assets with the YAML form's fixture in the fixture's place.
// Its projects are read from the assets.
type yamlSuite struct{}

func (yamlSuite) Open(name string) (fs.File, error) {
	if rest, ok := strings.CutPrefix(name, "fixture/"); ok && !strings.HasPrefix(rest, "projects/") {
		return os.DirFS(yamlDir).Open(rest)
	}
	return os.DirFS(assetsDir).Open(name)
}

func casesOf(t *testing.T, files fs.FS) []suiteCase {
	t.Helper()
	data, err := fs.ReadFile(files, casesFile)
	if err != nil {
		t.Fatal(err)
	}
	var list suite
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatal(err)
	}
	return list.Cases
}

func TestASecondImplementationAgreesWithEveryCaseOfTheYAMLForm(t *testing.T) {
	t.Parallel()
	s := &second{files: yamlSuite{}, compiled: map[string]*jsonschema.Schema{}}
	cases := casesOf(t, s.files)
	if len(cases) == 0 {
		t.Fatal("the list holds no case")
	}
	for _, c := range cases {
		for _, p := range s.disagreements(c) {
			t.Error(p)
		}
	}
}

// The two lists together hold every schema of the format.
func TestEverySchemaHasAValidAndARefusedCase(t *testing.T) {
	t.Parallel()
	s := &second{files: os.DirFS(assetsDir)}
	cases := append(casesOf(t, os.DirFS(assetsDir)), casesOf(t, yamlSuite{})...)
	bare, err := s.uncased(cases)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range bare {
		t.Error(p)
	}
	without := slices.DeleteFunc(slices.Clone(cases), func(c suiteCase) bool {
		return c.Expect == "refused" && path.Base(c.Schema) == "checker.schema.json"
	})
	got, err := s.uncased(without)
	if want := []string{"checker.schema.json: no refused case"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("said %q (%v), want %q", got, err, want)
	}
}

// A committed tree holds no empty folder, so this one is planted in memory.
func TestACaseWhoseFolderHoldsNoFileSaysSo(t *testing.T) {
	t.Parallel()
	s := &second{
		files:    fstest.MapFS{"s/a.schema.json": {Data: []byte("{}")}, "fixture/empty": {Mode: fs.ModeDir}},
		compiled: map[string]*jsonschema.Schema{},
	}
	got := s.disagreements(suiteCase{Path: "empty", Schema: "s/a.schema.json", Expect: "valid"})
	if want := []string{"empty: the folder holds no file"}; !slices.Equal(got, want) {
		t.Errorf("said %q, want %q", got, want)
	}
}
