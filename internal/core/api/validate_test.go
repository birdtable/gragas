package coreapi_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

func validateSchemas() []string {
	return []string{"v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json"}
}

func validateWorld(t *testing.T, files map[string]string) (*porttest.World, model.Root) {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedSchemas(validateSchemas()...)
	w.ReadTables(coreapi.LoadQueries())
	return w, w.Seed("repo", files)
}

// goodTables is a small book that loads with no finding.
func goodTables(t *testing.T) map[string]string {
	t.Helper()
	return canonicalTables(t, tableBook(""))
}

// canonicalTables is files with its lines in the form gragas writes.
func canonicalTables(t *testing.T, files map[string]string) map[string]string {
	t.Helper()
	w := porttest.NewWorld(t)
	plan, err := coreapi.PlanTableRewrite(context.Background(), w.Ports(), w.Seed("/book", files))
	if err != nil {
		t.Fatal(err)
	}
	for _, write := range plan.Writes {
		files[write.Path] = string(write.Data)
	}
	return files
}

// ruleFile is where goodTables keeps its rules.
const ruleFile = "language/go/rules/errors.jsonl"

// thirdLineByHand is goodTables with two more rules, the third line of the rule
// file edited by hand.
func thirdLineByHand(t *testing.T) map[string]string {
	t.Helper()
	files := canonicalTables(t, tableBook("", func(b *model.Book) {
		for _, id := range []model.RuleID{"go.errors.2", "go.errors.3"} {
			rule := b.Rules[0]
			rule.ID = id
			b.Rules = append(b.Rules, rule)
		}
	}))
	at := strings.LastIndex(files[ruleFile], `{"id"`)
	files[ruleFile] = files[ruleFile][:at] + "{ " + files[ruleFile][at+1:]
	return files
}

// TestValidateOfAGoodBookIsDoneWithItsRuleCount: no finding, the rules counted.
func TestValidateOfAGoodBookIsDoneWithItsRuleCount(t *testing.T) {
	t.Parallel()
	w, root := validateWorld(t, goodTables(t))
	v, err := coreapi.Validate(context.Background(), w.Ports(), root, "")
	if err != nil || len(v.Findings) != 0 || v.Rules != 1 || v.Word() != model.Done {
		t.Fatalf("Validate = %+v, %v", v, err)
	}
}

// TestValidateListsAFindingWithItsFileAndLineAndEndsFindings: a notice beside
// it never changes the word, a finding always does.
func TestValidateListsAFindingWithItsFileAndLineAndEndsFindings(t *testing.T) {
	t.Parallel()
	files := thirdLineByHand(t)
	w, root := validateWorld(t, files)
	v, err := coreapi.Validate(context.Background(), w.Ports(), root, "")
	if err != nil || len(v.Findings) != 1 || v.Findings[0].Entity != ruleFile+":3" || v.Word() != model.Findings {
		t.Fatalf("Validate = %+v, %v", v, err)
	}
	if len(v.Notices) == 0 {
		t.Error("the names check that did not run is a notice, and none was listed")
	}
}

// TestValidateListsAProjectSettingThereIsNot: a rulebook that is a project
// too has its settings file held to the settings there are.
func TestValidateListsAProjectSettingThereIsNot(t *testing.T) {
	t.Parallel()
	files := goodTables(t)
	files[".gragas/settings.json"] = `{"size_gaurd_tokens":1}` + "\n"
	w, root := validateWorld(t, files)
	v, err := coreapi.Validate(context.Background(), w.Ports(), root, "")
	if err != nil || len(v.Findings) != 1 || v.Findings[0].File != ".gragas/settings.json" || !strings.Contains(v.Findings[0].Msg, `"size_gaurd_tokens"`) || v.Word() != model.Findings {
		t.Fatalf("Validate = %+v, %v", v, err)
	}
}

