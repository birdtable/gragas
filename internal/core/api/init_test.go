package coreapi_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

func initForm() model.InitForm {
	return model.InitForm{
		Name: "demo", Kind: model.KindBase, Version: "1.0.0", Language: "en",
		Licences: model.Licences{Rules: "CC-BY-4.0", Presets: "MIT"}, Owners: []string{"team-a"},
		Governance: model.Governance{Contribution: model.ContributionProposals, DecisionRequired: true, TrialReleases: 3, ReviewDays: 90},
		Layer:      model.Named{Slug: "core", Name: "Core"}, Part: model.Named{Slug: "base", Name: "Base"},
	}
}

func initWorld(t *testing.T) (*porttest.World, model.Root) {
	t.Helper()
	return initWorldWith(t, map[string]string{})
}

// initWorldWith is initWorld with files in the folder before init.
func initWorldWith(t *testing.T, files map[string]string) (*porttest.World, model.Root) {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedSchemas("v3/history.schema.json")
	w.Instant(time.Date(2026, 11, 8, 10, 0, 0, 0, time.UTC))
	root := w.Seed("repo", files)
	w.SeedRepo(root, porttest.Repo{Who: &model.Identity{Name: "A Person", Email: "a@example.test"}})
	return w, root
}

func newInit(t *testing.T, w *porttest.World, root model.Root, f model.InitForm) *coreapi.Change {
	t.Helper()
	c, err := coreapi.InitRulebook(w.Ports(), root, f, coreapi.Lines{Command: "gragas init --kind rulebook", Applies: "gragas init --kind rulebook --apply", Who: "gragas init"}, "run-1", "v0.0.0-test")
	if err != nil {
		t.Fatalf("InitRulebook: %v", err)
	}
	return c
}

// TestInitWritesItsTablesAndTheFirstHistoryLine: an empty folder gets the table
// files, a row a line, and a first history line that is a literal expected one,
// the agreed command in it.
func TestInitWritesItsTablesAndTheFirstHistoryLine(t *testing.T) {
	t.Parallel()
	w, root := initWorld(t)
	out := newInit(t, w, root, initForm()).Apply(t.Context(), "")
	if out.Word != model.Done || out.Nothing || len(out.Changes) != 7 {
		t.Fatalf("outcome = %+v", out)
	}
	plan := string(out.Plan.Digest)
	want := `{"after":{"owner":"team-a"},"command":"gragas init --kind rulebook","entity":"rulebook:demo@1.0.0","format":3,"kind":"init","number":1,"plan":"` + plan +
		`","when":"2026-11-08T10:00:00Z","who":"gragas init"}`
	if got, _ := w.File(root, "history.jsonl"); strings.TrimSuffix(got, "\n") != want {
		t.Fatalf("history.jsonl = %q\nwant       %q", got, want)
	}
	for name, want := range map[string]string{
		"rulebook.json": "{\n" +
			"  \"checker_proof\": null,\n" +
			"  \"checker_second_reviewer\": false,\n" +
			"  \"contract\": 3,\n" +
			"  \"contribution\": \"proposals\",\n" +
			"  \"decision_required\": true,\n" +
			"  \"docs_url\": null,\n" +
			"  \"kind\": \"base\",\n" +
			"  \"language\": \"en\",\n" +
			"  \"licence_checker_code\": null,\n" +
			"  \"licence_presets\": \"MIT\",\n" +
			"  \"licence_rules\": \"CC-BY-4.0\",\n" +
			"  \"min_engine\": \"0.13.0\",\n" +
			"  \"name\": \"demo\",\n" +
			"  \"owners\": [\n" +
			"    {\n" +
			"      \"checker_publishers\": false,\n" +
			"      \"owner_id\": \"team-a\"\n" +
			"    }\n" +
			"  ],\n" +
			"  \"reasoning_words\": 0,\n" +
			"  \"review_days\": 90,\n" +
			"  \"rule_file_dimensions\": [\n" +
			"    \"layer\",\n" +
			"    \"part\",\n" +
			"    \"concern\"\n" +
			"  ],\n" +
			"  \"statement_words\": 0,\n" +
			"  \"trial_releases\": 3,\n" +
			"  \"version\": \"1.0.0\"\n" +
			"}\n",
		"tags.jsonl":          `{"description":"Core","dimension_id":"layer","position":1,"tag_id":"core"}` + "\n" + `{"description":"Base","dimension_id":"part","position":1,"tag_id":"base"}` + "\n",
		"tag_relations.jsonl": `{"related_tag_id":"core","relation":"implies","tag_id":"base"}` + "\n",
	} {
		if got, _ := w.File(root, name); got != want {
			t.Errorf("%s = %q\nwant %q", name, got, want)
		}
	}
	if got, _ := w.File(root, ".gitattributes"); !strings.HasPrefix(got, "/history.jsonl merge=union\n") {
		t.Fatalf(".gitattributes = %q", got)
	}
}

