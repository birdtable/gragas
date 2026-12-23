package coreapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestCheckInARulebookHidesAListedName: the gate's findings, the proof's and
// the notices hide a listed name in each form check prints, and the word is the
// one of a run with no list. A book that holds a listed name is a validate
// finding and its grid is not judged, so the proof's row lists a word only the
// finding's own sentence holds.
//
// Risk: only validate's findings were masked. Planted: no maskBook.
func TestCheckInARulebookHidesAListedName(t *testing.T) {
	t.Parallel()
	gate := func(t *testing.T, list string) model.RulebookCheck {
		t.Helper()
		rules := strings.Replace(checkRules, "status: proposed", "status: active", 1)
		head := checkFiles(rules, "{\"n\":2}\n")
		w, root := checkWorld(t, checkRepo(checkFiles(rules, "{\"n\":1}\n"), head))
		w.Seed(checkRepoRoot, head)
		p := w.Ports()
		ask := coreapi.CheckAsk{Root: root, BaseRef: "origin/main",
			OpenHistory: func() (port.History, error) { return p.History, nil }}
		if list != "" {
			w.SeedOutside("/names", list)
			ask.NamesFile = "/names"
		}
		out, ref, err := coreapi.CheckRulebook(context.Background(), p, ask)
		if err != nil || ref != nil {
			t.Fatal(err, ref)
		}
		return out
	}
	proof := func(t *testing.T, list string) model.RulebookCheck {
		t.Helper()
		w, root := proofCheckWorld(t, proveRules(), func(text string, rung int) model.Cell {
			return model.Cell{Binding: text, ToolVersion: "2.5.0", Result: model.TruthFail, Rung: rung, Level: model.RunPair}
		})
		w.SeedOutside("/names", list)
		p := w.Ports()
		out, _, err := coreapi.CheckRulebook(context.Background(), p, coreapi.CheckAsk{Root: root, Contracts: p.Schema, NamesFile: "/names",
			OpenHistory: func() (port.History, error) { return p.History, nil }})
		if err != nil || len(out.Proof) == 0 {
			t.Fatal(err, out.Proof)
		}
		return out
	}
	plain := gate(t, "")
	if len(plain.Gate) == 0 || len(plain.Validation.Notices) == 0 {
		t.Fatalf("the world has no gate finding or notice: gate %d, notices %d", len(plain.Gate), len(plain.Validation.Notices))
	}
	for name, tc := range map[string]struct {
		out    model.RulebookCheck
		absent []string
	}{
		"gate and notices": {gate(t, "errors\nhistory\n"), []string{"go.errors", "history.jsonl", "rules/errors"}},
		"proof":            {proof(t, "caught\n"), []string{"caught"}},
	} {
		doc, err := json.Marshal(coreapi.CheckDoc(tc.out, 50))
		if err != nil {
			t.Fatal(err)
		}
		sarif, err := coreapi.CheckSARIF(tc.out, "1.0.0")
		if err != nil {
			t.Fatal(err)
		}
		// the screen's tables are drawn from these
		screen := fmt.Sprintf("%+v %+v %+v", tc.out.Gate, tc.out.Proof, tc.out.Validation.Notices)
		for form, said := range map[string]string{"--json": string(doc), "--sarif": string(sarif), "screen": screen} {
			t.Run(name+" "+form, func(t *testing.T) {
				t.Parallel()
				for _, gone := range tc.absent {
					if i := strings.Index(said, gone); i >= 0 {
						t.Errorf("%q is said: ...%s...", gone, said[max(0, i-200):min(len(said), i+80)])
					}
				}
			})
		}
	}
	if got := gate(t, "errors\nhistory\n").Word(); got != plain.Word() {
		t.Errorf("word %s with a list, %s with none", got, plain.Word())
	}
}

// TestCheckInARulebookHidesAListedNameWithNoRulebook: the gate's finding for a
// removed rulebook holds the merge base's path, which takes the list too.
//
// Risk: the finding is returned before the list is read.
func TestCheckInARulebookHidesAListedNameWithNoRulebook(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.SeedSchemas(allSchemas()...)
	w.Instant(time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC))
	none := map[string]string{"go.mod": "module example\n"}
	root := w.Seed(checkRepoRoot, none)
	w.SeedRepo(root, checkRepo(checkFiles(checkRules, ""), none))
	w.SeedOutside("/names", "book\n")
	p := w.Ports()
	out, ref, err := coreapi.CheckRulebook(context.Background(), p, coreapi.CheckAsk{Root: root, BaseRef: "origin/main", NamesFile: "/names",
		OpenHistory: func() (port.History, error) { return p.History, nil }})
	if err != nil || ref != nil || len(out.Gate) != 1 {
		t.Fatal(err, ref, out.Gate)
	}
	saidNowhere(t, out, "book/")
}

