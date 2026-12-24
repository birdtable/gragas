package coreapi

// The book's files of a release folder: a release holds the files the rulebook
// is kept in.

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// bookFilesAt are the files of the book kept in dir, under root, as the
// release at version holds them: each file a load reads, byte for byte, but
// rulebook.json, which states the release's version and tested set, and no
// source of a parent or an import that is no portable address.
func bookFilesAt(tree port.Tree, root model.Root, dir string, book model.Book, version string) ([]model.File, error) {
	paths, err := format.BookFiles(tree, root, dir)
	if err != nil {
		return nil, fmt.Errorf("list the rulebook's files: %w", err)
	}
	if !slices.Contains(paths, below(dir, format.RulebookFile)) {
		// nobody could take a release without it
		return nil, &release.Refusal{Msg: "the rulebook holds no " + format.RulebookFile + ", and a release is read by it", Hint: "write the rulebook's " + format.RulebookFile, Advice: true}
	}
	out := make([]model.File, 0, len(paths))
	for _, at := range paths {
		data, err := tree.Read(root, at)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", at, err)
		}
		if at == below(dir, format.RulebookFile) {
			if data, err = rulebookFileAt(data, version, book.Identity.Tested); err == nil {
				data, err = withoutPaths(data)
			}
			if err != nil {
				return nil, fmt.Errorf("%s: %w", at, err)
			}
		}
		rel, _ := format.Below(dir, at)
		out = append(out, model.File{Path: rel, Data: data})
	}
	return out, nil
}

// withoutPaths is rulebook.json, data, with no source for a parent or an import
// that is no portable address.
func withoutPaths(data []byte) ([]byte, error) {
	row, err := rulebookObject(data)
	if err != nil {
		return nil, err
	}
	left := false
	for _, key := range []string{"extends", "imports"} {
		if list, ok := row[key].(canon.Array); ok {
			left = dropPaths(list) || left
		}
	}
	if !left {
		return data, nil
	}
	out, err := canon.Encode(row, canon.Document)
	if err != nil {
		return nil, fmt.Errorf("write it without paths: %w", err)
	}
	return out, nil
}

// dropPaths empties each source of pins that is no portable address, and says
// whether one was.
func dropPaths(pins canon.Array) (left bool) {
	for _, v := range pins {
		pin, ok := v.(canon.Object)
		if !ok {
			continue
		}
		if source, ok := pin["source"].(canon.String); ok && !model.PortableSource(string(source)) {
			pin["source"], left = canon.Null{}, true
		}
	}
	return left
}
