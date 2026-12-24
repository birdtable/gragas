package coreapi

// The rulebook a change of its records is made to, in either form, and the
// writes a release makes to one kept as tables.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/go-files/jsonl"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// writtenBook is the rulebook a change writes its records to: what was read,
// and whether it is kept as tables.
type writtenBook struct {
	format.Loaded
	tables bool
}

// loadWritten reads the rulebook under root in the form its folder holds. A
// rulebook the store refuses is an error: nothing is written to it.
func loadWritten(ctx context.Context, p port.Ports, root model.Root, names *format.Names) (writtenBook, error) {
	at, err := findBook(p.Tree, root)
	if errors.Is(err, format.ErrNoBook) || err == nil && !at.tables {
		l, err := format.LoadWith(ctx, p.Tree, p.Schema, root, format.Options{Names: names})
		if nr, ok := errors.AsType[*format.NotReady](err); ok {
			return writtenBook{}, fmt.Errorf("%w: %w", ErrNotReady, nr)
		}
		if err != nil {
			return writtenBook{}, fmt.Errorf("load the book: %w", err)
		}
		return writtenBook{Loaded: l}, nil
	}
	if err != nil {
		return writtenBook{}, fmt.Errorf("load the book: %w", err)
	}
	dir := at.dir
	r, err := loadTableBook(ctx, p, root, dir, heldNames{names: names}, nil)
	if err != nil {
		return writtenBook{}, fmt.Errorf("load the book: %w", err)
	}
	if r.Refused {
		return writtenBook{}, fmt.Errorf("load the book: %s", refusalText(r.Findings))
	}
	l := format.Loaded{Dir: dir, Book: r.Book}
	// A release writes its version into rulebook.json where the folder holds it.
	if _, err := p.Tree.Read(root, below(dir, format.RulebookFile)); err == nil {
		l.Files = []string{below(dir, format.RulebookFile)}
	}
	return writtenBook{l, true}, nil
}

// recordRelease is the record function of a yes over a release: the history
// line of what r says was done to it.
func recordRelease(p port.Ports, root model.Root, l format.Loaded, r release.Record) func(model.Yes) (model.Target, error) {
	return format.HistoryRecord(p.Tree, p.Schema, root, l, format.Entry{Kind: r.Kind, Entity: r.Entity, Before: r.Before, After: r.After})
}

// releaseFiles are the files a release writes its version and tested set
// into: rulebook.yaml, or the four table files that hold them.
func (b writtenBook) releaseFiles() []string {
	if !b.tables {
		return []string{below(b.Dir, format.IdentityFile)}
	}
	if slices.Contains(b.Files, below(b.Dir, format.RulebookFile)) {
		return []string{below(b.Dir, format.RulebookFile)}
	}
	files := contract.TableFiles()
	return []string{below(b.Dir, files["rulebook"]), below(b.Dir, files["tested_tools"]), below(b.Dir, files["tested_plugins"]), below(b.Dir, files["tested_adapters"])}
}

// identityName is the name of the file that says who the rulebook under root
// is: rulebook.yaml, or the rulebook table's file.
func identityName(tree port.Tree, root model.Root) (string, error) {
	at, err := findBook(tree, root)
	if err != nil {
		return "", fmt.Errorf("load the book: %w", err)
	}
	if _, err := tree.Read(root, below(at.dir, format.RulebookFile)); err == nil {
		return format.RulebookFile, nil
	}
	if at.tables {
		return contract.TableFiles()["rulebook"], nil
	}
	return format.IdentityFile, nil
}

// releaseTargets are the writes of a release's version and tested set: the
// version and the oldest engine into the one row of the rulebook table, and
// the three tables of what it was tested on replaced whole. A file that would
// not change is not written.
func (b writtenBook) releaseTargets(tree port.Tree, root model.Root, version string, tested *model.Tested) ([]model.Target, error) {
	if !b.tables {
		t, err := format.IdentityAtRelease(tree, root, b.Loaded, version, tested)
		if err != nil {
			return nil, fmt.Errorf("write the identity: %w", err)
		}
		return []model.Target{t}, nil
	}
	if slices.Contains(b.Files, below(b.Dir, format.RulebookFile)) {
		return rulebookFileAtRelease(tree, root, below(b.Dir, format.RulebookFile), version, tested)
	}
	paths := b.releaseFiles()
	old := make([][]byte, len(paths))
	for i, path := range paths {
		data, err := tree.Read(root, path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		old[i] = data
	}
	minEngine := ""
	if tested != nil {
		minEngine = tested.MinEngine
	}
	row, err := rulebookAt(old[0], version, minEngine)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", paths[0], err)
	}
	fresh, err := testedRows(tested, old[1:])
	if err != nil {
		return nil, err
	}
	fresh = append([][]byte{row}, fresh...)
	var out []model.Target
	for i, path := range paths {
		if !bytes.Equal(old[i], fresh[i]) {
			out = append(out, model.Target{Path: path, Data: fresh[i], Before: digestOrNone(old[i])})
		}
	}
	return out, nil
}

