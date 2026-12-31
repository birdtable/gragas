package format

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
	"github.com/birdtable/gragas/internal/repo/repotest"
)

// These tests read the fixture the program embeds. Each reads it into a copy of
// its own in the in-memory world, so no test touches the folder
// (tests.isolation.1).

const fixtureDir = "../../host/assets/fixture"

// onDisk is the file or folder at p of the fixtures.
func onDisk(p string) string { return filepath.Join(fixtureDir, filepath.FromSlash(p)) }

// fixtureFilesOf is every file below fixture/<dir>, by path below it. It fails
// the test when it finds none, so a loop over it never passes by running nothing.
func fixtureFilesOf(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	base := os.DirFS(onDisk(dir))
	err := fs.WalkDir(base, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(base, p)
		if err != nil {
			return err
		}
		out[p] = string(b)
		return nil
	})
	if err != nil || len(out) == 0 {
		t.Fatalf("fixture/%s: %d files, %v", dir, len(out), err)
	}
	return out
}

func TestTheBaseAndTheSecondFixtureLoadWithNoFinding(t *testing.T) {
	t.Parallel()
	books := fixtureBooks(t)
	for i, want := range []int{15, 3} {
		if n := len(books[i].Rules); n != want {
			t.Errorf("fixture %d holds %d rules, want %d", i, n, want)
		}
	}
}

func TestEveryFixtureHistoryLineIsCanonicalAndNamesTheLineBeforeIt(t *testing.T) {
	t.Parallel()
	for _, dir := range []string{"base", "other"} {
		lines := strings.Split(strings.TrimSuffix(fixtureFilesOf(t, dir)["history.jsonl"], "\n"), "\n")
		var previous string
		for i, line := range lines {
			v, err := canon.Decode([]byte(line))
			if err != nil {
				t.Fatalf("fixture/%s history line %d: %v", dir, i+1, err)
			}
			enc, err := canon.Encode(v, canon.Canonical)
			if err != nil || string(enc) != line {
				t.Errorf("fixture/%s history line %d is not in the canonical form", dir, i+1)
			}
			var e model.HistoryEntry
			if err := json.Unmarshal([]byte(line), &e); err != nil {
				t.Fatal(err)
			}
			if e.Number != i+1 || string(e.Previous) != previous {
				t.Errorf("fixture/%s history line %d: number %d, previous %q, want %d and %q", dir, i+1, e.Number, e.Previous, i+1, previous)
			}
			d, err := canon.DigestOf(v)
			if err != nil {
				t.Fatal(err)
			}
			previous = d.String()
		}
		if len(lines) < 4 {
			t.Errorf("fixture/%s: %d history lines", dir, len(lines))
		}
	}
}

// coveredTypes are the types of the rulebook. A field is named Type.json_tag.
func coveredTypes() []any {
	return []any{
		model.RulebookIdentity{}, model.Licences{}, model.Governance{}, model.Tested{},
		model.Version{}, model.Budgets{}, model.AuthoredSettings{}, model.Structure{}, model.Layer{}, model.Part{}, model.Concern{}, model.ProgramKind{},
		model.Rule{}, model.RuleScope{}, model.Exemption{}, model.Reasoning{}, model.Pair{}, model.Relations{}, model.Citation{},
		model.Binding{}, model.Term{}, model.Source{}, model.Decision{}, model.Cites{},
		model.HistoryEntry{}, model.Lifecycle{}, model.RuleMapDecl{}, model.RuleMapRow{},
	}
}

// bookFields are the fields of Book that are lists or maps of the types above.
func bookFields() []string { return []string{"Book.anchors"} }

// fieldTag is the name a field is written under, "" for one with no name.
func fieldTag(f reflect.StructField) string {
	tag, _, _ := strings.Cut(f.Tag.Get("json"), ",")
	if tag == "-" {
		return ""
	}
	return tag
}

// allFields is every Type.tag of the covered types, and of Book.
func allFields() []string {
	out := bookFields()
	for _, v := range coveredTypes() {
		typ := reflect.TypeOf(v)
		for field := range typ.Fields() {
			if tag := fieldTag(field); tag != "" {
				out = append(out, typ.Name()+"."+tag)
			}
		}
	}
	sort.Strings(out)
	return out
}