// TestInitTwiceChangesNothingTheSecondTime: the plan of a rulebook that holds
// what the form says is empty.
func TestInitTwiceChangesNothingTheSecondTime(t *testing.T) {
	t.Parallel()
	w, root := initWorld(t)
	newInit(t, w, root, initForm()).Apply(t.Context(), "")
	out, ok := newInit(t, w, root, initForm()).Preview(t.Context())
	if ok || out.Word != model.Done || !out.Nothing {
		t.Fatalf("second preview = %+v, ok %v", out, ok)
	}
}

// TestInitAddsTheUnionLineToAnAttributesFileAndKeepsItsLines: a folder whose
// .gitattributes holds lines of its own keeps each as it was, the union line
// added at the end, one with no newline at its end given one first; a file
// that already holds the line, anchored or not, is not in the plan.
func TestInitAddsTheUnionLineToAnAttributesFileAndKeepsItsLines(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, have, want string }{
		{"lines of its own", "* text=auto eol=lf\n*.png binary\n", "* text=auto eol=lf\n*.png binary\n/history.jsonl merge=union\n"},
		{"no newline at the end", "* text=auto eol=lf", "* text=auto eol=lf\n/history.jsonl merge=union\n"},
		{"the line already", "* text=auto\n/history.jsonl merge=union\n", "* text=auto\n/history.jsonl merge=union\n"},
		{"the line unanchored", "history.jsonl merge=union\n", "history.jsonl merge=union\n"},
		{"another merge later", "history.jsonl merge=union\nhistory.jsonl -merge\n", "history.jsonl merge=union\nhistory.jsonl -merge\n/history.jsonl merge=union\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w, root := initWorldWith(t, map[string]string{".gitattributes": c.have})
			out := newInit(t, w, root, initForm()).Apply(t.Context(), "")
			if out.Word != model.Done {
				t.Fatalf("outcome = %+v", out)
			}
			got, _ := w.File(root, ".gitattributes")
			if !strings.HasPrefix(got, c.want) || !strings.Contains(got, "\n/*.jsonl text eol=lf\n") {
				t.Fatalf(".gitattributes = %q\nwant it to begin %q", got, c.want)
			}
			if !slices.Contains(out.Changes, ".gitattributes") {
				t.Errorf("changes = %v", out.Changes)
			}
		})
	}
}

// TestInitDryRunWritesNothing: the preview shows the plan and leaves the
// folder empty.
func TestInitDryRunWritesNothing(t *testing.T) {
	t.Parallel()
	w, root := initWorld(t)
	out, ok := newInit(t, w, root, initForm()).Preview(t.Context())
	if !ok || len(out.Plan.Files) != 6 || out.Plan.Digest == "" {
		t.Fatalf("preview = %+v, ok %v", out, ok)
	}
	if _, there := w.File(root, "rulebook.json"); there {
		t.Fatal("the dry run wrote rulebook.json")
	}
}

