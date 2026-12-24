package coreapi_test

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// The page takes a binding as proven by link.ProvenQuery and the program by
// proof.Truths. This test holds Go's answer to the expected list of a shared
// case file, and a test of the command's holds the query's answer on the engine's
// store to the same list, so neither can change alone.

type provenFile struct {
	Cases []struct {
		Name     string `json:"name"`
		Bindings []struct {
			Tool  string `json:"tool"`
			Entry string `json:"entry"`
			Rung  int    `json:"rung"`
		} `json:"bindings"`
		Cells []struct {
			Binding int         `json:"binding"`
			Version string      `json:"version"`
			Rung    int         `json:"rung"`
			Result  model.Truth `json:"result"`
			// Changed says the cell was proven on the binding before it was
			// changed.
			Changed bool `json:"changed"`
		} `json:"cells"`
	} `json:"cases"`
	Sets []struct {
		Name   string          `json:"name"`
		Tested []model.Version `json:"tested"`
		Proven []string        `json:"proven"`
	} `json:"sets"`
}

// TestGoProvesTheBindingsTheSharedCasesName is Go's half.
// Risk: the page shows a rule as enforced by a binding nothing proves.
func TestGoProvesTheBindingsTheSharedCasesName(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("testdata/proven/cases.json")
	if err != nil {
		t.Fatalf("read the cases: %v", err)
	}
	var file provenFile
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatalf("read the cases: %v", err)
	}
	if len(file.Cases) == 0 || len(file.Sets) == 0 {
		t.Fatal("the file holds no case or no tested set")
	}
	for _, set := range file.Sets {
		t.Run(set.Name, func(t *testing.T) {
			t.Parallel()
			var book model.Book
			if len(set.Tested) > 0 {
				book.Identity.Tested = &model.Tested{Tools: set.Tested}
			}
			var cells []model.Cell
			for i, c := range file.Cases {
				rule := model.Rule{ID: model.RuleID(fmt.Sprintf("go.case.%d", i+1))}
				for _, b := range c.Bindings {
					rule.Bindings = append(rule.Bindings, model.Binding{
						Tool: b.Tool, Target: "go", Key: b.Entry, Rung: model.Rung(b.Rung), Severity: "error", RunPoint: "commit",
					})
				}
				book.Rules = append(book.Rules, rule)
				for _, cell := range c.Cells {
					b := rule.Bindings[cell.Binding]
					if cell.Changed {
						b.Severity = "warning"
					}
					cells = append(cells, model.Cell{Binding: proof.BindingText(b.Ref(rule.ID)), ToolVersion: cell.Version, Rung: cell.Rung, Result: cell.Result})
				}
			}
			proven, _ := link.StandingFacts(book.Rules, proof.Truths(book, cells), model.Chain{})
			got := []string{}
			for _, at := range proven {
				got = append(got, fmt.Sprint(at.Rule, " ", at.N))
			}
			slices.Sort(got)
			if !slices.Equal(got, set.Proven) {
				t.Errorf("Go proves %v, the cases name %v", got, set.Proven)
			}
		})
	}
}
