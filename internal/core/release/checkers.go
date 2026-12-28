package release

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// CheckerInputs are what a release's checker code records are made from, each
// read from the same load of the book.
type CheckerInputs struct {
	// Declared are the declarations the book holds: the rulebook's own, and
	// a parent's or an import's by reference.
	Declared []model.Checker
	// Files are the files of each of the rulebook's own artifacts, by name,
	// each path relative to the artifact's folder.
	Files map[string][]model.File
	// Carried is the checker code of the parent and of each import, by
	// rulebook name, as the fetch gives it.
	Carried map[string][]model.CheckerArtifact
	// Governance is the rulebook's governance: who may publish checker code,
	// and whether it needs a second reviewer.
	Governance model.Governance
	// Owners are the rulebook's owners; a review counts only by one of them.
	Owners []string
	// History is the book's history, which holds the reviews.
	History []model.HistoryEntry
}

// CheckerCode is each artifact as the release lists it, by name, and what the
// release is refused over (S23). The rulebook's own artifact is digested from
// its files and refused when its declaration names no tests, when its
// publisher is not one the governance names, or when the governance requires
// a second reviewer and no owner but its publisher is recorded as having
// reviewed it at that digest. A review of other bytes counts for nothing, so
// changed code needs a review of its own. A parent's or an import's artifact
// is listed by reference at the digest its own rulebook gives, and nothing of
// it is copied; one with no digest is refused, since the release could not say
// which code a consumer's tools would load. It reads no file: the files are an
// argument.
func CheckerCode(in CheckerInputs) ([]model.CheckerRecord, []model.BundleRefusal) {
	var out []model.CheckerRecord
	var refused []model.BundleRefusal
	refuse := func(name, format string, a ...any) {
		refused = append(refused, model.BundleRefusal{Subject: "checker code " + name, Why: fmt.Sprintf(format, a...)})
	}
	for _, c := range in.Declared {
		r := model.CheckerRecord{Name: c.Name, Publisher: c.Publisher, Tool: c.Tool, Licence: c.Licence, From: c.From}
		if c.From != "" {
			a, ok := carriedAs(in.Carried[c.From], c)
			switch {
			case !ok:
				refuse(c.Name, "the rulebook %s it is declared from does not carry it under the publisher %s, so the release cannot say which code a consumer's tools would load", c.From, c.Publisher)
			case !IsDigest(a.Digest):
				refuse(c.Name, "the rulebook %s gives no digest for it, so the release cannot say which code a consumer's tools would load", c.From)
			default:
				r.Digest = a.Digest
			}
			out = append(out, r)
			continue
		}
		d, err := CodeDigest(in.Files[c.Name])
		if err != nil {
			refuse(c.Name, "%v", err)
		}
		r.Digest, r.TestsPresent = d, c.Tests != ""
		r.ReviewedBy = ReviewersOf(in.History, c.Name, d)
		for _, why := range ownWhys(c, d, in.Governance, in.Owners, r.ReviewedBy) {
			refuse(c.Name, "%s", why)
		}
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b model.CheckerRecord) int { return strings.Compare(a.Name, b.Name) })
	return out, refused
}

// carriedAs is the artifact of carried that c declares: the one of its name
// and publisher.
func carriedAs(carried []model.CheckerArtifact, c model.Checker) (model.CheckerArtifact, bool) {
	i := slices.IndexFunc(carried, func(a model.CheckerArtifact) bool { return a.Name == c.Name && a.Publisher == c.Publisher })
	if i < 0 {
		return model.CheckerArtifact{}, false
	}
	return carried[i], true
}

// ReviewersOf are the people the history records as having reviewed the
// artifact name at the digest d, each once, in the order of the history.
func ReviewersOf(history []model.HistoryEntry, name, d string) []string {
	var out []string
	for _, h := range history {
		if h.Kind == model.CheckerReviewKind && h.Entity == "checker:"+name && string(h.Reviewed) == d && d != "" && !slices.Contains(out, h.Who) {
			out = append(out, h.Who)
		}
	}
	return out
}

// unnamedPublisher is the reason code of a publisher the governance does not
// name is refused.
func unnamedPublisher(publisher string) string {
	return fmt.Sprintf("its publisher %s is not among the governance's checker publishers", publisher)
}

// ReviewerFault is why a review by who counts for nothing, "" where it counts:
// who is an owner of the rulebook and not the checker's publisher, letter for
// letter.
func ReviewerFault(who, publisher string, owners []string) string {
	switch {
	case who == publisher:
		return "is its publisher's own"
	case !slices.Contains(owners, who):
		return "is by no owner of the rulebook"
	}
	return ""
}

