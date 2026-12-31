package coreapi

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// pageDocuments is what the page takes from the files of a release folder,
// each at its path in the folder. A file it draws nothing from is left out.
func pageDocuments(files []model.File) (model.PageDocuments, error) {
	out := model.PageDocuments{
		Changelog: []model.PageRelease{}, Health: []model.PageHealth{}, Proof: []model.PageCell{},
		RuleMaps: []model.PageRuleMap{}, Presets: []model.PagePreset{}, Checkers: []model.PageSourceFile{},
	}
	for _, f := range files {
		var err error
		dir, rest, _ := strings.Cut(f.Path, "/")
		switch {
		case f.Path == FolderChangelog:
			err = readInto(f.Data, "releases", &out.Changelog)
		case f.Path == FolderHealth:
			err = readInto(f.Data, "numbers", &out.Health)
		case f.Path == FolderProof:
			err = readInto(f.Data, "cells", &out.Proof)
		case dir == release.RuleMapDir:
			var m model.PageRuleMap
			err = readJSON(f.Data, &m)
			// a page says which rulebook a map is of, never the file
			m.Rulebook = ""
			out.RuleMaps = append(out.RuleMaps, m)
		case dir == presetsDir:
			tool, _, _ := strings.Cut(rest, "/")
			out.Presets = append(out.Presets, model.PagePreset{Tool: tool, PageSourceFile: sourceFile(f)})
		case dir == folderCheckers:
			out.Checkers = append(out.Checkers, sourceFile(f))
		}
		if err != nil {
			return model.PageDocuments{}, fmt.Errorf("the release's %s: %w", f.Path, err)
		}
	}
	emptyLists(&out)
	return out, nil
}

// emptyLists puts an empty list where a file says null or leaves a list out:
// the page's schema reads a list, and one null would refuse all its rows.
func emptyLists(d *model.PageDocuments) {
	d.Changelog, d.Health, d.Proof = listed(d.Changelog), listed(d.Health), listed(d.Proof)
	for i := range d.Changelog {
		d.Changelog[i].Entries = listed(d.Changelog[i].Entries)
	}
	for i := range d.RuleMaps {
		d.RuleMaps[i].Rows = listed(d.RuleMaps[i].Rows)
	}
}

func listed[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}

// readInto reads the list member of the document data into list, and leaves
// list as it is when the document holds none.
func readInto[T any](data []byte, member string, list *[]T) error {
	var doc map[string]json.RawMessage
	if err := readJSON(data, &doc); err != nil {
		return err
	}
	raw, ok := doc[member]
	if !ok {
		return nil
	}
	return readJSON(raw, list)
}

func readJSON(data []byte, into any) error {
	if err := json.Unmarshal(data, into); err != nil {
		return fmt.Errorf("read JSON: %w", err)
	}
	return nil
}

func sourceFile(f model.File) model.PageSourceFile {
	return model.PageSourceFile{Path: f.Path, Size: len(f.Data), Hash: digest.Prefixed(f.Data)}
}
