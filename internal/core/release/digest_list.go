package release

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// DigestList is the digest list of a release, the file at ListPath: every file
// of its tag but the list itself, each by the lowercase hex of its sha256, in
// byte order of path, with the format and contract versions the release is
// written in. MarshalList writes it, and the content hash a parent's or an
// import's entry holds is the digest of those bytes. The list holds each path
// as the tag holds it and no time, so the same files are the same bytes from
// any folder and in any order. A checker code artifact is in it as its files
// under checkers/<name>/; its publisher, tests and reviews are the bundle's
// checker code, and a parent's or an import's artifact, never copied, is not
// a file of the tag.
//
// A release never writes a list its consumers cannot read, so it refuses,
// naming each, what ParseList or Fetch would: a path that leaves the tag, is
// not clean, or names the list or anything of .git; two files of one path; a
// file past MaxFile; more files than MaxEntries; a list past MaxList; and a
// format or contract version out of its form.
func DigestList(format int, contract string, files []model.File) (List, error) {
	var faults []string
	if _, err := formatLine("format " + strconv.Itoa(format)); err != nil {
		faults = append(faults, fmt.Sprintf("the format %d is not a whole number from 1", format))
	}
	if _, err := contractLine("contract " + contract); err != nil {
		faults = append(faults, fmt.Sprintf("the contract %q is not a version major.minor", clip(contract)))
	}
	if len(files) > MaxEntries {
		faults = append(faults, fmt.Sprintf("the release has %d files, over the %d a release may hold", len(files), MaxEntries))
	}
	sorted := slices.Clone(files)
	slices.SortStableFunc(sorted, func(a, b model.File) int { return strings.Compare(a.Path, b.Path) })
	l := List{Format: format, Contract: contract, Files: make([]Entry, 0, len(sorted))}
	for i, f := range sorted {
		switch why := pathFault(f.Path); {
		case !utf8.ValidString(f.Path):
			faults = append(faults, fmt.Sprintf("the path %q is not UTF-8 text", clip(f.Path)))
		case why != "":
			faults = append(faults, fmt.Sprintf("the path %q %s", clip(f.Path), why))
		case i > 0 && f.Path == sorted[i-1].Path:
			faults = append(faults, fmt.Sprintf("%s is two files", f.Path))
		case len(f.Data) > MaxFile:
			faults = append(faults, fmt.Sprintf("%s holds %d bytes, over the %d a release file may", f.Path, len(f.Data), MaxFile))
		default:
			l.Files = append(l.Files, Entry{Path: f.Path, Digest: digest.Hex(f.Data)})
		}
	}
	if len(faults) == 0 {
		if n := len(MarshalList(l)); n > MaxList {
			faults = append(faults, fmt.Sprintf("the list would hold %d bytes, over the %d a digest list may", n, MaxList))
		}
	}
	if len(faults) > 0 {
		return List{}, refuse(ListMalformed, "%s would not read back: %s", ListPath, strings.Join(faults, "; "))
	}
	return l, nil
}
