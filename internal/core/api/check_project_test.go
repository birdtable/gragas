package coreapi_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// rule is one rule of the fixture book with a rung 0 binding of tool, key.
func rule(id, status, tool, key string) model.Rule {
	r := model.Rule{ID: model.RuleID(id), Statement: "Hold " + key + ".", Strength: model.Must, Status: model.Status(status), Origin: model.Authored,
		Bindings: []model.Binding{{Tool: tool, Target: "config", Key: key, Severity: "error", Rung: 0, RunPoint: "push"}}}
	if status == "retired" {
		r.ReplacedBy = "go.errors.1"
	}
	if status != "proposed" {
		r.Sources = []model.Citation{{Ref: "effective-go", Backs: model.BacksStatement}}
	}
	return r
}

func goRules(rules ...model.Rule) []model.Rule { return rules }

// changed is r with edit made to it, its bindings its own.
func changed(r model.Rule, edit func(*model.Rule)) model.Rule {
	r.Bindings = slices.Clone(r.Bindings)
	edit(&r)
	return r
}

// off is r with its binding switched off.
func off(r model.Rule) model.Rule {
	return changed(r, func(r *model.Rule) { r.Bindings[0].Severity, r.Bindings[0].Reason = "off", "not here" })
}

// errorsFile is the table file of the go part's errors rules.
const errorsFile = "language/go/rules/errors.jsonl"

// withRules is files with the book of rules in place of the one it held; the
// identity it held stays.
func withRules(files map[string]string, rules []model.Rule, edit ...func(*model.Book)) map[string]string {
	identity, held := files[format.RulebookFile]
	maps.Copy(files, projBook(rules, edit...))
	if held {
		files[format.RulebookFile] = identity
	}
	return files
}

// projBook is the fixture book of rules, changed by edit, as its table files.
func projBook(rules []model.Rule, edit ...func(*model.Book)) map[string]string {
	return tableBook("", append([]func(*model.Book){func(b *model.Book) {
		b.Structure = model.Structure{Layers: []model.Layer{{Slug: "language", Name: "Language", Parts: []model.Part{
			{Slug: "go", Name: "Go", Concerns: []model.Concern{{Slug: "errors", Name: "Errors"}}},
			{Slug: "ts", Name: "TypeScript", Concerns: []model.Concern{{Slug: "style", Name: "Style"}}},
		}}}}
		b.Sources = []model.Source{{Slug: "effective-go", Kind: "guide", Title: "Effective Go",
			Locator: "https://go.dev/doc/effective_go", Attribution: "The Go authors", Verified: "2026-11-01"}}
		b.Rules = rules
	}}, edit...)...)
}

type projWorld struct {
	*porttest.World
	book, root model.Root
}

// projectOf seeds a book with the go rules and the project with files, and
// answers the loaded project that pins the parts.
func projectOf(t *testing.T, rules []model.Rule, files map[string]string, parts ...string) (projWorld, project.Loaded) {
	t.Helper()
	w := tableWorld(t)
	book := w.Seed("book", projBook(rules))
	root := w.Seed("proj", files)
	return projWorld{w, book, root}, project.Loaded{Root: root, Rulebook: book, PinPath: ".gragas/pin.json", Pin: model.Pin{Rulebook: "example", Source: "book", Tags: model.DeclaredTags(parts, nil), Format: 1}}
}

// walkedPin gives a pin a test made of a release the walk Load would have made
// of its copy, which its book is read by.
func walkedPin(t *testing.T, w projWorld, l *project.Loaded) {
	t.Helper()
	sum, err := w.Ports().Remote.SumFiles(t.Context(), l.Rulebook)
	if err != nil {
		t.Fatal(err)
	}
	l.Sum = sum
}

func readersBoth() coreapi.Readers {
	return coreapi.Readers{Words: coreapi.ShippedWords(), Rows: []coreapi.Reader{
		{Tool: "golangci-lint", Files: []string{".golangci.yml"}, Kind: "entries", Exclusions: linterCounting()[0].Exclusions, Directive: "nolint"},
		{Tool: "task", Files: []string{"Taskfile.yml"}, Kind: "task-names"},
	}}
}