// TestCheckInARulebookHidesAListedFolderAndRef: the rulebook's folder, the base
// ref and the path of each of validate's findings take the list.
//
// Risk: the load's mask leaves the folder, and two findings come after it.
func TestCheckInARulebookHidesAListedFolderAndRef(t *testing.T) {
	t.Parallel()
	files := checkFiles(checkRules, "")
	files["book/rulebook.yaml"] = bookIdentity + "explorer_url: \"https://example.invalid/#\"\n"
	r := checkRepo(files, nil)
	r.Heads["origin/quux"] = r.Heads["origin/main"]
	r.Bases[[2]string{"origin/quux", "HEAD"}] = checkBase
	w, root := checkWorld(t, r)
	w.Seed(checkRepoRoot, files)
	w.SeedOutside("/names", "book\nquux\n")
	p := w.Ports()
	out, ref, err := coreapi.CheckRulebook(context.Background(), p, coreapi.CheckAsk{Root: root, BaseRef: "origin/quux", NamesFile: "/names",
		OpenHistory: func() (port.History, error) { return p.History, nil }})
	if err != nil || ref != nil {
		t.Fatal(err, ref)
	}
	for _, says := range []string{"explorer_url holds"} {
		if !slices.ContainsFunc(out.Validation.Findings, func(f model.Finding) bool { return strings.Contains(f.Msg, says) }) {
			t.Fatalf("the world has no finding that %s: %+v", says, out.Validation.Findings)
		}
	}
	saidNowhere(t, out, "book/", "quux", `"dir":"book"`)
}

// TestCheckInARulebookHidesTheFolderOfAHandEditedTable: the finding of a table
// line edited by hand comes after the load's mask and takes the list too.
//
// Risk: its path starts with the rulebook's folder.
func TestCheckInARulebookHidesTheFolderOfAHandEditedTable(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.SeedSchemas(allSchemas()...)
	root := w.Seed(checkRepoRoot, map[string]string{"book/history.jsonl": "", "book/rulebook.jsonl": "{}\n",
		"book/" + contract.TableFiles()["tag_matchers"]: "{ \"a\": 1}\n"})
	w.SeedOutside("/names", "book\n")
	p := w.Ports()
	p.Store = storeOfNoRows(contract.Tables())
	// with no base ref the gate refuses, after validate's findings are there
	out, _, err := coreapi.CheckRulebook(context.Background(), p, coreapi.CheckAsk{Root: root, NamesFile: "/names",
		OpenHistory: func() (port.History, error) { return p.History, nil }})
	if err != nil || !slices.ContainsFunc(out.Validation.Findings, func(f model.Finding) bool { return strings.Contains(f.Msg, "edited by hand") }) {
		t.Fatal(err, out.Validation.Findings)
	}
	saidNowhere(t, out, "book/", `"dir":"book"`)
}

// saidNowhere fails where the document or the SARIF of out says any of gone.
func saidNowhere(t *testing.T, out model.RulebookCheck, gone ...string) {
	t.Helper()
	doc, err := json.Marshal(coreapi.CheckDoc(out, 50))
	if err != nil {
		t.Fatal(err)
	}
	sarif, err := coreapi.CheckSARIF(out, "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	for form, said := range map[string]string{"--json": string(doc), "--sarif": string(sarif), "screen": fmt.Sprintf("%+v %+v", out.Gate, out.BaseRef)} {
		for _, g := range gone {
			if i := strings.Index(said, g); i >= 0 {
				t.Errorf("%s says %q: ...%s...", form, g, said[max(0, i-150):min(len(said), i+60)])
			}
		}
	}
}

// TestCheckInARulebookHidesAListedNameInWhatIsNotAvailable: a value check
// could not compare names the tool and says why, and both take the list.
//
// Risk: the list reaches the findings and the notices and not these rows.
// Planted: no loop over Unavailable.
func TestCheckInARulebookHidesAListedNameInWhatIsNotAvailable(t *testing.T) {
	t.Parallel()
	grid := provedGrid(t, proveRules(), nil)
	pw := newProveWorldServing(t, "lint-b", proveRules(), map[string]string{proveGrid: grid})
	pw.w.SeedOutside("/names", "serves\n")
	p := pw.w.Ports()
	out, _, err := coreapi.CheckRulebook(context.Background(), p, coreapi.CheckAsk{Root: pw.root, Contracts: p.Schema, NamesFile: "/names",
		OpenHistory: func() (port.History, error) { return p.History, nil }})
	if err != nil || !slices.ContainsFunc(out.Unavailable, func(u model.Unavailable) bool { return strings.HasPrefix(u.Name, "the age of ") }) {
		t.Fatal(err, out.Unavailable)
	}
	doc, err := json.Marshal(coreapi.CheckDoc(out, 50).NotAvailable)
	if err != nil {
		t.Fatal(err)
	}
	// the screen's list is drawn from these
	for form, said := range map[string]string{"--json": string(doc), "screen": fmt.Sprintf("%+v", out.Unavailable)} {
		if strings.Contains(said, "serves") {
			t.Errorf("%s says %q: %s", form, "serves", said)
		}
	}
}

// TestCheckInARulebookSaysTheListDidNotRunWithNoRulebook: with no rulebook in
// the working folder, a list that is not there is a notice, as with one.
//
// Risk: the names check is off and nothing says so.
func TestCheckInARulebookSaysTheListDidNotRunWithNoRulebook(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.SeedSchemas(allSchemas()...)
	w.Instant(time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC))
	none := map[string]string{"go.mod": "module example\n"}
	root := w.Seed(checkRepoRoot, none)
	w.SeedRepo(root, checkRepo(checkFiles(checkRules, ""), none))
	p := w.Ports()
	out, ref, err := coreapi.CheckRulebook(context.Background(), p, coreapi.CheckAsk{Root: root, BaseRef: "origin/main", NamesFile: "/nowhere",
		OpenHistory: func() (port.History, error) { return p.History, nil }})
	if err != nil || ref != nil {
		t.Fatal(err, ref)
	}
	if !slices.ContainsFunc(out.Validation.Notices, func(n model.Notice) bool { return strings.Contains(n.Msg, "names check did not run") }) {
		t.Errorf("notices %+v; want one that the names check did not run", out.Validation.Notices)
	}
}
