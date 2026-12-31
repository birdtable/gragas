package coreapi

// The checks a release over a base takes from it (docs/spec.md S4): those a
// rule of the release still binds, each row and file as the base's release
// holds it. Only a row made here is another rulebook's code, held to neither
// the checkout nor a proof.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// takenCode are the checks taken from a base: the row of each, its files by
// their path in a release, and what the base's release proved of them.
type takenCode struct {
	rows  []model.CheckerRecord
	files []model.File
	// cells are the proof grid of the direct base's release.
	cells []model.Cell
	// tested is the tested set of the direct base's release, and direct names
	// the checks that release holds as its own, not from a base below it.
	tested *model.Tested
	direct map[string]bool
	// at is the direct base, and under its combined book.
	at    model.Base
	under model.Book
	// privateBase is whether the direct base's release says it is private: a
	// rulebook on it is private too.
	privateBase bool
	// differ are the rows of differences.json, and own the rulebook's name; none on
	// no base.
	differ []differenceRow
	own    string
}

// takes is whether r is a row taken from the base.
func (c takenCode) takes(r model.CheckerRecord) bool {
	return slices.ContainsFunc(c.rows, func(b model.CheckerRecord) bool {
		return b.Name == r.Name && b.Tool == r.Tool && b.Publisher == r.Publisher && b.From == r.From && b.Digest == r.Digest
	})
}

// unnamed refuses the checks taken from the base at whose publisher its list
// doesn't name: the code is copied into a release and run only once the
// rulebook has said yes to whose it is.
func (c takenCode) unnamed(at model.Base) error {
	var checks, publishers []string
	for _, r := range c.rows {
		if !slices.Contains(at.Publishers, r.Publisher) {
			checks = append(checks, model.ShownApart(r.Name)+" by "+model.ShownApart(r.Publisher))
			publishers = append(publishers, r.Publisher)
		}
	}
	if len(checks) == 0 {
		return nil
	}
	named := slices.Concat(at.Publishers, publishers)
	slices.Sort(named)
	line, err := json.Marshal(slices.Compact(named))
	if err != nil {
		return fmt.Errorf("write the publishers: %w", err)
	}
	return fmt.Errorf("%s: release %s of the base %s has code that base.publishers doesn't name the publisher of: %s. Say yes to it with \"publishers\": %s under base",
		format.RulebookFile, model.ShownApart(at.Version), model.ShownApart(at.Name), strings.Join(checks, ", "), line)
}

// boundChecks are the names of the checks the rules bind, those of the base a
// release keeps and those on the rulebook's own lines in files.
func boundChecks(kept []model.Rule, files map[string][]byte) map[string]bool {
	out := map[string]bool{}
	bound := func(bindings []model.Binding) {
		for _, b := range bindings {
			if b.Checker != "" {
				out[b.Checker] = true
			}
		}
	}
	for _, r := range kept {
		bound(r.Bindings)
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		table := name == bindingsTable
		if !table && !format.RuleFile("", name) {
			continue
		}
		for _, line := range fileLines(files[name]) {
			var r struct {
				Checker  string          `json:"checker"`
				Bindings []model.Binding `json:"bindings"`
			}
			if json.Unmarshal(line, &r) != nil {
				continue
			}
			if table {
				bound([]model.Binding{{Checker: r.Checker}})
			}
			bound(r.Bindings)
		}
	}
	return out
}

// bindingsTable holds the bindings written apart from their rules' lines.
const bindingsTable = "bindings.jsonl"

// checkLine is what a row of a table of checks says.
type checkLine struct {
	Name      string `json:"name"`
	Tool      string `json:"tool"`
	Publisher string `json:"publisher"`
	From      string `json:"from"`
	Licence   string `json:"licence"`
	Digest    string `json:"digest"`
}