// exercised marks Type.tag for each field that is set in v or in anything v holds.
func exercised(v reflect.Value, seen map[string]bool) {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			exercised(v.Elem(), seen)
		}
	case reflect.Slice, reflect.Array:
		for i := range v.Len() {
			exercised(v.Index(i), seen)
		}
	case reflect.Map:
		for _, k := range v.MapKeys() {
			exercised(v.MapIndex(k), seen)
		}
	case reflect.Struct:
		typ := v.Type()
		for i := range typ.NumField() {
			if typ.PkgPath() != reflect.TypeFor[model.Rule]().PkgPath() {
				continue
			}
			f := v.Field(i)
			if f.IsZero() {
				continue
			}
			// a field with no name (Book's) holds values to look into, and is no row
			if tag := fieldTag(typ.Field(i)); tag != "" {
				seen[typ.Name()+"."+tag] = true
			}
			exercised(f, seen)
		}
	}
}

// exercisedBy is every field the books set, by Type.tag.
func exercisedBy(books []model.Book) map[string]bool {
	seen := map[string]bool{}
	for _, b := range books {
		exercised(reflect.ValueOf(b), seen)
		if len(b.Anchors) > 0 {
			seen["Book.anchors"] = true
		}
	}
	return seen
}

// gaps are the fields of the model's rulebook types that no value of books uses.
// It answers how many fields it looked at, so a caller can see that it ran.
func gaps(books []model.Book) (missing []string, looked int) {
	seen := exercisedBy(books)
	for _, f := range allFields() {
		looked++
		if !seen[f] {
			missing = append(missing, f)
		}
	}
	return missing, looked
}

// loadTableBook is the book and the history of the rulebook kept as tables in
// files, read through the stand-in store.
func loadTableBook(t *testing.T, files map[string]string) model.Book {
	t.Helper()
	w := porttest.NewWorld(t)
	w.ReadTables(LoadQueries())
	w.SeedSchemas(schemaNames()...)
	root := w.Seed("book", files)
	p := w.Ports()
	load := func(ctx context.Context, files []model.StoreFile) (port.Rulebook, error) {
		return p.Store.Load(ctx, oneTable(p.Store), []port.TableCheck{{Name: "a check", Query: "SELECT 1"}}, nil, files)
	}
	got, err := LoadTables(context.Background(), p.Tree, root, "", TableStore{Load: load, Value: decodeJSON, Schema: p.Schema}, roomyTotal)
	if err != nil || len(got.Findings) != 0 {
		t.Fatalf("LoadTables: %v %v", got.Findings, err)
	}
	history, bad, err := ReadHistory(p.Tree, p.Schema, root, "")
	if err != nil || len(bad) != 0 {
		t.Fatalf("ReadHistory: %v %v", bad, err)
	}
	got.Book.History = history
	return got.Book
}

// fixtureBooks are the two fixture rulebooks the program embeds.
func fixtureBooks(t *testing.T) []model.Book {
	t.Helper()
	var out []model.Book
	for _, dir := range []string{"base", "other"} {
		files := map[string]string{}
		for _, e := range repotest.List(t, onDisk(dir), "") {
			if e.Dir {
				continue
			}
			b, err := os.ReadFile(onDisk(dir + "/" + e.Path))
			if err != nil {
				t.Fatal(err)
			}
			files[e.Path] = string(b)
		}
		if len(files) == 0 {
			t.Fatalf("fixture/%s: no file", dir)
		}
		out = append(out, loadTableBook(t, files))
	}
	return out
}

