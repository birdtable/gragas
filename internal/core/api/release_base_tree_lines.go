package coreapi

// The lines of a rulebook on its base, read with the base's release.

import (
	"context"
	"encoding/json"
	"fmt"
	"path"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// linesRead are the lines of a rulebook on its base, and the base they are on.
type linesRead struct {
	// file is rulebook.json, own the rulebook's name and named the base it
	// names.
	file  string
	own   string
	named *model.Base
	lines project.BaseLines
	base  *pinnedRelease
	kept  []model.Rule
	diffs []project.BaseDifference
}

// locked is what linesHeldToBase reads of l, in the rulebook at root.
func (l linesRead) locked(p port.Ports, root model.Root) baseLocked {
	return baseLocked{plugins: p.Plugins, root: root, file: l.file, lines: l.lines, name: l.named.Name, base: l.base.whole.Unshown()}
}

// linesOnBase reads the lines of the rulebook in dir on the base it names, and
// the base's release. It is nil for a rulebook on no base, and for one whose
// rulebook.json is no JSON object: the load says why.
func linesOnBase(ctx context.Context, p port.Ports, rs Releases, root model.Root, dir string) (*linesRead, error) {
	file := path.Join(dir, format.RulebookFile)
	data, err := p.Tree.ReadWithin(root, file, contract.MaxDocument, port.SoleName)
	if err != nil {
		return nil, nil
	}
	own, named, err := namedBase(p.FileNames, file, data)
	if err != nil {
		return nil, &ParentError{Msg: rs.said(err.Error()), Err: err}
	}
	if named == nil {
		return nil, nil
	}
	base, err := readBase(ctx, p, rs, model.Book{Identity: model.RulebookIdentity{Base: named}})
	if err != nil {
		return nil, err
	}
	lines, err := project.ParseBaseLines(p.FileNames, file, data)
	if err != nil {
		return nil, fmt.Errorf("read the lines on the base: %w", err)
	}
	kept, diffs, err := project.OverBase(file, lines, base.whole.Unshown().Rules)
	if err != nil {
		return nil, fmt.Errorf("apply the lines on the base: %w", err)
	}
	return &linesRead{file: file, own: own, named: named, lines: lines, base: base, kept: kept, diffs: diffs}, nil
}

// namedBase is the name and the base of the rulebook.json data, at file: nil
// where it has no key base, or is no JSON object. A base that is not read
// whole, or whose address is not shown, is an error that names the key and
// never its value.
func namedBase(names port.FileNames, file string, data []byte) (string, *model.Base, error) {
	var top map[string]json.RawMessage
	if json.Unmarshal(data, &top) != nil {
		return "", nil, nil
	}
	if _, has := top["base"]; !has {
		return "", nil, nil
	}
	name, named, err := project.BaseNamed(names, file, data)
	if err != nil {
		return "", nil, fmt.Errorf("read the base: %w", err)
	}
	for _, l := range []struct{ key, value string }{{"name", named.Name}, {"source", named.Source}} {
		if fault := model.SecretFault(l.value); fault != "" {
			return "", nil, fmt.Errorf("%s: base.%s %s; %s", file, l.key, fault, model.SourceMend)
		}
	}
	return name, named, nil
}

// said is s as the run may say it.
func (rs Releases) said(s string) string {
	if rs.Say == nil {
		return s
	}
	return rs.Say(s)
}