func today() string { return "2026-11-22" }

func asked() coreapi.ProjectAsk {
	return coreapi.ProjectAsk{Readers: readersBoth(), Today: today, NamesFile: "/names"}
}

func checkIn(t *testing.T, w projWorld, l project.Loaded, a coreapi.ProjectAsk) (model.ProjectCheck, error) {
	t.Helper()
	return coreapi.CheckProjectLoaded(context.Background(), w.Ports(), l, a)
}

func ofKind(p model.ProjectCheck, k model.GateKind) []model.GateFinding {
	var out []model.GateFinding
	for _, f := range p.Findings {
		if f.Kind == k {
			out = append(out, f)
		}
	}
	return out
}

func rowOf(p model.ProjectCheck, tool string) (model.NotChecked, bool) {
	for _, n := range p.NotChecked {
		if n.Tool == tool {
			return n, true
		}
	}
	return model.NotChecked{}, false
}

const taskfileWith = "version: '3'\ntasks:\n  lint: {cmds: [echo]}\n"

// Planted failure: an absent entry is passed over.
func TestCheckProjectFindsAnAbsentEntry(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "gate")), map[string]string{"Taskfile.yml": taskfileWith}, "go")
	got, err := checkIn(t, w, l, asked())
	if err != nil {
		t.Fatal(err)
	}
	f := ofKind(got, model.GateToolConfig)
	if len(f) != 1 || !strings.Contains(f[0].Msg, "go.errors.1") || !strings.Contains(f[0].Msg, "no task gate") {
		t.Fatalf("findings = %+v", got.Findings)
	}
}

// Planted failure: the clean control is a finding.
func TestCheckProjectCleanControlHasNoFinding(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), map[string]string{"Taskfile.yml": taskfileWith}, "go")
	got, err := checkIn(t, w, l, asked())
	if err != nil || len(ofKind(got, model.GateToolConfig)) != 0 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

// Planted failure: a trial rule is not judged.
func TestCheckProjectJudgesATrialRule(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "trial", "task", "gate")), map[string]string{"Taskfile.yml": taskfileWith}, "go")
	got, _ := checkIn(t, w, l, asked())
	if len(ofKind(got, model.GateToolConfig)) != 1 {
		t.Fatalf("findings = %+v", got.Findings)
	}
}

// Planted failure: a proposed or retired rule is judged.
func TestCheckProjectLeavesAProposedAndARetiredRuleAlone(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint"), rule("go.errors.2", "proposed", "task", "gate"), rule("go.errors.3", "retired", "task", "gate")), map[string]string{"Taskfile.yml": taskfileWith}, "go")
	got, err := checkIn(t, w, l, asked())
	if err != nil || len(got.Findings) != 0 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

// Planted failure: .gragas/parts names the parts.
func TestCheckProjectIgnoresAPartsFile(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "gate")), map[string]string{"Taskfile.yml": taskfileWith, ".gragas/parts": "ts\n"}, "go")
	got, _ := checkIn(t, w, l, asked())
	if len(ofKind(got, model.GateToolConfig)) != 1 {
		t.Fatalf("the pin's part go was not judged: %+v", got.Findings)
	}
	w, l = projectOf(t, goRules(rule("go.errors.1", "active", "task", "gate")), map[string]string{"Taskfile.yml": taskfileWith, ".gragas/parts": "go\n"}, "ts")
	got, _ = checkIn(t, w, l, asked())
	if len(ofKind(got, model.GateToolConfig)) != 0 {
		t.Fatalf("a part the pin leaves out was judged: %+v", got.Findings)
	}
}

// Planted failure: no config file is a pass.
func TestCheckProjectWithNoConfigFileFindsTheEntryAbsent(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), map[string]string{"README.md": "x"}, "go")
	got, _ := checkIn(t, w, l, asked())
	f := ofKind(got, model.GateToolConfig)
	if len(f) != 1 || !strings.Contains(f[0].Msg, "there is no Taskfile.yml") {
		t.Fatalf("findings = %+v", got.Findings)
	}
}