// TestInitRefusesAContentHashThatIsEmptyOrMalformed (S67): an overlay
// without its parent's hash, a hash that is no content hash, and an import
// without one or with a bad one are each refused, naming the flag.
func TestInitRefusesAContentHashThatIsEmptyOrMalformed(t *testing.T) {
	t.Parallel()
	w, root := initWorld(t)
	good := model.Digest("t2:" + strings.Repeat("a", 64))
	overlay := func(h model.Digest) model.InitForm {
		f := initForm()
		f.Kind = model.KindOverlay
		f.Extends = &model.Extends{Rulebook: "base", Version: "1.0.0", ContentHash: h}
		return f
	}
	imported := func(h model.Digest) model.InitForm {
		f := initForm()
		f.Imports = []model.Import{{Rulebook: "other", Version: "1.0.0", Parts: []string{"go"}, ContentHash: h}}
		return f
	}
	for _, tc := range []struct {
		name string
		form model.InitForm
		flag string // "" for a form that is accepted
	}{
		{"an overlay with its hash", overlay(good), ""},
		{"an overlay with no hash", overlay(""), "--parent-hash"},
		{"a hash with no t2 prefix", overlay(model.Digest(strings.Repeat("a", 64))), "--parent-hash"},
		{"a hash too short", overlay("t2:abc"), "--parent-hash"},
		{"a digest for a content hash", overlay(model.Digest("sha256:" + strings.Repeat("a", 64))), "--parent-hash"},
		{"a hash in capitals", overlay(model.Digest("t2:" + strings.Repeat("A", 64))), "--parent-hash"},
		{"an import with its hash", imported(good), ""},
		{"an import with no hash", imported(""), "--import"},
		{"an import with a bad hash", imported("t2:zz"), "--import"},
	} {
		_, err := coreapi.InitRulebook(w.Ports(), root, tc.form, coreapi.Lines{Command: "c", Applies: "c --apply", Who: "c"}, "r", "e")
		switch {
		case tc.flag == "" && err != nil:
			t.Errorf("%s: err = %v, want none", tc.name, err)
		case tc.flag != "" && (err == nil || !strings.Contains(err.Error(), tc.flag)):
			t.Errorf("%s: err = %v, want it to name %s", tc.name, err, tc.flag)
		}
	}
}

// TestInitRefusesAFormWithAFlagToChange: each problem names the flag that
// answers it.
func TestInitRefusesAFormWithAFlagToChange(t *testing.T) {
	t.Parallel()
	w, root := initWorld(t)
	for flag, mutate := range map[string]func(*model.InitForm){
		"--name":    func(f *model.InitForm) { f.Name = "Bad Name" },
		"--version": func(f *model.InitForm) { f.Version = "1.0" },
		"--parent":  func(f *model.InitForm) { f.Kind = model.KindOverlay },
		"--owner":   func(f *model.InitForm) { f.Owners = nil },
	} {
		f := initForm()
		mutate(&f)
		if _, err := coreapi.InitRulebook(w.Ports(), root, f, coreapi.Lines{Command: "c", Applies: "c --apply", Who: "c"}, "r", "e"); err == nil || !strings.Contains(err.Error(), flag) {
			t.Errorf("%s: err = %v", flag, err)
		}
	}
}

