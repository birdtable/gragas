package release

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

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
