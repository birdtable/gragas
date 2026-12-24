package coreapi

// The table of checker code in a release folder: each row as the rulebook
// writes it, with the digest of the files the release holds for it.

import (
	"bytes"
	"errors"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// releasedCheckers is files, the files of a release, with the digest of each
// check's folder in the row that lists it, and those rows. A table that then
// disagrees with the folders is refused by the judge a project holds the
// release to, so no release is written that none can take.
func releasedCheckers(files []model.File) ([]model.File, []model.CheckerRecord, error) {
	entries := entriesOf(files, "")
	out := slices.Clone(files)
	var rows []model.CheckerRecord
	if at := slices.IndexFunc(files, func(f model.File) bool { return f.Path == release.CheckerTable }); at >= 0 {
		var data []byte
		for i, line := range release.Lines(files[at].Data) {
			row, err := checkerRowAt(line, entries)
			if err != nil {
				return nil, nil, fmt.Errorf("%s line %d: %w", release.CheckerTable, i+1, err)
			}
			written, err := canon.Encode(row, canon.Canonical)
			if err != nil {
				return nil, nil, fmt.Errorf("write %s line %d: %w", release.CheckerTable, i+1, err)
			}
			data = append(append(data, written...), '\n')
			rows = append(rows, recordOf(row))
		}
		out[at].Data = data
	}
	if err := release.HeldCheckers(rows, entries); err != nil {
		return nil, nil, &release.Refusal{
			Msg:  err.Error(),
			Hint: "mend the row in " + release.CheckerTable + ", or build the check again into the folder --checkers names", Advice: true,
		}
	}
	return out, rows, nil
}

// heldToReviewed refuses rows, as the release holds them, that are not the
// records the checks were judged at, name for name and digest for digest: the
// files were written again between the two reads.
func heldToReviewed(rows, judged []model.CheckerRecord) error {
	name, differs := unjudged(rows, judged)
	if !differs {
		name, differs = unjudged(judged, rows)
	}
	if !differs {
		return nil
	}
	return &release.Refusal{
		Msg:  fmt.Sprintf("the files of the checker %s changed while the release read them", model.ShownApart(name)),
		Hint: "run this again when nothing writes to the folder", Advice: true,
	}
}

// unjudged is the name of the first of these that others hold no record of at
// the same name and digest.
func unjudged(these, others []model.CheckerRecord) (string, bool) {
	for _, r := range these {
		if !slices.ContainsFunc(others, func(o model.CheckerRecord) bool { return o.Name == r.Name && o.Digest == r.Digest }) {
			return r.Name, true
		}
	}
	return "", false
}

// checkerRowAt is the row line holds, with the digest of its folder among
// entries. A digest the rulebook wrote itself is replaced; a check with no
// folder keeps none, which the judge says.
func checkerRowAt(line []byte, entries []release.Entry) (canon.Object, error) {
	v, err := canon.Decode(bytes.TrimSpace(line))
	if err != nil {
		// canon's detail can quote a key of the file, so it is not said
		if ce, ok := errors.AsType[*canon.Error](err); ok {
			err = &canon.Error{Kind: ce.Kind, Offset: ce.Offset}
		}
		return nil, fmt.Errorf("the row is not read: %w", err)
	}
	row, ok := v.(canon.Object)
	if !ok {
		return nil, errors.New("the row is no mapping")
	}
	delete(row, "digest")
	d, err := release.FolderDigest(recordOf(row).Name, entries)
	if err != nil {
		return nil, fmt.Errorf("digest the check's files: %w", err)
	}
	if d != "" {
		row["digest"] = canon.String(d)
	}
	return row, nil
}

// recordOf is row as a record, a cell that is no text as none.
func recordOf(row canon.Object) model.CheckerRecord {
	cell := func(name string) string {
		if s, ok := row[name].(canon.String); ok {
			return string(s)
		}
		return ""
	}
	return model.CheckerRecord{Name: cell("name"), Tool: cell("tool"), Publisher: cell("publisher"), From: cell("from"), Licence: cell("licence"), Digest: cell("digest")}
}

// listedCheckers is the checker code rows name, as a release lists it.
func listedCheckers(rows []model.CheckerRecord) []model.ListedChecker {
	var out []model.ListedChecker
	for _, r := range rows {
		out = append(out, model.ListedChecker{
			Name: r.Name, Publisher: r.Publisher, Tool: r.Tool, Licence: r.Licence, Digest: r.Digest, ByReference: r.From != "", From: r.From,
		})
	}
	return out
}
