package release_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// own is a declaration of the rulebook's own artifact, with tests, by alex.
func own(name string) model.Checker {
	return model.Checker{Format: 3, Name: name, Tool: "golangci-lint", Publisher: "alex", Tests: "testdata", Licence: "Apache-2.0"}
}

// files are an artifact's files: its declaration and one test.
func files(body string) []model.File {
	return []model.File{{Path: "testdata/README.md", Data: []byte("a test\n")}, {Path: "checker.yaml", Data: []byte(body)}}
}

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

// clean is an artifact that passes every check of strict: tests, a listed
// publisher, and a review at the digest of its files by another owner.
func clean(t *testing.T) release.CheckerInputs {
	t.Helper()
	d, err := release.CodeDigest(files("name: wrapcheck-plugin\n"))
	if err != nil {
		t.Fatal(err)
	}
	return release.CheckerInputs{
		Declared:   []model.Checker{own("wrapcheck-plugin")},
		Files:      map[string][]model.File{"wrapcheck-plugin": files("name: wrapcheck-plugin\n")},
		Governance: strict(),
		Owners:     owners(),
		History:    []model.HistoryEntry{reviewOf("wrapcheck-plugin", "sam", d)},
	}
}

// TestCheckerCodeIsRefusedWithItsNamedReason: each plant refuses the
// artifact naming its reason, and the clean control passes with its digest
// and its reviewer.
func TestCheckerCodeIsRefusedWithItsNamedReason(t *testing.T) {
	t.Parallel()
	got, refused := release.CheckerCode(clean(t))
	if len(refused) > 0 || len(got) != 1 || !release.IsDigest(got[0].Digest) || !slices.Equal(got[0].ReviewedBy, []string{"sam"}) || !got[0].TestsPresent {
		t.Fatalf("control: the clean artifact gave %+v, refused %v; want it listed, reviewed by sam, with tests", got, refused)
	}
	plants := []struct {
		name  string
		plant func(*release.CheckerInputs)
		why   string
	}{
		{"no tests", func(in *release.CheckerInputs) { in.Declared[0].Tests = "" }, "it has no tests"},
		{"no review under a second reviewer", func(in *release.CheckerInputs) { in.History = nil }, "requires a second reviewer"},
		{"a review of other bytes", func(in *release.CheckerInputs) {
			in.Files["wrapcheck-plugin"] = files("name: wrapcheck-plugin\nchanged: true\n")
		}, "requires a second reviewer"},
		{"a review of another artifact", func(in *release.CheckerInputs) { in.History[0].Entity = "checker:other" }, "requires a second reviewer"},
		{"a review that is another kind", func(in *release.CheckerInputs) { in.History[0].Kind = "promote" }, "requires a second reviewer"},
		{"a publisher the governance does not name", func(in *release.CheckerInputs) { in.Declared[0].Publisher = "box" }, "not among the governance's checker publishers"},
		{"a governance that names no publisher", func(in *release.CheckerInputs) { in.Governance.CheckerPublishers = nil }, "not among the governance's checker publishers"},
		{"no files", func(in *release.CheckerInputs) { in.Files = nil }, "no files to digest"},
	}
	for _, p := range plants {
		in := clean(t)
		p.plant(&in)
		_, refused := release.CheckerCode(in)
		if !slices.ContainsFunc(refused, func(r model.BundleRefusal) bool {
			return r.Subject == "checker code wrapcheck-plugin" && strings.Contains(r.Why, p.why)
		}) {
			t.Errorf("%s: refused %v; want checker code wrapcheck-plugin refused with %q", p.name, refused, p.why)
		}
	}
	// a governance that requires no second reviewer takes the artifact with
	// none recorded
	in := clean(t)
	in.Governance.CheckerSecondReviewer, in.History = false, nil
	if _, refused := release.CheckerCode(in); len(refused) > 0 {
		t.Errorf("no second reviewer required: refused %v; want none", refused)
	}
}