// takenChecks are the checks of the base named base that bound holds, from its
// release's table, and that table with those rows alone, each saying the
// rulebook the check is from. An own row of the table own says no from, which a
// release writes, and has no name a taken check has.
func takenChecks(base string, own, held []byte, bound map[string]bool) (takenCode, []byte, error) {
	var mine []checkLine
	for _, line := range fileLines(own) {
		var r checkLine
		if json.Unmarshal(line, &r) != nil {
			continue
		}
		if r.From != "" {
			return takenCode{}, nil, fmt.Errorf("%s: the check %s says from, which a release over a base writes: take the row out, and bind the base's check by its name",
				release.CheckerTable, model.ShownApart(r.Name))
		}
		mine = append(mine, r)
	}
	var out takenCode
	var table []byte
	for _, line := range fileLines(held) {
		var r checkLine
		if err := json.Unmarshal(line, &r); err != nil {
			return takenCode{}, nil, fmt.Errorf("read %s of the base %s: %w", release.CheckerTable, base, err)
		}
		if !bound[r.Name] {
			continue
		}
		if slices.ContainsFunc(mine, func(m checkLine) bool { return m.Name == r.Name }) {
			return takenCode{}, nil, fmt.Errorf("%s: the check %s is this rulebook's own and also its base's: rename yours", release.CheckerTable, model.ShownApart(r.Name))
		}
		if r.From == "" {
			r.From = base
			if out.direct == nil {
				out.direct = map[string]bool{}
			}
			out.direct[r.Name] = true
		}
		written, err := withFrom(line, r.From)
		if err != nil {
			return takenCode{}, nil, fmt.Errorf("write %s of the base %s: %w", release.CheckerTable, base, err)
		}
		table = append(table, written...)
		out.rows = append(out.rows, model.CheckerRecord{Name: r.Name, Tool: r.Tool, Publisher: r.Publisher, From: r.From, Licence: r.Licence, Digest: r.Digest})
	}
	return out, table, nil
}

// withFrom is the row line, saying it is from the rulebook from.
func withFrom(line []byte, from string) ([]byte, error) {
	v, err := canon.Decode(bytes.TrimSpace(line))
	if err != nil {
		return nil, fmt.Errorf("read the row: %w", err)
	}
	row, ok := v.(canon.Object)
	if !ok {
		return nil, fmt.Errorf("a line that is no object")
	}
	row["from"] = canon.String(from)
	out, err := canon.Encode(row, canon.Line)
	if err != nil {
		return nil, fmt.Errorf("write the row: %w", err)
	}
	return append(bytes.TrimRight(out, "\n"), '\n'), nil
}

// withCode is c with the files of its checks as the release got holds them,
// each held to the digest its list gives. A repository that holds a folder of
// one of those checks is refused.
func (c takenCode) withCode(p port.Ports, root model.Root, got *pinnedRelease) (takenCode, error) {
	sum := map[string]string{}
	for _, e := range got.held.List.Files {
		sum[e.Path] = e.Digest
	}
	tree := &heldTree{Tree: p.Tree, root: got.held.Root, sum: sum}
	for _, r := range c.rows {
		dir := path.Join(folderCheckers, r.Name)
		if _, err := p.Tree.Stat(root, dir); err == nil {
			return c, &ParentError{Msg: fmt.Sprintf("the repository holds %s/, and the check %s is its base's: rename yours", dir, model.ShownApart(r.Name))}
		}
		for _, at := range slices.Sorted(maps.Keys(sum)) {
			if !strings.HasPrefix(at, dir+"/") {
				continue
			}
			data, err := tree.Read(got.held.Root, at)
			if tree.refused != nil {
				return c, tree.refused
			}
			if err != nil {
				return c, fmt.Errorf("read %s of the base: %w", at, err)
			}
			c.files = append(c.files, model.File{Path: at, Data: data})
		}
	}
	return c, nil
}

// laid are the files of c by their path at a repository's root.
func (c takenCode) laid() map[string][]byte {
	out := map[string][]byte{}
	for _, f := range c.files {
		out[f.Path] = f.Data
	}
	return out
}