// coveredBooks are the fixtures and one stated rulebook, for a rule scoped to
// a part and to paths, which no fixture rule is, and for files, a binding that
// says what shows its place or what it tightens, the rulebooks it stands on and
// what it requires of a line, which none states.
func coveredBooks(t *testing.T) []model.Book {
	t.Helper()
	scoped := model.Book{
		Identity: model.RulebookIdentity{Name: "scoped", Version: "1.0.0", Licences: model.Licences{Rules: "MIT"}, Owners: []string{"alex"},
			Governance: model.Governance{Contribution: model.ContributionOpen, TrialReleases: 2, ReviewDays: 180},
			Base:       &model.Base{Name: "below", Version: "1.0.0", Source: "below", Fingerprint: "sha256:aa"},
			Bases:      []model.Base{{Name: "lowest", Version: "1.0.0", Fingerprint: "sha256:bb"}},
			Require:    []string{"reason"}, Private: true, Lock: []string{"go.errors.1"},
			Allow: []model.Allow{{Rule: "go.errors.1", Project: "shop", Reason: "It moves in spring.", Until: "2027-03-01"}}},
		Structure: model.Structure{Layers: []model.Layer{{Slug: "language", Name: "Language", Parts: []model.Part{{Slug: "go", Name: "Go",
			Concerns: []model.Concern{{Slug: "errors", Name: "Errors"}}}}}}},
		Sources: []model.Source{{Slug: "guide", Kind: "guide", Title: "A guide", Locator: "https://example.com/guide"}},
		Rules: []model.Rule{{ID: "go.errors.1", Aliases: []model.RuleID{"go.wrapping.1"}, Statement: "Wrap an error.", Strength: model.Must, Status: model.Active, Origin: model.Authored,
			Scope:   &model.RuleScope{Parts: []string{"go"}, Paths: []string{"**/*.go"}},
			Files:   []string{"**/*.go"},
			Sources: []model.Citation{{Ref: "guide", Backs: model.BacksStatement}},
			Bindings: []model.Binding{{Tool: "lint", Target: "source", Key: "wrapped", Options: map[string]any{"packages": []any{nil}}, Severity: "error", Rung: 1, RunPoint: "commit",
				Tightens: "below:go.errors.1", Fills: map[string]any{"/packages/0": "module-root"}, ShownBy: []model.ShownMark{{Path: "**/errors.go"}, {Dependency: "example.com/errors"}}}}},
			{ID: "go.errors.2", Statement: "Name it aptly.", Strength: model.Must, Status: model.Active, Origin: model.Authored,
				Replaces: &model.Replaces{Rule: "go.errors.1", Reason: "Names are read here."},
				Sources:  []model.Citation{{Ref: "guide", Backs: model.BacksStatement}},
				Bindings: []model.Binding{{Tool: "review", Target: "prose", Key: "apt names", Severity: "error", Rung: 6, RunPoint: "review",
					NoTool: "only a person can say whether a name is apt"}}}},
	}
	return append(fixtureBooks(t), loadTableBook(t, porttest.BookFiles(scoped)))
}

// inNoTable are the fields a rulebook kept as tables has nowhere to hold.
func inNoTable() []string {
	return []string{
		"Book.anchors", "Part.owners",
		"Rule.owner", "RulebookIdentity.committed_generated", "Tested.kits",
	}
}

func TestEveryFieldOfTheRulebookTypesIsExercisedByAFixtureRow(t *testing.T) {
	t.Parallel()
	missing, looked := gaps(coveredBooks(t))
	if looked != len(allFields()) || looked < 100 {
		t.Fatalf("the coverage loop looked at %d fields, want all %d", looked, len(allFields()))
	}
	sort.Strings(missing)
	if !slices.Equal(missing, inNoTable()) {
		t.Errorf("no fixture row exercises %v, want only what no table holds: %v", missing, inNoTable())
	}
}

// TestAFieldNoFixtureRowExercisesTurnsTheCoverageRed: the plant takes every use
// of one field out of the loaded books; the control is the books as loaded.
func TestAFieldNoFixtureRowExercisesTurnsTheCoverageRed(t *testing.T) {
	t.Parallel()
	books := coveredBooks(t)
	missing, _ := gaps(books)
	sort.Strings(missing)
	if !slices.Equal(missing, inNoTable()) {
		t.Fatalf("control: the fixtures leave gaps: %v", missing)
	}
	for i := range books {
		for j := range books[i].Rules {
			books[i].Rules[j].ReviewBy = ""
		}
		books[i].Identity.DocsURL = ""
	}
	missing, _ = gaps(books)
	sort.Strings(missing)
	want := append(inNoTable(), "RulebookIdentity.docs_url", "Rule.review_by")
	sort.Strings(want)
	if !slices.Equal(missing, want) {
		t.Errorf("the planted gaps were reported as %v", missing)
	}
}