// TestAParentsArtifactIsListedByReferenceAtItsDigest: an artifact declared
// from the parent is listed under its own name and publisher at the digest
// the parent gives, from no files of this rulebook, and is refused where the
// parent gives no digest or does not carry it. Control: the parent's digest
// is the record's.
func TestAParentsArtifactIsListedByReferenceAtItsDigest(t *testing.T) {
	t.Parallel()
	parent := "sha256:" + strings.Repeat("ab", 32)
	ref := model.Checker{Format: 3, Name: "errcheck-policy", Tool: "golangci-lint", Publisher: "box", From: "base-rules"}
	in := func(carried []model.CheckerArtifact) release.CheckerInputs {
		return release.CheckerInputs{
			Declared:   []model.Checker{ref},
			Carried:    map[string][]model.CheckerArtifact{"base-rules": carried},
			Governance: strict(),
		}
	}
	got, refused := release.CheckerCode(in([]model.CheckerArtifact{{Name: "errcheck-policy", Publisher: "box", Tool: "golangci-lint", Digest: parent}}))
	if len(refused) > 0 || len(got) != 1 || got[0].Digest != parent || got[0].From != "base-rules" || got[0].Publisher != "box" {
		t.Fatalf("control: the parent's artifact gave %+v, refused %v; want it at %s from base-rules, by box", got, refused, parent)
	}
	for name, carried := range map[string][]model.CheckerArtifact{
		"no digest":         {{Name: "errcheck-policy", Publisher: "box"}},
		"not a digest":      {{Name: "errcheck-policy", Publisher: "box", Digest: "errcheck-policy"}},
		"not carried":       nil,
		"another publisher": {{Name: "errcheck-policy", Publisher: "alex", Digest: parent}},
	} {
		got, refused := release.CheckerCode(in(carried))
		if len(refused) != 1 || !strings.Contains(refused[0].Why, "cannot say which code") || got[0].Digest != "" {
			t.Errorf("%s: gave %+v, refused %v; want it refused, at no digest", name, got, refused)
		}
	}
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

// TestTheBundleAloneIsJudgedAgainOverItsCheckerCode: the records and the
// declarations a bundle holds are judged as CheckerCode judges the files, so a
// list of refusals handed with the bundle is never the only judge. Control:
// the records CheckerCode lists are passed. Each plant is a bundle a caller
// could hand in with no refusal, and is refused naming the artifact.
func TestTheBundleAloneIsJudgedAgainOverItsCheckerCode(t *testing.T) {
	t.Parallel()
	bundleOf := func(in release.CheckerInputs) model.Bundle {
		code, _ := release.CheckerCode(in)
		return model.Bundle{Checkers: in.Declared, Code: code, Book: model.Book{Identity: model.RulebookIdentity{Governance: in.Governance, Owners: in.Owners}, History: in.History}}
	}
	if refused := release.RecheckCode(bundleOf(clean(t))); len(refused) > 0 {
		t.Fatalf("control: the clean bundle is refused %v; want none", refused)
	}
	plants := []struct {
		name  string
		plant func(*model.Bundle)
		why   string
	}{
		{"no tests named", func(b *model.Bundle) { b.Checkers[0].Tests = "" }, "it has no tests"},
		{"a record that claims tests", func(b *model.Bundle) { b.Checkers[0].Tests = "" }, "its record says tests or reviewers"},
		{"no review recorded", func(b *model.Bundle) { b.Book.History = nil }, "requires a second reviewer"},
		{"a reviewer the history does not record", func(b *model.Bundle) { b.Code[0].ReviewedBy = []string{"alex", "box"} }, "its record says tests or reviewers"},
		{"a publisher the governance does not name", func(b *model.Bundle) { b.Book.Identity.Governance.CheckerPublishers = nil }, "not among the governance's checker publishers"},
		{"a record of another publisher", func(b *model.Bundle) { b.Code[0].Publisher = "box" }, "other than its declaration's"},
		{"a digest that is not one", func(b *model.Bundle) { b.Code[0].Digest = "abc" }, "gives no digest"},
		{"a declaration with no record", func(b *model.Bundle) { b.Code = nil }, "lists no code for it"},
		{"a record with no declaration", func(b *model.Bundle) { b.Checkers = nil }, "lists code no declaration names"},
	}
	for _, p := range plants {
		b := bundleOf(clean(t))
		p.plant(&b)
		refused := release.RecheckCode(b)
		if !slices.ContainsFunc(refused, func(r model.BundleRefusal) bool {
			return strings.HasPrefix(r.Subject, "checker code wrapcheck-plugin") && strings.Contains(r.Why, p.why)
		}) {
			t.Errorf("%s: refused %v; want checker code wrapcheck-plugin refused with %q", p.name, refused, p.why)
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
	in := clean(t)
	d := string(in.History[0].Reviewed)
	rows := []model.CheckerRecord{{Name: "wrapcheck-plugin", Publisher: own("wrapcheck-plugin").Publisher, Digest: d, TestsPresent: true}}
	got, refused := release.RowCode(rows, strict(), owners(), in.History)
	if len(refused) > 0 || len(got) != 1 || !slices.Equal(got[0].ReviewedBy, []string{"sam"}) {
		t.Errorf("reviewed: listed %+v, refused %v; want it listed, reviewed by sam", got, refused)
	}
	if _, refused := release.RowCode(rows, model.Governance{CheckerPublishers: strict().CheckerPublishers}, nil, nil); len(refused) > 0 {
		t.Errorf("no second reviewer required: refused %v; want none", refused)
	}
	_, refused = release.RowCode(rows, strict(), owners(), nil)
	if len(refused) != 1 || refused[0].Subject != "checker code wrapcheck-plugin" ||
		!strings.Contains(refused[0].Why, "requires a second reviewer") || !strings.Contains(refused[0].Why, "cannot record a review") {
		t.Errorf("no review: refused %v; want it refused, saying a review cannot be recorded", refused)
	}
	unnamed := strict()
	unnamed.CheckerPublishers = nil
	_, refused = release.RowCode(rows, unnamed, owners(), in.History)
	if len(refused) != 1 || !strings.Contains(refused[0].Why, "not among the governance's checker publishers") {
		t.Errorf("unnamed publisher: refused %v; want it refused for its publisher", refused)
	}
	untested := slices.Clone(rows)
	untested[0].TestsPresent = false
	_, refused = release.RowCode(untested, strict(), owners(), in.History)
	if len(refused) != 1 || !strings.Contains(refused[0].Why, "it has no tests") {
		t.Errorf("no tests: refused %v; want it refused for its tests", refused)
	}
}

// TestAReviewCountsOnlyByAnotherOwner: under a second reviewer, a review by
// the publisher or by no owner of the rulebook is refused, saying which, and
// one by another owner is taken, beside either; for a row and for a declared
// artifact alike. The record lists every name.
func TestAReviewCountsOnlyByAnotherOwner(t *testing.T) {
	t.Parallel()
	in := clean(t)
	d := string(in.History[0].Reviewed)
	rows := []model.CheckerRecord{{Name: "wrapcheck-plugin", Publisher: "alex", Digest: d, TestsPresent: true}}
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
		declared := in
		declared.History = history
		built, fromRow := release.RowCode(rows, strict(), owners(), history)
		own, fromDeclaration := release.CheckerCode(declared)
		for kind, got := range map[string]struct {
			code    []model.CheckerRecord
			refused []model.BundleRefusal
		}{"row": {built, fromRow}, "declared": {own, fromDeclaration}} {
			if len(got.code) != 1 || !slices.Equal(got.code[0].ReviewedBy, c.by) {
				t.Errorf("%s, %s: listed %+v; want every name %v", kind, c.name, got.code, c.by)
			}
			if c.why == "" && len(got.refused) != 0 {
				t.Errorf("%s, %s: refused %v; want it taken", kind, c.name, got.refused)
			}
			if c.why != "" && (len(got.refused) != 1 || !strings.Contains(got.refused[0].Why, c.why)) {
				t.Errorf("%s, %s: refused %v; want it refused: %s", kind, c.name, got.refused, c.why)
			}
		}
	}
}
