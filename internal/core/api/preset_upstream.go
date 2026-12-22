package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// OnlyOnReason is why a tool's list is not written where its plugin names no
// entry that is off: a list of what is on would read as nothing missing.
const OnlyOnReason = "this tool lists only what is on, so gragas can't tell what is missing"

// UpstreamAsk is what preset reads the tools' own lists with: the plugin reads
// of the rulebook's folder, and the one tool whose list is to be started, "" for
// none. A list that exists is kept up to date; none is ever started unasked.
type UpstreamAsk struct {
	Reads AuditPlugins
	Start string
}

// UpstreamLists are the flattened upstream sets preset writes, as read from the
// tools: the files to hold the tree to, and what to say of those it does not
// write.
type UpstreamLists struct {
	files []PresetFile
	// Notes are the lines the plan and the check say.
	Notes []string
}

// ReadUpstreamLists reads each tool's own list through its plugin, for every
// tool that has a list in the rulebook and for ask.Start: the config read with
// no config, whose entries are every one the tool has, on or off. It is read
// once, before the change that writes it, for a read is a run of its own. A
// list that exists and cannot be read is kept and said; one asked for and not
// read ends the run.
func ReadUpstreamLists(ctx context.Context, p port.Ports, root model.Root, ask UpstreamAsk) (UpstreamLists, error) {
	var out UpstreamLists
	in, err := readBook(ctx, p, root)
	if err != nil {
		return out, err
	}
	if !in.hasBook || len(in.rep.Findings) > 0 {
		return out, nil // preset says so itself
	}
	have, err := readUpstream(p.Tree, root, in.rep.Dir)
	if err != nil {
		return out, err
	}
	tools := canon.SortedKeys(have)
	if ask.Start != "" && !slices.Contains(tools, ask.Start) {
		tools = append(tools, ask.Start)
		slices.Sort(tools)
	}
	book := in.rep.Book
	for _, tool := range tools {
		file := path.Join(in.rep.Dir, contract.UpstreamFile(tool))
		list, full, err := ask.Reads.upstreamList(ctx, book, tool)
		switch {
		case err != nil && tool == ask.Start:
			return out, err
		case err != nil:
			out.Notes = append(out.Notes, file+": not read, so kept as it is: "+Reason(err))
			continue
		case !full:
			out.Notes = append(out.Notes, file+": not written: "+OnlyOnReason)
			continue
		}
		list.Sets = have[tool].Sets
		data, err := contract.EncodeUpstream(list)
		if err != nil {
			return out, fmt.Errorf("write %s: %w", file, err)
		}
		if _, ok := have[tool]; !ok {
			line, err := startLine(book, file, list)
			if err != nil {
				return out, err
			}
			out.Notes = append(out.Notes, line)
		}
		out.files = append(out.files, PresetFile{Tool: tool, Path: file, Data: data})
	}
	return out, nil
}

// startLine says of a list about to be started how many of its entries no rule
// covers, which is how many findings check will have for it.
func startLine(book model.Book, file string, list model.Upstream) (string, error) {
	held, err := link.Derive(book, model.Grid{}, model.Chain{})
	if err != nil {
		return "", fmt.Errorf("derive what is held: %w", err)
	}
	c := link.Coverage(book, held, map[string]model.Upstream{list.Tool: list})
	return fmt.Sprintf("%s: starts a list of %s, of which no rule covers %d; check reports each of those",
		file, model.Plural(len(list.Observed), "entry"), len(c.Unmapped)), nil
}

// upstreamList is the list of tool as its plugin reads it with no config, at
// each target the book binds it at. full is whether the answer names an entry
// that is off: only such an answer can be every entry the tool has.
func (a AuditPlugins) upstreamList(ctx context.Context, book model.Book, tool string) (list model.Upstream, full bool, err error) {
	var targets []plugin.Target
	for _, r := range book.Rules {
		for _, b := range r.Bindings {
			if t := plugin.Target(b.Target); b.Tool == tool && b.Rung < 6 && !slices.Contains(targets, t) {
				targets = append(targets, t)
			}
		}
	}
	if len(targets) == 0 {
		targets = []plugin.Target{plugin.TargetSource}
	}
	slices.Sort(targets)
	found := &FoundTools{}
	a.Found = found
	call, _, why := a.entries(book.Identity.Tested)(tool)
	if why != "" {
		return list, false, errors.New(why)
	}
	list.Tool = tool
	for _, t := range targets {
		got, err := call(ctx, plugin.PlanRequest{Config: []plugin.Config{}, Have: []plugin.Result{}, For: plugin.ForConfig, Target: t})
		if err != nil {
			return list, false, err
		}
		for _, e := range got.Entries {
			full = full || !e.On
			if !slices.Contains(list.Observed, e.Key) {
				list.Observed = append(list.Observed, e.Key)
			}
		}
	}
	list.ToolVersion = found.rows[tool].Version
	return list, full, nil
}

// Report adds the lists to what a check of the presets answers: each compared
// with the tree, and the notes.
func (l UpstreamLists) Report(p port.Ports, root model.Root, rep *PresetReport) error {
	rep.Notes = append(rep.Notes, l.Notes...)
	if len(l.files) == 0 {
		return nil
	}
	got, err := comparePresets(p, root, presetsMade{files: l.files})
	if err != nil {
		return err
	}
	rep.Files, rep.Compared = append(rep.Files, got.Files...), rep.Compared+got.Compared
	return nil
}

// plan adds to m the targets of the lists that are new or differ.
func (l UpstreamLists) plan(p port.Ports, root model.Root, m *presetPlanned) error {
	var lines []string
	for _, f := range l.files {
		have, err := p.Tree.Read(root, f.Path)
		in := model.Input{Path: f.Path}
		switch {
		case err == nil:
			in.Digest = apply.DigestBytes(have)
			if string(have) == string(f.Data) {
				m.inputs = append(m.inputs, in)
				continue
			}
			lines = append(lines, f.Path+": differs")
			m.wrote = append(m.wrote, "wrote "+f.Path+", which differed")
		case errors.Is(err, fs.ErrNotExist):
			lines = append(lines, f.Path+": new")
			m.wrote = append(m.wrote, "wrote "+f.Path+", which is new")
		default:
			return fmt.Errorf("%s could not be read: %w", f.Path, err)
		}
		m.inputs = append(m.inputs, in)
		m.paths = append(m.paths, f.Path)
		m.targets = append(m.targets, model.Target{Path: f.Path, Before: in.Digest, Data: f.Data})
		m.delta.Changes = append(m.delta.Changes, model.Change{Entity: "file:" + f.Path, Field: "content", After: "the list of " + f.Tool + "'s own entries"})
	}
	if lines = append(lines, l.Notes...); len(lines) > 0 {
		m.sections = append(m.sections, model.Section{Title: "Upstream lists", Lines: lines})
	}
	return nil
}