func TestEveryMemberOfAClosedSetIsUsedButTheOnesTheReadmeNames(t *testing.T) {
	t.Parallel()
	books := fixtureBooks(t)
	used := map[string]map[string]bool{}
	use := func(set, v string) {
		if used[set] == nil {
			used[set] = map[string]bool{}
		}
		used[set][v] = true
	}
	for _, b := range books {
		use("kind", string(b.Identity.Kind))
		use("contribution", string(b.Identity.Governance.Contribution))
		use("proof", string(b.Identity.Governance.CheckerProof))
		for _, r := range b.Rules {
			use("strength", string(r.Strength))
			use("status", string(r.Status))
			use("origin", string(r.Origin))
			for _, c := range r.Sources {
				use("backs", string(c.Backs))
			}
			for _, p := range r.Pairs {
				use("target", string(p.Target))
			}
			for _, bd := range r.Bindings {
				use("target", string(bd.Target))
				use("severity", string(bd.Severity))
				use("runpoint", string(bd.RunPoint))
			}
		}
		for _, s := range b.Sources {
			use("source", string(s.Kind))
		}
		for _, m := range b.RuleMaps {
			for _, row := range m.Rows {
				use("mark", string(row.Mark))
			}
		}
	}
	sets := []struct {
		name    string
		members []string
	}{
		{"kind", strs(model.IdentityKinds())}, {"contribution", strs(model.Contributions())}, {"proof", strs(model.ProofLevels())},
		{"strength", strs(model.Strengths())}, {"status", strs(model.Statuses())}, {"origin", strs(model.Origins())},
		{"backs", strs(model.Backings())}, {"target", strs(model.TargetTypes())}, {"severity", strs(model.Severities())},
		{"runpoint", strs(model.RunPoints())}, {"source", strs(model.SourceKinds())}, {"mark", strs(model.MapMarks())},
	}
	notHeld := map[string][]string{"kind": {"companion", "fork", "archived"}, "contribution": {"closed"}, "proof": {"isolated"}}
	readme, _ := readmeAndFiles(t)
	_, section, found := strings.Cut(readme, "\n## Not exercised\n")
	if !found {
		t.Fatal("the README has no section on what is not exercised")
	}
	section, _, _ = strings.Cut(section, "\n## ")
	ran := 0
	for _, s := range sets {
		var missing []string
		for _, m := range s.members {
			ran++
			if !used[s.name][m] {
				missing = append(missing, m)
			}
		}
		sort.Strings(missing)
		want := slices.Clone(notHeld[s.name])
		sort.Strings(want)
		if !slices.Equal(missing, want) {
			t.Errorf("%s: no fixture value uses %v, the README is held to %v", s.name, missing, want)
		}
		for _, m := range want {
			if !strings.Contains(section, "`"+m+"`") {
				t.Errorf("the README's not-exercised section does not name %s", m)
			}
		}
	}
	if ran < 40 {
		t.Errorf("the loop looked at %d members", ran)
	}
}

func strs[T ~string](in []T) []string {
	out := make([]string, len(in))
	for i, v := range in {
		out[i] = string(v)
	}
	return out
}

// standIns is gate/standins.txt: the names a fixture may use.
func standIns(t *testing.T) map[string]bool {
	t.Helper()
	b, err := os.ReadFile("../../../gate/standins.txt")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for line := range strings.SplitSeq(string(b), "\n") {
		name, _, _ := strings.Cut(line, "#")
		if name = strings.TrimSpace(name); name != "" {
			out[name] = true
		}
	}
	if len(out) == 0 {
		t.Fatal("the stand-in list is empty")
	}
	return out
}