// Planted failure: a binding of a tool with no reader is dropped silently.
func TestCheckProjectNeverDropsABinding(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "vale", "x"), rule("go.errors.2", "active", "vale", "y")), map[string]string{"a": "b"}, "go")
	got, _ := checkIn(t, w, l, asked())
	n, ok := rowOf(got, "vale")
	if !ok || n.Bindings != 2 {
		t.Fatalf("not checked = %+v", got.NotChecked)
	}
	if got.Word() != model.NotReady {
		t.Errorf("word = %s, want not ready", got.Word())
	}
}

// Planted failure: a refused readers table is read as none to read.
func TestCheckProjectANotCheckedRowCarriesItsToolAndCount(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint"), rule("go.errors.2", "active", "task", "gate")), map[string]string{"Taskfile.yml": taskfileWith}, "go")
	a := asked()
	a.Readers = coreapi.Readers{Words: coreapi.ShippedWords(), Refused: "audit/readers.json: bad row"}
	got, _ := checkIn(t, w, l, a)
	n, ok := rowOf(got, "task")
	if !ok || n.Bindings != 2 || !strings.Contains(n.Msg, "bad row") {
		t.Fatalf("not checked = %+v", got.NotChecked)
	}
}

// Planted failure: a book with no rule is a pass.
func TestCheckProjectRefusesAnEmptyBook(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(), map[string]string{"Taskfile.yml": taskfileWith}, "go")
	if _, err := checkIn(t, w, l, asked()); !errors.Is(err, coreapi.ErrNotReady) {
		t.Fatalf("err = %v, want not ready", err)
	}
}

// Planted failure: a part the book lacks is skipped.
func TestCheckProjectRefusesAPartTheBookLacks(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), map[string]string{"Taskfile.yml": taskfileWith}, "go", "rust")
	_, err := checkIn(t, w, l, asked())
	if !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), "rust") {
		t.Fatalf("err = %v", err)
	}
}

// Planted failure: a pin whose parts bind nothing says nothing.
func TestCheckProjectSaysWhenNothingBinds(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), map[string]string{"Taskfile.yml": taskfileWith}, "ts")
	got, err := checkIn(t, w, l, asked())
	if err != nil {
		t.Fatal(err)
	}
	n, ok := rowOf(got, "")
	if !ok || !strings.Contains(n.Msg, "none of the rules of the part ts binds a tool") {
		t.Fatalf("not checked = %+v", got.NotChecked)
	}
	if got.Word() != model.Done {
		t.Errorf("a row with no tool changed the ending: %s", got.Word())
	}
}

// Planted failure: a tier table that was not read says nothing.
func TestCheckProjectSaysWhenTheTiersWereNotRead(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), map[string]string{"Taskfile.yml": taskfileWith}, "go")
	got, _ := checkIn(t, w, l, asked())
	var said bool
	for _, n := range got.NotChecked {
		said = said || n.Tool == "" && strings.Contains(n.Msg, "tier contract was not checked")
	}
	if !said {
		t.Fatalf("not checked = %+v", got.NotChecked)
	}
}

// Planted failure: no names list named is no row.
func TestCheckProjectSaysWhenNoNamesListIsNamed(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), map[string]string{"Taskfile.yml": taskfileWith}, "go")
	a := asked()
	a.NamesFile = ""
	got, _ := checkIn(t, w, l, a)
	var said bool
	for _, n := range got.NotChecked {
		said = said || n.Tool == "" && strings.HasPrefix(n.Msg, "names: no list named")
	}
	if !said {
		t.Fatalf("not checked = %+v", got.NotChecked)
	}
}

// exemptYAML is an exemptions file of one row, for jsonLine.
const exemptYAML = `exemptions:
  - {id: a, rule: go.errors.1, path: ., expires: "2027-03-31", reason: r, exit: "o/r#1", owner: o}
`