// TestEveryFormInitAcceptsIsWritten: a form the init takes is applied, and a
// form with a version, a part or a name the store would refuse is refused by
// init, naming the flag, so no rulebook is made that validate then rejects; the
// journeys of init read the applied ones back through the store.
func TestEveryFormInitAcceptsIsWritten(t *testing.T) {
	t.Parallel()
	hash := model.Digest("t2:" + strings.Repeat("c", 64))
	overlay := func(edit func(*model.Extends)) model.InitForm {
		f := initForm()
		f.Kind = model.KindOverlay
		f.Extends = &model.Extends{Rulebook: "base", Version: "1.0.0", ContentHash: hash}
		edit(f.Extends)
		return f
	}
	imported := func(edit func(*model.Import)) model.InitForm {
		f := initForm()
		i := model.Import{Rulebook: "other", Version: "1.0.0", Parts: []string{"go", "ts"}, ContentHash: hash}
		edit(&i)
		f.Imports = []model.Import{i}
		return f
	}
	for _, tc := range []struct {
		name string
		form model.InitForm
		flag string // "" for a form that is taken
	}{
		{"a base", initForm(), ""},
		{"an overlay", overlay(func(*model.Extends) {}), ""},
		{"an overlay with a location for a name", overlay(func(e *model.Extends) { e.Rulebook = "example.test/rules/base" }), ""},
		{"an import of two parts", imported(func(*model.Import) {}), ""},
		{"a layer and a part of one name", func() model.InitForm { f := initForm(); f.Part.Slug = f.Layer.Slug; return f }(), "--part"},
		{"a parent version that is two numbers", overlay(func(e *model.Extends) { e.Version = "1.0" }), "--parent-version"},
		{"a parent version with a newline", overlay(func(e *model.Extends) { e.Version = "1.0.0\nowners: []" }), "--parent-version"},
		{"a parent name with a newline", overlay(func(e *model.Extends) { e.Rulebook = "base\nx: y" }), "--parent"},
		{"an import version that is two numbers", imported(func(i *model.Import) { i.Version = "1.0" }), "--import"},
		{"an import version with a newline", imported(func(i *model.Import) { i.Version = "1.0.0\nparts: []" }), "--import"},
		{"an import part in capitals", imported(func(i *model.Import) { i.Parts = []string{"Go"} }), "--import"},
		{"an import part that is empty", imported(func(i *model.Import) { i.Parts = []string{"go", ""} }), "--import"},
		{"an import part named twice", imported(func(i *model.Import) { i.Parts = []string{"go", "go"} }), "--import"},
		{"an import name with a control character", imported(func(i *model.Import) { i.Rulebook = "ot\x00her" }), "--import"},
	} {
		w := porttest.NewWorld(t)
		w.SeedSchemas("v3/history.schema.json")
		w.Instant(time.Date(2026, 11, 8, 10, 0, 0, 0, time.UTC))
		root := w.Seed("repo", map[string]string{})
		w.SeedRepo(root, porttest.Repo{Who: &model.Identity{Name: "A Person", Email: "a@example.test"}})
		c, err := coreapi.InitRulebook(w.Ports(), root, tc.form, coreapi.Lines{Command: "gragas init --kind rulebook", Applies: "gragas init --kind rulebook --apply", Who: "gragas init"}, "run-1", "v0.0.0-test")
		if tc.flag != "" {
			if err == nil || !strings.Contains(err.Error(), tc.flag) {
				t.Errorf("%s: err = %v, want it to name %s", tc.name, err, tc.flag)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: refused: %v", tc.name, err)
			continue
		}
		if out := c.Apply(t.Context(), ""); out.Word != model.Done {
			t.Errorf("%s: apply = %+v", tc.name, out)
		}
	}
}

// TestInitJudgesTheAddressesItIsGiven: a parent's or an import's name that may
// hold a login is refused as in rulebook.yaml, and the address of the
// published pages only for a user or a password before its host. No refusal
// repeats a part of one. Planted failure: a name judged for control characters
// alone.
func TestInitJudgesTheAddressesItIsGiven(t *testing.T) {
	t.Parallel()
	hash := model.Digest("t2:" + strings.Repeat("c", 64))
	name := map[string]bool{ // whether it is refused
		"base": false, "example.test/rules/base": false, "@scope/base": false, "ssh://git@host.example/r": false,
		"https://someone:made-up@host.example/r": true, "https://made-up@host.example/r": true,
		"made-up@host.example:org/r": true, "https://host.example/r?token=made-up": true, "base#made-up": true, "made%2Dup": true,
	}
	docs := map[string]bool{
		"https://host.example/docs": false, "https://host.example:8080/docs?v=1#top": false, "https://host.example/a%20b/@team": false,
		"http://[::1]:8080/docs": false, "/docs": false, "docs/pages": false, "https://host.example?by=a@b.example": false,
		"https://someone:made-up@host.example/docs": true, "https://made-up@host.example/docs": true, "https://someone:made/up@host.example": true,
		"https://someone:made?up@host.example": true, "https://someone:made#up@host.example": true, `https:\\someone:made\up@host.example`: true,
		"//made-up@host.example/docs": true, "someone:made-up@host.example": true, " https:/\t/made-up@host.example": true,
	}
	check := func(flag, typed string, refused bool, f model.InitForm) {
		w, root := initWorld(t)
		_, err := coreapi.InitRulebook(w.Ports(), root, f, coreapi.Lines{Command: "c", Applies: "c --apply", Who: "c"}, "r", "e")
		switch {
		case !refused && err != nil:
			t.Errorf("%s %q is refused: %v", flag, typed, err)
		case refused && (err == nil || !strings.Contains(err.Error(), flag) || strings.Contains(err.Error(), "made") || strings.Contains(err.Error(), "up@")):
			t.Errorf("%s %q: err = %v, want a refusal that names the flag and nothing typed", flag, typed, err)
		}
	}
	noDocs := initForm()
	noDocs.DocsURL = ""
	check("--docs-url", "", false, noDocs)
	for typed, refused := range name {
		f := initForm()
		f.Kind, f.Extends = model.KindOverlay, &model.Extends{Rulebook: typed, Version: "1.0.0", ContentHash: hash}
		check("--parent", typed, refused, f)
		f = initForm()
		f.Imports = []model.Import{{Rulebook: typed, Version: "1.0.0", Parts: []string{"go"}, ContentHash: hash}}
		check("--import", typed, refused, f)
	}
	for typed, refused := range map[string]bool{ // an owner or a licence
		"someone@host.example": false, "team-a": false, "CC-BY-4.0": false, "made-up@host.example:org/r": false,
		"https://host.example/by/4.0?lang=en#top": false, "https://host.example/@team": false,
		"https://someone:made-up@host.example/r": true, "https://made-up@host.example": true, " https://someone:made/up@host.example": true,
		"https:/someone:made-up@host.example/r": true, `https:\\someone:made-up@host.example`: true, "note: made-up@host.example": false,
	} {
		f := initForm()
		f.Owners = append(f.Owners, typed)
		check("--owner", typed, refused, f)
		f = initForm()
		f.Licences.Rules = typed
		check("--licence", typed, refused, f)
		f = initForm()
		f.Licences.Presets = typed
		check("--presets-licence", typed, refused, f)
	}
	for typed, refused := range docs {
		f := initForm()
		f.DocsURL = typed
		check("--docs-url", typed, refused, f)
	}
}

// TestInitLeavesALineThatGivesATableCRLFAndSaysSo: a held eol=crlf line is
// kept, no eol=lf line is added after it, and the plan names the pattern.
func TestInitLeavesALineThatGivesATableCRLFAndSaysSo(t *testing.T) {
	t.Parallel()
	w, root := initWorldWith(t, map[string]string{".gitattributes": "*.jsonl text eol=crlf\n"})
	out := newInit(t, w, root, initForm()).Apply(t.Context(), "")
	if out.Word != model.Done {
		t.Fatalf("outcome = %+v", out)
	}
	got, _ := w.File(root, ".gitattributes")
	if strings.Contains(got, "\n/*.jsonl text eol=lf\n") || !strings.Contains(got, "/rulebook.json text eol=lf") {
		t.Errorf(".gitattributes = %q", got)
	}
	said := ""
	for _, s := range out.Plan.Sections {
		said += strings.Join(s.Lines, "\n")
	}
	if !strings.Contains(said, "gives eol=crlf to /*.jsonl") {
		t.Errorf("the plan says %q", said)
	}
}
