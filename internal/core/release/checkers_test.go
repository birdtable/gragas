package release_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// strict is a governance that names alex and requires a second reviewer.
func strict() model.Governance {
	return model.Governance{CheckerPublishers: []string{"alex"}, CheckerSecondReviewer: true}
}

// owners are the rulebook's: alex, who publishes, and sam.
func owners() []string { return []string{"alex", "sam"} }

// reviewOf is a checker-review entry of name at the digest d, by who.
func reviewOf(name, who, d string) model.HistoryEntry {
	return model.HistoryEntry{Kind: model.CheckerReviewKind, Entity: "checker:" + name, Who: who, Reviewed: model.Digest(d)}
}

// clean is a built checker that passes every check of strict: tests, a listed
// publisher, and a review at its digest by another owner.
func clean(t *testing.T) ([]model.CheckerRecord, []model.HistoryEntry) {
	t.Helper()
	d, err := release.CodeDigest(files("name: wrapcheck-plugin\n"))
	if err != nil {
		t.Fatal(err)
	}
	return []model.CheckerRecord{{Name: "wrapcheck-plugin", Publisher: "alex", Digest: d, TestsPresent: true}},
		[]model.HistoryEntry{reviewOf("wrapcheck-plugin", "sam", d)}
}

// files are a checker's files: its declaration and one test.
func files(body string) []model.File {
	return []model.File{{Path: "testdata/README.md", Data: []byte("a test\n")}, {Path: "checker.yaml", Data: []byte(body)}}
}

// TestTheCodeDigestIsOfTheFilesAlone: the same files in another order are the
// same digest, and a changed byte, a renamed file or an added one is another.
func TestTheCodeDigestIsOfTheFilesAlone(t *testing.T) {
	t.Parallel()
	base := files("x\n")
	d, err := release.CodeDigest(base)
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := release.CodeDigest([]model.File{base[1], base[0]}); again != d {
		t.Errorf("control: the same files in another order are %s; want %s", again, d)
	}
	for name, other := range map[string][]model.File{
		"a changed byte": files("y\n"),
		"a renamed file": {base[0], {Path: "plugin.yaml", Data: base[1].Data}},
		"an added file":  append(files("x\n"), model.File{Path: "main.go"}),
	} {
		if o, err := release.CodeDigest(other); err != nil || o == d {
			t.Errorf("%s: digest %s, %v; want one other than %s", name, o, err, d)
		}
	}
	for name, bad := range map[string][]model.File{
		"two files of one path": append(files("x\n"), model.File{Path: "checker.yaml"}),
		"a path with a newline": {{Path: "a\nsha256:" + strings.Repeat("0", 64) + " b"}},
		"no files":              nil,
	} {
		if o, err := release.CodeDigest(bad); err == nil {
			t.Errorf("%s: digest %s; want it refused", name, o)
		}
	}
}

// TestABuiltCheckerWithNoReviewIsRefusedWhereOneIsRequired: a row of
// checkers.jsonl is refused with no review at its digest under a second
// reviewer, with a publisher the governance does not name, or with no tests;
// with all three, it
// passes and lists who reviewed it.
func TestABuiltCheckerWithNoReviewIsRefusedWhereOneIsRequired(t *testing.T) {
	t.Parallel()
	rows, history := clean(t)
	got, refused := release.RowCode(rows, strict(), owners(), history)
	if len(refused) > 0 || len(got) != 1 || !release.IsDigest(got[0].Digest) || !slices.Equal(got[0].ReviewedBy, []string{"sam"}) {
		t.Errorf("reviewed: listed %+v, refused %v; want it listed, reviewed by sam", got, refused)
	}
	if _, refused := release.RowCode(rows, model.Governance{CheckerPublishers: strict().CheckerPublishers}, nil, nil); len(refused) > 0 {
		t.Errorf("no second reviewer required: refused %v; want none", refused)
	}
	_, refused = release.RowCode(rows, strict(), owners(), nil)
	if len(refused) != 1 || refused[0].Subject != "checker code wrapcheck-plugin" ||
		!strings.Contains(refused[0].Why, "requires a second reviewer") || !strings.Contains(refused[0].Why, "gragas release review ") {
		t.Errorf("no review: refused %v; want it refused, naming the command that records a review", refused)
	}
	other, err := release.CodeDigest(files("name: wrapcheck-plugin\nchanged: true\n"))
	if err != nil {
		t.Fatal(err)
	}
	for name, plant := range map[string]func([]model.CheckerRecord, []model.HistoryEntry){
		"a review of other bytes":       func(r []model.CheckerRecord, _ []model.HistoryEntry) { r[0].Digest = other },
		"a review of another artifact":  func(_ []model.CheckerRecord, h []model.HistoryEntry) { h[0].Entity = "checker:other" },
		"a review that is another kind": func(_ []model.CheckerRecord, h []model.HistoryEntry) { h[0].Kind = "promote" },
	} {
		r, h := slices.Clone(rows), slices.Clone(history)
		plant(r, h)
		_, refused = release.RowCode(r, strict(), owners(), h)
		if len(refused) != 1 || refused[0].Subject != "checker code wrapcheck-plugin" || !strings.Contains(refused[0].Why, "requires a second reviewer") {
			t.Errorf("%s: refused %v; want it refused for want of a second reviewer", name, refused)
		}
	}
	box := slices.Clone(rows)
	box[0].Publisher = "box"
	_, refused = release.RowCode(box, strict(), owners(), history)
	if len(refused) != 1 || !strings.Contains(refused[0].Why, "not among the governance's checker publishers") {
		t.Errorf("a publisher the governance does not name: refused %v; want it refused for its publisher", refused)
	}
	unnamed := strict()
	unnamed.CheckerPublishers = nil
	_, refused = release.RowCode(rows, unnamed, owners(), history)
	if len(refused) != 1 || !strings.Contains(refused[0].Why, "not among the governance's checker publishers") {
		t.Errorf("unnamed publisher: refused %v; want it refused for its publisher", refused)
	}
	untested := slices.Clone(rows)
	untested[0].TestsPresent = false
	_, refused = release.RowCode(untested, strict(), owners(), history)
	if len(refused) != 1 || !strings.Contains(refused[0].Why, "it has no tests") {
		t.Errorf("no tests: refused %v; want it refused for its tests", refused)
	}
}

