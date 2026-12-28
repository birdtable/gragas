package coreapi

// explain of a tool that keeps each rule in a file of its own: the config is
// read as check reads it, and held to the release's own files as check holds
// it, so both say the same of a line.

import (
	"context"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// ruleFileRow is row, the row of the tool of m, read in the unit at dir.
func (r *projectRead) ruleFileRow(ctx context.Context, row model.ProjectTool, m plugin.Tool, dir string) model.ProjectTool {
	unknown := func(why string) model.ProjectTool {
		row.Unknown, row.Observations = why, nil
		return row
	}
	book, err := r.book()
	if err != nil {
		return unknown(err.Error())
	}
	t := toolReader{tree: r.p.Tree, l: r.l, manifest: m, entries: r.ask.Plugins.entries(book.Identity.Tested, sourcesOf(r.ask.Readers.Rows))}
	var presets map[string][]byte
	if r.l.Pin.Version != "" {
		held, _, err := releaseAtLock(ctx, r.p, r.l, r.ask)
		if err != nil {
			return unknown(err.Error())
		}
		presets, t.unlisted = releaseFilesOf(r.p.Tree, held.held, m)
	}
	if dir == "" {
		dir = r.l.Folder
	}
	tracked := trackedFiles(ctx, r.l.Root, r.ask.OpenHistory)
	for _, target := range r.targetsOf(row.Tool) {
		want, err := t.expected(ctx, plugin.Target(target), presets)
		if err != nil {
			return unknown(err.Error())
		}
		got, err := t.observe(ctx, dir, plugin.Target(target))
		if err != nil {
			return unknown(err.Error())
		}
		if got.Uncompared != "" {
			return unknown(got.Uncompared)
		}
		r.ruleFileEntries(&row, book, target, want, got, tracked)
	}
	return row
}

// ruleFileEntries adds to row the files and the entries of got at target, each
// that a rule of book stands behind held to want.
func (r *projectRead) ruleFileEntries(row *model.ProjectTool, book model.Book, target model.TargetType, want, got toolConfig, tracked audit.TrackedFiles) {
	for _, f := range got.Files {
		if !slices.Contains(row.Files, f) {
			row.Files = append(row.Files, f)
		}
	}
	held := checkedWords(book, row.Tool, target, want, got)
	base := ""
	if len(got.Files) > 0 && path.Dir(got.Files[0]) != "." {
		base = path.Dir(got.Files[0])
	}
	for _, o := range link.Observe(row.Tool, target, got.Entries, r.idx.PresetEntries()).Entries {
		if said, ok := held[o.Key]; ok {
			o.Word, o.Reason = said.word, said.reason
		}
		seen := r.observed(row.Tool, target, o)
		r.sayMasked(&seen, tracked, base, o.Key, got.Entries)
		row.Observations = append(row.Observations, seen)
	}
}

// heldWords are checkedWords of entries, the read of tool at target, where the
// release pinned ships the file the tool is held to; none where it ships none,
// which leaves the words of the rules' bindings.
func (r *projectRead) heldWords(ctx context.Context, tool string, target model.TargetType, entries []plugin.Entry) (map[string]checkedWord, error) {
	m, found, err := r.manifestOf(ctx, tool)
	if err != nil || !found || r.l.Pin.Version == "" {
		return nil, err
	}
	book, err := r.book()
	if err != nil {
		return nil, err
	}
	held, _, err := releaseAtLock(ctx, r.p, r.l, r.ask)
	if err != nil {
		return nil, err
	}
	t := toolReader{tree: r.p.Tree, l: r.l, manifest: m, entries: r.ask.Plugins.entries(book.Identity.Tested, sourcesOf(r.ask.Readers.Rows))}
	presets, unlisted := releaseFilesOf(r.p.Tree, held.held, m)
	t.unlisted = unlisted
	want, err := t.expected(ctx, plugin.Target(target), presets)
	if err != nil || want.Uncompared != "" || len(want.Entries) == 0 {
		return nil, err
	}
	return checkedWords(book, tool, target, want, toolConfig{Entries: entries}), nil
}

// checkedWord is explain's word of an entry and, where it has none, why.
type checkedWord struct {
	word   model.ObservationWord
	reason string
}

// checkedWords are, by key, the words of the entries of tool at target that
// rules of book stand behind: got, the project's read, held to want, the
// release's own files, as check holds them.
func checkedWords(book model.Book, tool string, target model.TargetType, want, got toolConfig) map[string]checkedWord {
	filled := map[string]bool{}
	bound := boundIn(book, func(_ model.Rule, bd model.Binding) bool {
		if bd.Tool != tool || bd.Target != target {
			return false
		}
		if bd.Fills != nil {
			filled[bd.Key] = true
		}
		return true
	})
	out := map[string]checkedWord{}
	entries := make([]link.HeldEntry, len(bound))
	for i, b := range bound {
		entries[i] = b.HeldEntry
		switch {
		case want.Uncompared != "":
			out[b.Key] = checkedWord{reason: want.Uncompared}
		case filled[b.Key]:
			out[b.Key] = checkedWord{reason: "the pin's places fill the release's own file, which explain does not compare; gragas check does"}
		}
	}
	if want.Uncompared != "" {
		return out
	}
	for _, h := range link.HeldAgainst(entries, want.Entries, got.Entries) {
		at := slices.IndexFunc(bound, func(b boundEntry) bool { return b.Key == h.Key })
		if at < 0 || filled[h.Key] {
			continue
		}
		out[h.Key] = wordOfHeld(h, bound[at].On, got)
	}
	return out
}

// wordOfHeld is check's verdict of an entry in explain's words.
func wordOfHeld(h link.Held, on bool, got toolConfig) checkedWord {
	missing, why := heldSaid(h, on, got)
	if why != "" {
		return checkedWord{reason: why}
	}
	switch h.Word {
	case link.HeldAsSet:
		return checkedWord{word: model.ObservedAsSet}
	case link.HeldTighter:
		return checkedWord{word: model.ObservedTighter}
	case link.HeldOff, link.HeldWeaker:
		return checkedWord{word: model.ObservedWeaker}
	case link.HeldAbsent:
		return checkedWord{word: model.ObservedAbsent}
	case link.HeldDiffers, link.HeldNotJudged, link.HeldUnmapped:
	}
	return checkedWord{reason: missing}
}

// releaseFilesOf are the files of the release got that the tool of m is held
// to, by the name each is placed under, and why one was not read.
func releaseFilesOf(tree port.Tree, got release.Fetched, m plugin.Tool) (files map[string][]byte, unlisted map[string]string) {
	files, unlisted = map[string][]byte{}, map[string]string{}
	names := m.Place
	if len(names) == 0 && m.Build != nil {
		names = m.Build.Names
	}
	for _, name := range names {
		data, err := listedFile(tree, got, path.Join(presetsDir, m.Tool, name), "it is not compared")
		if err != nil {
			unlisted[name] = err.Error()
			continue
		}
		files[name] = data
	}
	return files, unlisted
}