var (
	whoPattern    = regexp.MustCompile(`(?:\b(?:owner|who|attribution):[ \t]*|"(?:who|owner_id|attribution)":[ \t]*)"?([^,{}"\s]+)`)
	ownersPattern = regexp.MustCompile(`\bowners:\s*\[([^\]]*)\]`)
	hostPattern   = regexp.MustCompile(`https?://([^/\s"']+)`)
	mailPattern   = regexp.MustCompile(`[\w.+-]+@([\w.-]+\.[a-z]+)`)
	ipPattern     = regexp.MustCompile(`\b\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3}\b`)
	keyPattern    = regexp.MustCompile(`ssh-ed25519 \S+ ([^\s"]+)`)
)

// namesIn is every name-shaped value of a file: who a person is, an owner, a
// host, an address and the comment of a key.
func namesIn(body string) []string {
	var out []string
	for _, m := range whoPattern.FindAllStringSubmatch(body, -1) {
		out = append(out, m[1])
	}
	for _, m := range ownersPattern.FindAllStringSubmatch(body, -1) {
		for o := range strings.SplitSeq(m[1], ",") {
			if o = strings.Trim(strings.TrimSpace(o), `"`); o != "" {
				out = append(out, o)
			}
		}
	}
	for _, re := range []*regexp.Regexp{hostPattern, mailPattern, keyPattern} {
		for _, m := range re.FindAllStringSubmatch(body, -1) {
			out = append(out, m[1])
		}
	}
	return append(out, ipPattern.FindAllString(body, -1)...)
}

// strangers are the names in files that the stand-in list does not hold, by file.
func strangers(files map[string]string, list map[string]bool) []string {
	var out []string
	for p, body := range files {
		for _, n := range namesIn(body) {
			if !list[n] {
				out = append(out, p+": "+n)
			}
		}
	}
	sort.Strings(out)
	return out
}

func TestEveryNameInTheFixturesIsOnTheStandInList(t *testing.T) {
	t.Parallel()
	list := standIns(t)
	files := map[string]string{}
	names := 0
	for _, dir := range []string{"base", "other", "projects/clean", "projects/weakened"} {
		for p, body := range fixtureFilesOf(t, dir) {
			files[dir+"/"+p] = body
			names += len(namesIn(body))
		}
	}
	if names < 40 {
		t.Fatalf("the scan found %d names in %d files", names, len(files))
	}
	if s := strangers(files, list); len(s) > 0 {
		t.Errorf("names not on gate/standins.txt:\n%s", strings.Join(s, "\n"))
	}
}

// TestANameOffTheStandInListIsFound: the plants put a person, an owner, a host
// and an address off the list into one file each; the control is the list's own.
func TestANameOffTheStandInListIsFound(t *testing.T) {
	t.Parallel()
	list := standIns(t)
	control := map[string]string{"a.yaml": "owners: [alex]\nwho: alex\nurl: https://example.com/x\nhost: 192.0.2.1\n"}
	if s := strangers(control, list); len(s) != 0 {
		t.Fatalf("control: %v", s)
	}
	plants := map[string]string{
		"who.yaml":    "who: maya\n",
		"owners.yaml": "owners: [alex, team-z]\n",
		"url.yaml":    "link: https://git.corp.test/x\n",
		"ip.yaml":     "host: 10.1.2.3\n",
		"key.yaml":    "ssh-ed25519 AAAA maya@laptop\n",
		"json.jsonl":  `{"who":"maya"}`,
		"own.jsonl":   `{"owner_id": "noor"}`,
		"by.jsonl":    `{"attribution":"ines"}`,
	}
	got := strings.Join(strangers(plants, list), "\n")
	for _, want := range []string{"who.yaml: maya", "owners.yaml: team-z", "url.yaml: git.corp.test", "ip.yaml: 10.1.2.3", "key.yaml: maya@laptop", "json.jsonl: maya", "own.jsonl: noor", "by.jsonl: ines"} {
		if !strings.Contains(got, want) {
			t.Errorf("the scan missed %q:\n%s", want, got)
		}
	}
}
