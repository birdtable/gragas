package coreapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// placedRefusal is refusal, a load's, with the rule line it is about named, when
// the store's words name no place: a row a constraint refused as a table was
// filled from the rule lines. The line is looked for by halving, with the same
// tables and files and no check or definition, so only a load that was refused
// pays for it. Where no line is found, refusal stands as it was.
func placedRefusal(ctx context.Context, s port.Store, tables []contract.Table, files []model.StoreFile, refusal error) error {
	at := slices.IndexFunc(files, func(f model.StoreFile) bool { return f.Name == format.RuleLinesFile })
	if at < 0 || saysPlace(files, refusal) {
		return refusal
	}
	lines := bytes.Split(files[at].Data, []byte("\n"))
	var left []int
	for i, line := range lines {
		if len(bytes.TrimSpace(line)) != 0 {
			left = append(left, i)
		}
	}
	// refused is what the store says of the files with only these rule lines,
	// nil where it takes them.
	refused := func(of []int) error {
		half := slices.Clone(files)
		half[at] = model.StoreFile{Name: format.RuleLinesFile}
		for _, i := range of {
			half[at].Data = append(append(half[at].Data, lines[i]...), '\n')
		}
		book, err := s.Load(ctx, tables, nil, nil, half)
		if err != nil {
			return err
		}
		return book.Close()
	}
	// With no rule line the load must be taken, or the fault is another file's.
	if refused(nil) != nil {
		return refusal
	}
	var found error
	for len(left) > 1 || found == nil {
		first, second := left[:(len(left)+1)/2], left[(len(left)+1)/2:]
		switch err := refused(first); {
		case errors.Is(err, port.ErrRulebookRefused):
			left, found = first, err
		case err != nil:
			return refusal
		default:
			err := refused(second)
			if !errors.Is(err, port.ErrRulebookRefused) {
				return refusal
			}
			left, found = second, err
		}
	}
	named := ""
	if r, err := readRuleLine(lines[left[0]]); err == nil && r.ID != "" {
		named = ", rule " + string(r.ID)
	}
	file, n := files[at].Place(left[0] + 1)
	return fmt.Errorf("rule line %d of %s%s: %w", n, file, named, found)
}

// saysPlace is whether refusal already says where it is: by a check's rows, or
// by the name of a file that was handed over.
func saysPlace(files []model.StoreFile, refusal error) bool {
	if _, ok := errors.AsType[*model.BrokenChecks](refusal); ok {
		return true
	}
	words := refusal.Error()
	return slices.ContainsFunc(files, func(f model.StoreFile) bool {
		return strings.Contains(words, f.Name) ||
			slices.ContainsFunc(f.From, func(p model.FileLines) bool { return strings.Contains(words, p.Path) })
	})
}