// rulebookFileAtRelease is the write of rulebook.json at at with the release's
// version and tested set, none when it states them already.
func rulebookFileAtRelease(tree port.Tree, root model.Root, at, version string, tested *model.Tested) ([]model.Target, error) {
	old, err := tree.Read(root, at)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", at, err)
	}
	fresh, err := rulebookFileAt(old, version, tested)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", at, err)
	}
	if bytes.Equal(old, fresh) {
		return nil, nil
	}
	return []model.Target{{Path: at, Data: fresh, Before: digestOrNone(old)}}, nil
}

// rulebookFileAt is rulebook.json, data, at version and tested, in the layout
// gragas writes a document in.
func rulebookFileAt(data []byte, version string, tested *model.Tested) ([]byte, error) {
	row, err := rulebookObject(data)
	if err != nil {
		return nil, err
	}
	row["version"] = canon.String(version)
	if tested != nil {
		if len(tested.Kits) > 0 {
			return nil, fmt.Errorf("the tested set holds kits, and %s holds none", format.RulebookFile)
		}
		if tested.MinEngine != "" {
			row["min_engine"] = canon.String(tested.MinEngine)
		}
		testedList(row, "tested_tools", "tool_id", tested.Tools)
		testedList(row, "tested_plugins", "name", tested.Plugins)
		testedList(row, "tested_adapters", "name", tested.Adapters)
	}
	out, err := canon.Encode(row, canon.Document)
	if err != nil {
		return nil, fmt.Errorf("write %s: %w", format.RulebookFile, err)
	}
	return out, nil
}

// testedList sets row's list at key to one object a version, in name order,
// each naming it under id. No version takes the key out.
func testedList(row canon.Object, key, id string, versions []model.Version) {
	if len(versions) == 0 {
		delete(row, key)
		return
	}
	sorted := slices.SortedFunc(slices.Values(versions), func(a, b model.Version) int { return strings.Compare(a.Name, b.Name) })
	list := make(canon.Array, len(sorted))
	for i, v := range sorted {
		list[i] = canon.Object{id: canon.String(v.Name), "version": canon.String(v.Version)}
	}
	row[key] = list
}

// testedRows are the files of the tested tools, plugins and adapters for
// tested, in that order, or old where nothing was tested.
func testedRows(tested *model.Tested, old [][]byte) ([][]byte, error) {
	if tested == nil {
		return old, nil
	}
	if len(tested.Kits) > 0 {
		return nil, errors.New("the tested set holds kits, and no table of a rulebook holds them")
	}
	tools, err := versionRows(tested.Tools, func(v model.Version) any {
		return struct {
			ToolID  string `json:"tool_id"`
			Version string `json:"version"`
		}{v.Name, v.Version}
	})
	if err != nil {
		return nil, err
	}
	named := func(v model.Version) any { return v }
	plugins, err := versionRows(tested.Plugins, named)
	if err != nil {
		return nil, err
	}
	adapters, err := versionRows(tested.Adapters, named)
	if err != nil {
		return nil, err
	}
	return [][]byte{tools, plugins, adapters}, nil
}

// rulebookAt is the rulebook table's file with its one row at version, and at
// minEngine where one is given. Every other column is kept.
func rulebookAt(data []byte, version, minEngine string) ([]byte, error) {
	row, err := rulebookObject(data)
	if err != nil {
		return nil, err
	}
	row["version"] = canon.String(version)
	if minEngine != "" {
		row["min_engine"] = canon.String(minEngine)
	}
	line, err := canon.Encode(row, canon.Canonical)
	if err != nil {
		return nil, fmt.Errorf("write the one row: %w", err)
	}
	return append(line, '\n'), nil
}

// rulebookObject is the one object data holds.
func rulebookObject(data []byte) (canon.Object, error) {
	v, err := canon.Decode(bytes.TrimSpace(data))
	if err != nil {
		// canon's detail can quote a key of the file, so it is not said
		if ce, ok := errors.AsType[*canon.Error](err); ok {
			err = &canon.Error{Kind: ce.Kind, Offset: ce.Offset}
		}
		return nil, fmt.Errorf("the one row is not read: %w", err)
	}
	row, ok := v.(canon.Object)
	if !ok {
		return nil, errors.New("the one row is no mapping")
	}
	return row, nil
}

// versionRows is a table file of one row a version, in the order of names.
func versionRows(versions []model.Version, row func(model.Version) any) ([]byte, error) {
	sorted := slices.SortedFunc(slices.Values(versions), func(a, b model.Version) int { return bytes.Compare([]byte(a.Name), []byte(b.Name)) })
	out := []byte{}
	for _, v := range sorted {
		line, err := jsonl.Marshal(row(v))
		if err != nil {
			return nil, fmt.Errorf("write the row of %s: %w", v.Name, err)
		}
		out = append(out, line...)
	}
	return out, nil
}