// TestValidateHidesAListedNameInASettingsFinding: the finding quotes a name of
// the project's settings file, which may be one of the list. Planted: the
// settings findings appended as they were read.
// Risk: validate prints what every other command hides.
func TestValidateHidesAListedNameInASettingsFinding(t *testing.T) {
	t.Parallel()
	files := goodTables(t)
	files[".gragas/settings.json"] = `{"alex":1}` + "\n"
	w, root := validateWorld(t, files)
	w.SeedOutside("/work/scratch/names.txt", "# stand-in list\n\\balex\\b\n")
	v, err := coreapi.Validate(context.Background(), w.Ports(), root, "/work/scratch/names.txt")
	if err != nil || len(v.Findings) != 1 || strings.Contains(v.Findings[0].Msg+v.Findings[0].Entity, "alex") {
		t.Fatalf("Validate = %+v, %v", v, err)
	}
}

// TestValidateEndsNotReadyOnAnOpenRunNamingJournalRecover: a run that never
// closed is refused before any file is read. Planted failure: Validate not
// asking the journal.
func TestValidateEndsNotReadyOnAnOpenRunNamingJournalRecover(t *testing.T) {
	t.Parallel()
	j := newJournalWorld(t, goodTables(t))
	j.w.SeedSchemas(validateSchemas()...)
	j.w.ReadTables(coreapi.LoadQueries())
	j.openRun()
	_, err := coreapi.Validate(context.Background(), j.ports, j.root, "")
	if !coreapi.IsOpenRecord(err) || !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), "run-open") {
		t.Fatalf("err = %v; want the open record, not ready, naming the run", err)
	}
	j.recover()
	if _, err := coreapi.Validate(context.Background(), j.ports, j.root, ""); err != nil {
		t.Errorf("a closed run still refuses: %v", err)
	}
}

// TestValidateOfANewerFormatEndsNotReadyNamingBothVersions.
func TestValidateOfANewerFormatEndsNotReadyNamingBothVersions(t *testing.T) {
	t.Parallel()
	files := goodTables(t)
	files["rulebook.json"] = strings.Replace(files["rulebook.json"], `"contract":3`, `"contract":4`, 1)
	w, root := validateWorld(t, files)
	_, err := coreapi.Validate(context.Background(), w.Ports(), root, "")
	if !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), "format 4") || !strings.Contains(err.Error(), "format 3") {
		t.Fatalf("err = %v; want not ready naming both versions", err)
	}
}

// TestAValidationDocNeverCutsAListSilently: 200 findings show Limit of them,
// and the document carries the total, the shown count and the contract.
func TestAValidationDocNeverCutsAListSilently(t *testing.T) {
	t.Parallel()
	v := model.Validation{Rules: 3}
	for range 200 {
		v.Findings = append(v.Findings, model.Finding{Entity: "a.yaml:1", Msg: "m"})
	}
	d := coreapi.ValidationDoc(v, 50, "")
	if d.Total != 200 || d.Shown != 50 || len(d.Findings) != 50 || d.Word != "findings" || d.Contract != model.ContractVersion || d.Notices == nil {
		t.Errorf("doc = %+v", d)
	}
}

// TestValidateHidesAListedFolder: the rulebook's folder and the path of each
// finding take the list, in the pinned form too.
//
// Risk: the load masks its own findings, and the folder and a finding made
// after it say the listed name. Planted: v returned as validated made it.
func TestValidateHidesAListedFolder(t *testing.T) {
	t.Parallel()
	files := map[string]string{}
	for name, data := range goodTables(t) {
		files["quux/"+name] = data
	}
	maps.Copy(files, tableBook("quux/", func(b *model.Book) { b.Identity.ExplorerURL = "https://example.invalid/#" }))
	w, root := validateWorld(t, files)
	w.SeedOutside("/names", "quux\n")
	p := w.Ports()
	for form, validate := range map[string]func() (model.Validation, error){
		"validate": func() (model.Validation, error) {
			return coreapi.Validate(context.Background(), p, root, "/names")
		},
		"released": func() (model.Validation, error) {
			return coreapi.ValidateReleased(context.Background(), p, root, "/names", coreapi.Releases{})
		},
	} {
		v, err := validate()
		if err != nil || len(v.Findings) == 0 {
			t.Fatal(form, v, err)
		}
		if said := fmt.Sprintf("%s %+v", v.Dir, v.Findings); strings.Contains(said, "quux") {
			t.Errorf("%s says the folder: %s", form, said)
		}
	}
}