// unreviewed is the reason the code of publisher at the digest d is refused for want of a second reviewer, "" where one of reviewers
// is one. Of each other it says why it doesn't count. It names the review that
// is missing and then record, how one is recorded.
func unreviewed(d, publisher string, owners, reviewers []string, record string) string {
	counted := ""
	var not []string
	for _, who := range reviewers {
		why := ReviewerFault(who, publisher, owners)
		if why == "" {
			return ""
		}
		not = append(not, "the one by "+who+" "+why)
	}
	if len(not) > 0 {
		counted = " that counts (" + strings.Join(not, "; ") + ")"
	}
	return fmt.Sprintf("no review%s is recorded of its files at %s, and the governance requires a second reviewer, an owner who is not its publisher: %s", counted, d, record)
}

// GoAnalyzers is the name of the row of checkers.jsonl whose files are the
// folder --go-analyzers names, and not one below the folder of --checkers.
const GoAnalyzers = "go-analyzers"

// byCommand is how the review of the checker name, one of rows, is recorded in a
// rulebook kept in tables: with each folder that rows need, as their release
// needs it.
func byCommand(name string, rows []model.CheckerRecord) string {
	analyzers := func(r model.CheckerRecord) bool { return r.Name == GoAnalyzers }
	folders := ""
	if slices.ContainsFunc(rows, func(r model.CheckerRecord) bool { return !analyzers(r) }) {
		folders += " --checkers <folder>"
	}
	if slices.ContainsFunc(rows, analyzers) {
		folders += " --go-analyzers <folder>"
	}
	return "that owner reads the files, then records it with gragas release review " + name + folders + " --reviewer <owner>"
}

// byHand is how a review is recorded in a rulebook with a checker.yaml a folder,
// which gragas release review does not write to.
const byHand = "that owner reads the files, then adds the " + model.CheckerReviewKind + " entry to history.jsonl"

// RowCode is each record of a built checker, one for each row of a rulebook's
// checkers.jsonl whether or not the book declares that checker too, with who the history records as
// having reviewed it at its digest, and what the release is refused over:
// no tests, a publisher the governance does not name, and no reviewer where
// it requires a second one: one of owners who is not the publisher.
// TestsPresent is as the caller read it.
func RowCode(rows []model.CheckerRecord, gov model.Governance, owners []string, history []model.HistoryEntry) ([]model.CheckerRecord, []model.BundleRefusal) {
	var out []model.CheckerRecord
	var refused []model.BundleRefusal
	for _, r := range rows {
		r.ReviewedBy = ReviewersOf(history, r.Name, r.Digest)
		if !r.TestsPresent {
			refused = append(refused, model.BundleRefusal{Subject: "checker code " + r.Name, Why: "it has no tests: its row of checkers.jsonl names, by the key tests, no path that holds a committed file with something in it"})
		}
		if !slices.Contains(gov.CheckerPublishers, r.Publisher) {
			refused = append(refused, model.BundleRefusal{Subject: "checker code " + r.Name, Why: unnamedPublisher(r.Publisher)})
		}
		if why := unreviewed(r.Digest, r.Publisher, owners, r.ReviewedBy, byCommand(r.Name, rows)); gov.CheckerSecondReviewer && why != "" {
			refused = append(refused, model.BundleRefusal{Subject: "checker code " + r.Name, Why: why})
		}
		out = append(out, r)
	}
	return out, refused
}

// ownWhys are the reasons the rulebook's own artifact c, at the digest d and
// reviewed by reviewers, is refused: no tests named, a publisher the
// governance does not name, and no second reviewer where it requires one.
func ownWhys(c model.Checker, d string, gov model.Governance, owners, reviewers []string) []string {
	var out []string
	if c.Tests == "" {
		out = append(out, "it has no tests: its declaration names none")
	}
	if !slices.Contains(gov.CheckerPublishers, c.Publisher) {
		out = append(out, unnamedPublisher(c.Publisher))
	}
	if why := unreviewed(d, c.Publisher, owners, reviewers, byHand); gov.CheckerSecondReviewer && why != "" {
		out = append(out, why)
	}
	return out
}

// CodeDigest is the digest of an artifact's files, each path relative to its
// folder: the digest, in the prefixed form, of one line per file, its bytes'
// digest and its path, sorted bytewise by path. The same files are the same
// digest from any folder. An artifact with no file, two files of one path, or
// a path a line could not hold as written, is refused.
func CodeDigest(files []model.File) (string, error) {
	lines := make([]codeLine, len(files))
	for i, f := range files {
		lines[i] = codeLine{path: f.Path, digest: digest.Prefixed(f.Data)}
	}
	return linesDigest(lines)
}

// IsDigest says d is a digest in the prefixed form: sha256: and 64 lowercase
// hex digits.
func IsDigest(d string) bool {
	hex, ok := strings.CutPrefix(d, digest.Prefix)
	return ok && isHex64(hex)
}

// lastField is why f cannot end a line of CodeDigest's: it is empty, holds a
// newline, or has a leading or trailing space.
func lastField(f string) error {
	switch {
	case f == "":
		return fmt.Errorf("it is empty")
	case strings.ContainsAny(f, "\n\r"):
		return fmt.Errorf("it holds a newline")
	case strings.TrimSpace(f) != f:
		return fmt.Errorf("it has a leading or trailing space")
	}
	return nil
}
