package coreapi_test

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
)

func shippedCounting(t *testing.T) []coreapi.Counting {
	t.Helper()
	data, err := os.ReadFile("../../host/assets/audit/readers.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return coreapi.Countings(readersFrom(t, string(data)).Rows)
}

// TestAFilePastTheCapIsCountedLineByLine: a large file in the work tree that
// only an ignore comment's form reads is counted, so a new one past the cap is
// found. One past it at the merge base cannot be read there, and ends the run
// not ready where it holds a comment now. Planted failures: the past-cap row
// for the work tree's file; a word lost where two pieces of a long line meet.
func TestAFilePastTheCapIsCountedLineByLine(t *testing.T) {
	t.Parallel()
	word := "gitleaks:" + "allow"
	long := strings.Repeat("a", 9<<20)
	for _, tc := range []struct {
		name, base, work string
		want             int
		halts            bool
	}{
		{"unchanged", long + word, long + word, 0, false},
		{"a new one at the end of one line", "a", long + word, 1, false},
		{"a new one, small to large", word, word + "\n" + long + word, 1, false},
		{"large at the base and changed", long + word, long + word + "\n", 0, true},
		{"large at the base, small now with a comment", long + word, word, 0, true},
		{"large at the base, small now with none", long + word, "a", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a := pairAudit(t, map[string]string{"a.json": tc.base}, map[string]string{"a.json": tc.work})
			a.Counting = shippedCounting(t)
			r := coreapi.CheckRepo(context.Background(), a)
			got := 0
			for _, f := range r.Findings {
				if f.Key == audit.KeyDirective {
					got++
				}
			}
			halting := (model.ProjectCheck{NotChecked: r.Unjudged}).Unjudged()
			if got != tc.want || (len(halting) != 0) != tc.halts {
				t.Errorf("%d findings and %v, want %d findings, halting %v", got, halting, tc.want, tc.halts)
			}
		})
	}
}

// TestAWordAcrossTwoPiecesIsFoundOnce: wherever a long line is cut, one word
// is one, and a block's opening holds on to its word over the cut and over
// lines. Planted failures: no overlap, and an overlap counted twice.
func TestAWordAcrossTwoPiecesIsFoundOnce(t *testing.T) {
	t.Parallel()
	var counting []audit.Counting
	for _, c := range shippedCounting(t) {
		counting = append(counting, audit.Counting{Forms: c.Forms})
	}
	count := func(p, text string) []string {
		var got []string
		found, err := audit.CountForms(counting, p, strings.NewReader(text))
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range found {
			got = append(got, c.Kind)
		}
		slices.Sort(got)
		return got
	}
	for cut := 64<<10 - 40; cut <= 64<<10+4; cut++ {
		pad := strings.Repeat(".", cut)
		for p, text := range map[string]string{
			"a.json": pad + "gitleaks:" + "allow" + pad,
			"a.js":   pad + "/* eslint-disable */" + pad,
			"b.js":   pad + "/*" + strings.Repeat(" ", 600) + "\n\n  eslint-disable */",
			"c.ts":   pad + "/* @ts-ignore " + strings.Repeat(".", 600) + " */",
			"e.ts":   pad + "/* @ts-expect-error */",
		} {
			if got := count(p, text); len(got) != 1 {
				t.Fatalf("%s cut at %d: %v, want one", p, cut, got)
			}
		}
		if got := count("d.js", pad+"// eslint-disable-lines"); len(got) != 0 {
			t.Fatalf("a longer word cut at %d: %v, want none", cut, got)
		}
	}
}