// Planted failure: a live row does not excuse its rule.
func TestCheckProjectAnExemptionRowExcusesAFinding(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "gate")), map[string]string{"Taskfile.yml": taskfileWith, "gate/exemptions.json": jsonLine(exemptYAML)}, "go")
	got, _ := checkIn(t, w, l, asked())
	if len(got.Findings) != 0 || len(got.Exempt) != 1 || !strings.Contains(got.Exempt[0], "exempt until 2027-03-31") {
		t.Fatalf("got %+v", got)
	}
}

func TestExemptionsAnExpiredRowIsAFinding(t *testing.T) {
	t.Parallel()
	rows := strings.Replace(exemptYAML, "2027-03-31", "2026-01-01", 1)
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "gate")), map[string]string{"Taskfile.yml": taskfileWith, "gate/exemptions.json": jsonLine(rows)}, "go")
	got, _ := checkIn(t, w, l, asked())
	e := ofKind(got, model.GateExemption)
	if len(e) != 1 || !strings.Contains(e[0].Msg, "expired on 2026-01-01") || len(ofKind(got, model.GateToolConfig)) != 1 {
		t.Fatalf("got %+v", got.Findings)
	}
}

func TestExemptionsARowForARetiredRuleIsAFinding(t *testing.T) {
	t.Parallel()
	rows := strings.Replace(exemptYAML, "go.errors.1", "go.errors.2", 1)
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint"), rule("go.errors.2", "retired", "task", "x")), map[string]string{"Taskfile.yml": taskfileWith, "gate/exemptions.json": jsonLine(rows)}, "go")
	got, _ := checkIn(t, w, l, asked())
	e := ofKind(got, model.GateExemption)
	if len(e) != 1 || !strings.Contains(e[0].Msg, "not an active rule") {
		t.Fatalf("got %+v", got.Findings)
	}
}

func TestExemptionsRefuseARowForNoRule(t *testing.T) {
	t.Parallel()
	rows := strings.Replace(exemptYAML, "go.errors.1", "go.nothing.9", 1)
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), map[string]string{"Taskfile.yml": taskfileWith, "gate/exemptions.json": jsonLine(rows)}, "go")
	got, _ := checkIn(t, w, l, asked())
	if e := ofKind(got, model.GateExemption); len(e) != 1 || !strings.Contains(e[0].Msg, "go.nothing.9") {
		t.Fatalf("got %+v", got.Findings)
	}
}

func TestExemptionsNoFileMeansNothingExempt(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), map[string]string{"Taskfile.yml": taskfileWith}, "go")
	got, _ := checkIn(t, w, l, asked())
	if len(ofKind(got, model.GateExemption)) != 0 || len(got.Exempt) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestExemptionsWithNoDateMakeNoRowLive(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "gate")), map[string]string{"Taskfile.yml": taskfileWith, "gate/exemptions.json": jsonLine(exemptYAML)}, "go")
	a := asked()
	a.Today = nil
	got, _ := checkIn(t, w, l, a)
	if len(got.Exempt) != 0 || len(ofKind(got, model.GateToolConfig)) != 1 || len(ofKind(got, model.GateExemption)) != 1 {
		t.Fatalf("got %+v", got)
	}
}

// Planted failure: a Taskfile the tier contract cannot read as a mapping ends
// the run done, because the tier row dropped its tool and so left nothing
// unjudged. No active rule binds a tool, so only the tier contract reads the
// Taskfile and its row is the one that must end the run.
func TestCheckProjectATaskfileTheTiersCannotReadEndsNotReady(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "proposed", "task", "lint")), map[string]string{"go.mod": "module example.org/p\n", "Taskfile.yml": "- not a mapping\n"}, "go")
	tt := coreapi.LoadTiers(embedded(t).Ports().Assets)
	if tt.Refused != "" {
		t.Fatalf("the embedded tier table is refused: %q", tt.Refused)
	}
	a := asked()
	a.Tiers = tt
	got, _ := checkIn(t, w, l, a)
	var row bool
	for _, n := range got.NotChecked {
		row = row || n.Tool == "task" && strings.Contains(n.Msg, "cannot be read as a mapping")
	}
	if !row || got.Word() != model.NotReady {
		t.Fatalf("word %v, not checked %+v; want not ready on a task row that says it cannot be read", got.Word(), got.NotChecked)
	}
}

