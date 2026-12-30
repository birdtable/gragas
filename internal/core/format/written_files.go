package format

import (
	"bytes"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// RulebookFile is the file that says who a rulebook is, at its folder's top.
const RulebookFile = "rulebook.json"

// WithdrawnFile is the withdrawn list a rulebook's repository holds, which
// gragas withdraw writes.
const WithdrawnFile = "withdrawn.json"

// OldWithdrawnFile is a withdrawn list in YAML. No load reads it, and none
// refuses the folder for it: gragas check and gragas withdraw name the file and
// say how its rows get to WithdrawnFile, which a "take it out" would lose.
const OldWithdrawnFile = "withdrawn.yaml"

// The files the store reads the rulebook and the guides from.
const (
	rulebookTableFile = "rulebook_file.jsonl"
	guideFilesFile    = "guide_files.jsonl"
)

// written says which paths under dir are written whole rather than a row a
// line: rulebook.json and, beside it, each <layer>/<part>/guide.md. A folder
// with no rulebook.json has none.
func written(dir string, entries []model.Entry) func(string) bool {
	top := join(dir, RulebookFile)
	if !slices.ContainsFunc(entries, func(e model.Entry) bool { return !e.Dir && e.Path == top }) {
		return func(string) bool { return false }
	}
	return func(p string) bool {
		if p == top {
			return true
		}
		rest, under := Below(dir, p)
		return under && path.Base(rest) == GuideFile && strings.Count(rest, "/") == 2
	}
}

// writtenLine is the one row of the file p, whose bytes are data, and the file
// the store reads it from.
func writtenLine(dir, p string, data []byte) (file string, line []byte, err error) {
	if p == join(dir, RulebookFile) {
		if err := newerContract(p, data); err != nil {
			return "", nil, err
		}
		// a JSON string holds no raw line break, so each one is between two
		// values, where a space says the same
		line = bytes.ReplaceAll(bytes.ReplaceAll(data, []byte("\n"), []byte(" ")), []byte("\r"), []byte(" "))
		return rulebookTableFile, append(line, '\n'), nil
	}
	rest, _ := Below(dir, p)
	line, err = canon.Encode(canon.Object{
		"part": canon.String(path.Base(path.Dir(rest))), "body": canon.String(string(data)),
	}, canon.Canonical)
	if err != nil {
		return "", nil, fmt.Errorf("%s: %w", p, err)
	}
	return guideFilesFile, append(line, '\n'), nil
}

// newerContract is NotReady where data, the file p that says who a rulebook is,
// names a format newer than this engine reads. It is asked before a row is
// read, since this engine's tables do not describe a newer file. Data that says
// no whole number is the store's to refuse.
func newerContract(p string, data []byte) error {
	said, err := canon.Decode(data)
	file, ok := said.(canon.Object)
	if err != nil || !ok {
		return nil // the store says what is wrong with it
	}
	if n, ok := file["contract"].(canon.Int); ok && n > model.FormatVersion {
		return &NotReady{File: p, Found: int(n), Reads: model.FormatVersion}
	}
	return nil
}

// StoreFiles are the files the Store loads a rulebook's tables from, as
// LoadTables gathers them from the folder dir under root: the table files, the
// written files each as one row, and the rule files' lines in one file
// (RuleLinesFile). maxBytes is the most they hold in all.
func StoreFiles(tree port.Tree, root model.Root, dir string, maxBytes int64) ([]model.StoreFile, error) {
	return tableFiles(tree, root, dir, nil, maxBytes)
}

// ReleaseStoreFiles is StoreFiles over a release's folder, which may hold the
// files and folders release names beside the book.
func ReleaseStoreFiles(tree port.Tree, root model.Root, release []string, maxBytes int64) ([]model.StoreFile, error) {
	return tableFiles(tree, root, "", release, maxBytes)
}

// RuleLinesFile is the name the Store reads the rule lines under, and RuleFile
// says whether p, relative to the Root, is one of the files under dir that hold
// them.
const RuleLinesFile = ruleLinesFile

// RulebookRowFile is the name the Store reads the one row of RulebookFile under.
const RulebookRowFile = rulebookTableFile

// RuleFile says whether p is <layer>/<part>/rules/<concern>.jsonl under dir.
func RuleFile(dir, p string) bool { return ruleFile(dir, p) }
