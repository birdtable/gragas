package release

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// CheckerTable is the table of a release that lists its checker code, a row
// each folder of checkers/.
const CheckerTable = "checkers.jsonl"

// HeldCheckers holds the rows of a release's checker table to the files of
// the release, as its list gives them, and answers why they are refused, nil
// where they agree:
//   - a row's name, tool and rulebook are each one plain step of a path, its
//     publisher has the form model.PublisherName says, and no two rows have
//     one name;
//   - each row has its folder under checkers/, each folder there its row, and
//     no file lies straight under checkers/;
//   - the digest a row gives is the digest of the files of its folder.
//
// The digest is made from the list the release was held to, so no file is read
// and no folder walked a second time.
func HeldCheckers(rows []model.CheckerRecord, files []Entry) error {
	if err := CheckerRows(rows); err != nil {
		return err
	}
	code, err := checkerEntries(files)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, r := range rows {
		seen[r.Name] = true
		held, ok := code[r.Name]
		if !ok {
			return refuse(CheckerBad, "%s names the check %s, and the release holds no folder of it under %s/", CheckerTable, word(r.Name), model.CheckersDir)
		}
		d, err := listedDigest(held)
		if err != nil {
			return refuse(CheckerBad, "the check %s: %v", word(r.Name), err)
		}
		if r.Digest != d {
			return refuse(CheckerBad, "%s gives the check %s the digest %s, and its files have %s", CheckerTable, word(r.Name), cell(r.Digest), d)
		}
	}
	for _, e := range files {
		if name := checkerFolder(e.Path); name != "" && !seen[name] {
			return refuse(CheckerBad, "the release holds %s, and %s names no check %s", word(e.Path), CheckerTable, word(name))
		}
	}
	return nil
}

// CheckerRows is why the rows of a table of checker code are refused by their
// words alone, a rulebook's or a release's, nil where none is: HeldCheckers'
// first point.
func CheckerRows(rows []model.CheckerRecord) error {
	seen := map[string]bool{}
	for _, r := range rows {
		if err := checkerRow(r); err != nil {
			return err
		}
		if seen[r.Name] {
			return refuse(CheckerBad, "%s names the check %s twice", CheckerTable, word(r.Name))
		}
		seen[r.Name] = true
	}
	return nil
}

// stepWords says what plainStep takes.
const stepWords = "small letters, digits and hyphens, begins with no hyphen, and is no name a system keeps for a device"

// checkerRow is why the words of a row are refused, nil where none is.
func checkerRow(r model.CheckerRecord) error {
	switch {
	case !plainStep(r.Name):
		return refuse(CheckerBad, "%s names a check %s: a check's name is %s", CheckerTable, cell(r.Name), stepWords)
	case !plainStep(r.Tool):
		return refuse(CheckerBad, "%s gives the check %s the tool %s: a tool's name is %s", CheckerTable, cell(r.Name), cell(r.Tool), stepWords)
	case r.From != "" && !plainStep(r.From):
		return refuse(CheckerBad, "%s says the check %s is from %s: a rulebook's name is %s", CheckerTable, cell(r.Name), cell(r.From), stepWords)
	case !model.PublisherName(r.Publisher):
		return refuse(CheckerBad, "%s gives the check %s the publisher %s: a publisher's name is at most %d small letters, digits, dots, underscores and hyphens, after one @ or none, and begins with no hyphen or dot",
			CheckerTable, cell(r.Name), cell(r.Publisher), model.MostPublisherName)
	}
	return nil
}

// SaidCell is a cell of a row as a finding writes it out. A list or a mapping
// is not written: its words may tell a login together that no judge of one text
// sees. Nor is a text model.SecretFault refuses.
func SaidCell(s string) string {
	switch {
	case strings.HasPrefix(s, "[") || strings.HasPrefix(s, "{"):
		return "(a list or a mapping, not shown)"
	case model.SecretFault(s) != "":
		return "(not shown: it may hold a login)"
	}
	return s
}

// cell is SaidCell of s as a refusal names it.
func cell(s string) word { return word(SaidCell(s)) }

// plainStep is whether s is small ASCII letters, digits and hyphens, not
// beginning with a hyphen, and no device's name: one step of a path on every
// system, and no two of them one folder on any.
func plainStep(s string) bool {
	if s == "" || s[0] == '-' || model.DeviceName(s) {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}
	return true
}

// checkerFolder is the step under checkers/ that the file at lies below, ""
// for a file outside it.
func checkerFolder(at string) string {
	rest, ok := strings.CutPrefix(at, model.CheckersDir+"/")
	if !ok {
		return ""
	}
	name, _, _ := strings.Cut(rest, "/")
	return name
}

// checkerEntries are the files under checkers/, by the folder each lies in and
// with its path in it. A file straight under checkers/ belongs to no check, and
// a folder that some system reads as checkers/ under another spelling would be
// one there, so both are refused.
func checkerEntries(files []Entry) (map[string][]Entry, error) {
	out := map[string][]Entry{}
	for _, e := range files {
		top, rest, below := strings.Cut(e.Path, "/")
		if !model.SameName(top, model.CheckersDir) {
			continue
		}
		if top != model.CheckersDir {
			return nil, refuse(CheckerBad, "the release holds %s: a release's checks lie under %s/, spelled so", word(e.Path), model.CheckersDir)
		}
		name, in, deep := strings.Cut(rest, "/")
		if !below || !deep {
			return nil, refuse(CheckerBad, "the release holds %s, which belongs to no check: each lies in a folder of its own under %s/", word(e.Path), model.CheckersDir)
		}
		out[name] = append(out[name], Entry{Path: in, Digest: e.Digest})
	}
	return out, nil
}

// FolderDigest is the digest of the files of the check called name among files,
// a release's, "" where the release holds none.
func FolderDigest(name string, files []Entry) (string, error) {
	code, err := checkerEntries(files)
	if err != nil || len(code[name]) == 0 {
		return "", err
	}
	return listedDigest(code[name])
}

// listedDigest is CodeDigest of files whose digests a release's list gives,
// each path relative to its check's folder.
func listedDigest(files []Entry) (string, error) {
	lines := make([]codeLine, len(files))
	for i, e := range files {
		lines[i] = codeLine{path: e.Path, digest: digest.Prefix + e.Digest}
	}
	return linesDigest(lines)
}

// codeLine is one file of a check as its digest says it.
type codeLine struct{ path, digest string }

// linesDigest is the digest of a check whose files are lines, in any order.
func linesDigest(lines []codeLine) (string, error) {
	if len(lines) == 0 {
		return "", fmt.Errorf("it has no files to digest")
	}
	sorted := slices.Clone(lines)
	slices.SortFunc(sorted, func(a, b codeLine) int { return strings.Compare(a.path, b.path) })
	var b strings.Builder
	for i, l := range sorted {
		if i > 0 && l.path == sorted[i-1].path {
			return "", fmt.Errorf("it has two files at %s", model.ShownApart(l.path))
		}
		if err := lastField(l.path); err != nil {
			return "", fmt.Errorf("the path \"%s\": %w", model.ShownApart(l.path), err)
		}
		b.WriteString(l.digest + " " + l.path + "\n")
	}
	return digest.Prefixed([]byte(b.String())), nil
}