// TestCheckProjectAtEndsEachRefusalOfTheLoadNotReady: project.Load's real
// refusals (no repository, a source not there, a pin that is a folder, a pin
// newer than this gragas reads) each come back ErrNotReady, in the project's
// words, so the run ends not ready and not failed.
func TestCheckProjectAtEndsEachRefusalOfTheLoadNotReady(t *testing.T) {
	t.Parallel()
	const pin = ".gragas/pin.json"
	good := onePin(`"name":"example","source":"book"`, `"part:go"`)
	for _, c := range []struct {
		name  string
		files map[string]string
		says  string
	}{
		{"no repository around", map[string]string{pin: good}, "no .git"},
		{"a source that is not there", map[string]string{".git": "gitdir: x\n", pin: good}, "book"},
		{"a pin that is a folder", map[string]string{".git": "gitdir: x\n", pin + "/inside": "a\n"}, "folder"},
		{"a pin newer than this gragas reads", map[string]string{".git": "gitdir: x\n", pin: `{"format":99,"rulebooks":[{"name":"example","source":"book"}],"tags":["part:go"]}` + "\n"}, "format 99"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			root := w.Seed("/w/repo", c.files)
			_, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), pin, asked())
			if !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), c.says) {
				t.Fatalf("CheckProjectAt = %v; want ErrNotReady in words that name %q", err, c.says)
			}
		})
	}
}

// TestCheckProjectSaysAToolWithNoConfigFileHasNothingToCompare: the rules of
// a tool the shipped readers know to take no config file stay counted as not
// checked, and the row says why rather than that a reader is missing.
// Planted failure: they are read as held, or as waiting for a reader.
func TestCheckProjectSaysAToolWithNoConfigFileHasNothingToCompare(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "go", "x"), rule("go.errors.2", "active", "go", "y")), map[string]string{"a": "b"}, "go")
	a := asked()
	a.Readers = coreapi.LoadReaders(embedded(t).Ports().Assets)
	got, _ := checkIn(t, w, l, a)
	n, ok := rowOf(got, "go")
	want := "go rules were not checked: it takes no config file, so there is nothing to compare them with; the flags it is run with are not read"
	if !ok || n.Bindings != 2 || n.Msg != want {
		t.Fatalf("not checked = %+v, want for go 2 bindings and %q", got.NotChecked, want)
	}
	if got.Word() != model.NotReady {
		t.Errorf("word = %s, want not ready", got.Word())
	}
}

// releasedPin puts the book of files into the releases cache as version 1.0.0
// of the pin's source, and pins l to it: a release kept as tables is read from
// the cache, held to the lock's fingerprint. It answers where releases are kept.
func releasedPin(t *testing.T, w projWorld, l *project.Loaded, files map[string]string) coreapi.Releases {
	t.Helper()
	const version = "1.0.0"
	readStandIns(w.World)
	w.Seed(releasesCache, nil)
	w.SeedRelease(l.Pin.Source, "v"+version, files)
	sum := porttest.TreeSum(files)
	got, err := release.Fetch(t.Context(), port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, w.Ports().Tree, releasesCache,
		release.Want{Source: l.Pin.Source, Version: version, ContentHash: sum}, nil)
	if err != nil {
		t.Fatal(err)
	}
	l.Pin.Version, l.Rulebook = version, got.Root
	l.Records.Lock = &model.LockRecord{Rulebooks: []model.LockRulebook{{Release: l.Pin.Rulebook, Version: version, Fingerprint: sum}}}
	walkedPin(t, w, l)
	return coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}
}