// TestTheRefusalNamesTheFoldersTheReviewNeeds: the command the refusal gives
// names --go-analyzers where the row go-analyzers is there and --checkers where
// any other is, for each row alike. Planted: one line for every rulebook gives
// a command that is refused.
func TestTheRefusalNamesTheFoldersTheReviewNeeds(t *testing.T) {
	t.Parallel()
	const checkers, analyzers = " --checkers <folder>", " --go-analyzers <folder>"
	for name, c := range map[string]struct {
		rows    []string
		folders string
	}{
		"a checker alone":       {[]string{"no-loops"}, checkers},
		"the analyzers alone":   {[]string{release.GoAnalyzers}, analyzers},
		"a checker beside them": {[]string{release.GoAnalyzers, "no-loops"}, checkers + analyzers},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var rows []model.CheckerRecord
			for _, r := range c.rows {
				rows = append(rows, model.CheckerRecord{Name: r, Publisher: "alex", Digest: "sha256:1", TestsPresent: true})
			}
			_, refused := release.RowCode(rows, strict(), owners(), nil)
			if len(refused) != len(rows) {
				t.Fatalf("refused %v, want each of %v", refused, c.rows)
			}
			for i, r := range c.rows {
				if want := "gragas release review " + r + c.folders + " --reviewer <owner>"; !strings.HasSuffix(refused[i].Why, want) {
					t.Errorf("refused %q, want it to end in %q", refused[i].Why, want)
				}
			}
		})
	}
}

// TestAReviewCountsOnlyByAnotherOwner: under a second reviewer, a review by
// the publisher or by no owner of the rulebook is refused, saying which, and
// one by another owner is taken, beside either. The record lists every name.
func TestAReviewCountsOnlyByAnotherOwner(t *testing.T) {
	t.Parallel()
	rows, _ := clean(t)
	d := rows[0].Digest
	for _, c := range []struct {
		name string
		by   []string
		why  string
	}{
		{"the publisher's own", []string{"alex"}, "the one by alex is its publisher's own"},
		{"a stranger's", []string{"box"}, "the one by box is by no owner of the rulebook"},
		{"another owner's", []string{"sam"}, ""},
		{"another owner's after the publisher's", []string{"alex", "sam"}, ""},
	} {
		history := []model.HistoryEntry{}
		for _, who := range c.by {
			history = append(history, reviewOf("wrapcheck-plugin", who, d))
		}
		code, refused := release.RowCode(rows, strict(), owners(), history)
		if len(code) != 1 || !slices.Equal(code[0].ReviewedBy, c.by) {
			t.Errorf("%s: listed %+v; want every name %v", c.name, code, c.by)
		}
		if c.why == "" && len(refused) != 0 {
			t.Errorf("%s: refused %v; want it taken", c.name, refused)
		}
		if c.why != "" && (len(refused) != 1 || !strings.Contains(refused[0].Why, c.why)) {
			t.Errorf("%s: refused %v; want it refused: %s", c.name, refused, c.why)
		}
	}
}
