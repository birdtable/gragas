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
	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// OnlyOnReason is why a tool's list is not written where its plugin names no
// entry that is off: a list of what is on would read as nothing missing.
const OnlyOnReason = "this tool lists only what is on, so gragas can't tell what is missing"

// ReadUpstreamLists reads each tool's own list through its plugin, of the
// rulebook's folder, for every tool that has a list in the rulebook and for
// start, the one tool whose list is to be started, "" for none: a list that
// exists is kept up to date, and none is started unasked. The read is the
// config read with no config, whose entries are every one the tool has, on or
// off. It is read once, before the change that writes it, for a read is a run
// of its own. A list that exists and cannot be read is kept and said; one asked
// for and not read ends the run. It adds to rep what a check answers, each list
// compared with the tree and what to say of those not written, and keeps in rep
// the files PresetWithLists writes.
func ReadUpstreamLists(ctx context.Context, p port.Ports, root model.Root, reads AuditPlugins, start string, rep *PresetReport) error {
	in, err := readBook(ctx, p, root, nil)
	if err != nil {
		return err
	}
	if !in.hasBook || len(in.rep.Findings) > 0 {
		return nil // preset says so itself
	}
	have, sums, err := readUpstreamSums(p.Tree, root, in.rep.Dir, p.Schema)
	if err != nil {
		return err
	}
	tools := canon.SortedKeys(have)
	if start != "" && !slices.Contains(tools, start) {
		tools = append(tools, start)
		slices.Sort(tools)
	}
	book := in.rep.Book
	for _, tool := range tools {
		file := path.Join(in.rep.Dir, contract.UpstreamFile(tool))
		list, full, err := reads.upstreamList(ctx, book, tool, sourcesOf(LoadReaders(p.Assets).Rows))
		switch {
		case err != nil && tool == start:
			return err
		case err != nil:
			rep.listNotes = append(rep.listNotes, listNote(file, "not read, so kept as it is: ", Reason(err)))
			continue
		case !full:
			rep.listNotes = append(rep.listNotes, listNote(file, "not written: "+OnlyOnReason, ""))
			continue
		}
		list.Sets = have[tool].Sets
		data, err := contract.EncodeUpstream(list)
		if err != nil {
			return fmt.Errorf("write %s: %w", file, err)
		}
		if _, ok := have[tool]; !ok {
			line, err := startLine(ctx, p, book, list)
			if err != nil {
				return err
			}
			rep.listNotes = append(rep.listNotes, listNote(file, line, ""))
		}
		rep.lists = append(rep.lists, PresetFile{Tool: tool, Path: file, Data: data, from: sums[tool]})
	}
	rep.Notes = append(rep.Notes, eachSaid(rep.listNotes, asIs)...)
	if len(rep.lists) == 0 {
		return nil
	}
	got, err := comparePresets(p, root, presetsMade{files: rep.lists})
	if err != nil {
		return err
	}
	rep.join(got)
	return nil
}

// listNote is what is said of the list in file: what, in gragas's own words, and
// why, in words that may be another's.
func listNote(file, what, why string) project.Said {
	return func(say func(string) string) string {
		return saidBy("/", file, say) + ": " + what + saidWords(sayNoLogin(why), say)
	}
}

// startLine says of a list about to be started how many of its entries no rule
// covers, which is how many findings check will have for it.
func startLine(ctx context.Context, p port.Ports, book model.Book, list model.Upstream) (string, error) {
	held, err := ViewStanding(ctx, p, nil, book, model.Grid{}, model.Chain{})
	if err != nil {
		return "", fmt.Errorf("derive what is held: %w", err)
	}
	c := link.Coverage(book, held, map[string]model.Upstream{list.Tool: list})
	return fmt.Sprintf("starts a list of %s, of which no rule covers %d; check reports each of those",
		model.Plural(len(list.Observed), "entry"), len(c.Unmapped)), nil
}

// upstreamList is the list of tool as its plugin reads it with no config, at
// each target the book binds it at. full is whether the answer names an entry
// that is off: only such an answer can be every entry the tool has.
func (a AuditPlugins) upstreamList(ctx context.Context, book model.Book, tool string, sources []audit.Source) (list model.Upstream, full bool, err error) {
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
	call, _, why := a.entries(book.Identity.Tested, sources)(tool)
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

// planLists adds to m the targets of the lists that are new or differ, their
// lines shown as mask has them. again is the line that applies the plan, "" for a
// plan that is only shown: a list to be written that is there with other bytes
// than its sets were read from was saved since, by a person or another run, and
// the plan is refused, for what was saved would be lost.
func (r PresetReport) planLists(p port.Ports, root model.Root, mask func(string) string, again string, m *presetPlanned) error {
	var lines []project.Said
	for _, f := range r.lists {
		have, err := p.Tree.Read(root, f.Path)
		in := model.Input{Path: f.Path}
		switch {
		case err == nil:
			in.Digest = apply.DigestBytes(have)
			if again != "" && in.Digest != f.from {
				return &apply.RefusedError{Reason: ofFile("", f.Path, " was saved after this run read it, and what was saved would be lost: nothing is written")(mask), Hint: again}
			}
			if string(have) == string(f.Data) {
				m.inputs = append(m.inputs, in)
				continue
			}
			lines = append(lines, ofFile("", f.Path, ": differs"))
			m.wrote = append(m.wrote, ofFile("wrote ", f.Path, ", which differed"))
		case errors.Is(err, fs.ErrNotExist):
			lines = append(lines, ofFile("", f.Path, ": new"))
			m.wrote = append(m.wrote, ofFile("wrote ", f.Path, ", which is new"))
		default:
			return fmt.Errorf("%s could not be read: %w", f.Path, err)
		}
		m.inputs = append(m.inputs, in)
		m.targets = append(m.targets, model.Target{Path: f.Path, Before: in.Digest, Data: f.Data})
		m.delta.Changes = append(m.delta.Changes, model.Change{Entity: "file:" + f.Path, Field: "content", After: "the list of " + f.Tool + "'s own entries"})
	}
	if lines = append(lines, r.listNotes...); len(lines) > 0 {
		m.sections = append(m.sections, inBothForms(mask, func(say func(string) string) []model.Section {
			return []model.Section{{Title: "Upstream lists", Lines: eachSaid(lines, say)}}
		})...)
	}
	return nil
}
