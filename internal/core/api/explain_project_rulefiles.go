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
	side, err := r.releaseSideOf(ctx, row.Tool, m)
	if err != nil {
		return unknown(err.Error())
	}
	t.unlisted = side.unlisted
	if dir == "" {
		dir = r.l.Folder
	}
	tracked := trackedFiles(ctx, r.l.Root, r.ask.OpenHistory)
	preset, err := r.preset(ctx)
	if err != nil {
		return unknown(err.Error())
	}
	folder, err := r.governingFolder(ctx, row.Tool, dir)
	if err != nil {
		return unknown(err.Error())
	}
	given := r.given(book)
	preset = given.preset(folder, preset)
	for _, target := range r.targetsOf(row.Tool, pluginTools{bound: map[string]plugin.Tool{row.Tool: m}}) {
		want, err := t.expected(ctx, plugin.Target(target), side.presets)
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
		want, err = r.sidedWant(ctx, t, side, book, configAt{target: plugin.Target(target), folder: folder, placed: r.placedFile(row.Tool, got.Files)}, want)
		if err != nil {
			return unknown(err.Error())
		}
		r.dropUnjudged(book, row.Tool, target, &want, &got)
		r.ruleFileEntries(&row, given.book(book, folder), target, heldSides{want, got, side}, preset, tracked)
	}
	return row
}

// ruleFileEntries adds to row the files and the entries of got at target, each
// that a rule of book stands behind held to want.
func (r *projectRead) ruleFileEntries(row *model.ProjectTool, book model.Book, target model.TargetType, sides heldSides, preset []model.PresetEntry, tracked audit.TrackedFiles) {
	got := sides.got
	for _, f := range got.Files {
		if !slices.Contains(row.Files, f) {
			row.Files = append(row.Files, f)
		}
	}
	held := checkedWords(book, row.Tool, target, sides)
	base := ""
	if len(got.Files) > 0 && path.Dir(got.Files[0]) != "." {
		base = path.Dir(got.Files[0])
	}
	for _, o := range link.Observe(row.Tool, target, got.Entries, preset).Entries {
		if said, ok := held[o.Key]; ok {
			o.Word, o.Reason = said.word, said.reason
		}
		seen := r.observed(row.Tool, target, o)
		r.sayMasked(&seen, tracked, base, o.Key, got.Entries, nil)
		row.Observations = append(row.Observations, seen)
	}
}

// placedFile says whether the first of files, each from the repository's root,
// is a placed file of tool.
func (r *projectRead) placedFile(tool string, files []string) bool {
	return placedFirst(placedByTool(r.l)[tool], files)
}

// given are the values the pin's change gives settings of book, as check holds
// a config to them.
func (r *projectRead) given(book model.Book) givenValues {
	return givenBy(r.l.PinPath, r.l.Folder, r.l.Pin, book, dateOf(r.ask.Today))
}

// givenPreset is preset as a config of folder is held to it. Without a release
// no line of the pin gives a value.
func (r *projectRead) givenPreset(folder string, preset []model.PresetEntry) []model.PresetEntry {
	book, err := r.book()
	if err != nil {
		return preset
	}
	return r.given(book).preset(folder, preset)
}

// heldWords are checkedWords of entries, the read of tool at target by the
// config of the folder dir, where the
// release pinned ships the file the tool is held to; none where it ships none,
// which leaves the words of the rules' bindings.
func (r *projectRead) heldWords(ctx context.Context, tool, dir string, target model.TargetType, entries []plugin.Entry, placed bool) (map[string]checkedWord, error) {
	m, found, err := r.manifestOf(ctx, tool)
	if err != nil || !found || r.l.Pin.Version == "" {
		return nil, err
	}
	book, err := r.book()
	if err != nil {
		return nil, err
	}
	t := toolReader{tree: r.p.Tree, l: r.l, manifest: m, entries: r.ask.Plugins.entries(book.Identity.Tested, sourcesOf(r.ask.Readers.Rows))}
	side, err := r.releaseSideOf(ctx, tool, m)
	if err != nil {
		return nil, err
	}
	t.unlisted = side.unlisted
	want, err := t.expected(ctx, plugin.Target(target), side.presets)
	if err != nil || want.Uncompared != "" {
		return nil, err
	}
	if _, err := r.preset(ctx); err != nil {
		return nil, err
	}
	want, err = r.sidedWant(ctx, t, side, book, configAt{target: plugin.Target(target), folder: dir, placed: placed}, want)
	if err != nil || want.Uncompared == "" && len(want.Entries) == 0 {
		return nil, err
	}
	got := toolConfig{Entries: entries}
	given := r.given(book)
	r.dropUnjudged(book, tool, target, &want, &got)
	return checkedWords(given.book(book, dir), tool, target, heldSides{want, got, side}), nil
}

// sidedWant is want, the release's side of t's tool, as check holds the config
// at to it: each key stated apart as the side the folder
// follows has it, and each value the pin gives. preset has been asked.
func (r *projectRead) sidedWant(ctx context.Context, t toolReader, side explainSide, book model.Book, at configAt, want toolConfig) (toolConfig, error) {
	if side.apart != nil {
		bs := r.governedBy(book, t.manifest, at.folder)
		at.followed = side.apart.followed(book, t.manifest.Tool, model.TargetType(at.target), bs)
		var err error
		if want, err = side.apart.asFollowed(ctx, t, at.target, at.followed, want); err != nil {
			return want, err
		}
	}
	return side.changed.asGiven(ctx, t, at, want)
}

// presetHeld are the folder of the config of tool that governs the package at
// dir, and the index's preset entries as that config is held to them.
func (r *projectRead) presetHeld(ctx context.Context, tool, dir string) (string, []model.PresetEntry, error) {
	preset, err := r.preset(ctx)
	if err != nil {
		return "", nil, err
	}
	folder, err := r.governingFolder(ctx, tool, dir)
	if err != nil {
		return "", nil, err
	}
	return folder, r.givenPreset(folder, preset), nil
}

// governingFolder is the folder of the config of tool that governs the package
// at dir, as check holds it: the one folder a line of the pin is asked about.
func (r *projectRead) governingFolder(ctx context.Context, tool, dir string) (string, error) {
	src := audit.Source{Tool: tool, Kind: audit.KindEntries}
	m, found, err := r.manifestOf(ctx, tool)
	if err != nil {
		return "", err
	}
	if found && m.Config != nil {
		src.Files = m.Config.Files
	}
	// a row that does not give way to the plugin names the files check reads
	for _, rd := range r.ask.Readers.Rows {
		if rd.Tool != tool || len(rd.Files) == 0 || rd.Kind == kindCountOnly {
			continue
		}
		way, err := r.rowGivesWay(ctx, rd)
		if err != nil {
			return "", err
		}
		if !way {
			src = sourcesOf([]Reader{rd})[0]
		}
		break
	}
	if src.WholeRepo() {
		return r.l.Folder, nil
	}
	return folderOr(r.governingOf(src, folderOr(dir, r.l.Folder)), r.l.Folder), nil
}

// governingOf is governing, where a folder that cannot be looked in is the
// root's, as check has it.
func (r *projectRead) governingOf(src audit.Source, dir string) string {
	d, err := governing(r.p.Tree, r.l, src, dir)
	if err != nil {
		return ""
	}
	return d
}

// governedBy are the bindings the config of m's tool at folder is held to, as
// check groups them (configGroups): the first package is the root's.
func (r *projectRead) governedBy(book model.Book, m plugin.Tool, folder string) []audit.Binding {
	src := audit.Source{Tool: m.Tool, Kind: audit.KindEntries}
	if m.Config != nil {
		src.Files = m.Config.Files
	}
	at := r.governingOf(src, folder)
	inUnit := scopeBook(book, r.taken).inUnit
	var bs []audit.Binding
	for i, u := range r.taken {
		d := ""
		if i > 0 {
			d = r.governingOf(src, u.dir)
		}
		if d == at {
			bs = append(bs, inUnit[i]...)
		}
	}
	return bs
}

// dropUnjudged takes from the two sides of tool at target what check takes
// from them: the options only rules judged in no package bring. preset has
// been asked.
func (r *projectRead) dropUnjudged(book model.Book, tool string, target model.TargetType, want, got *toolConfig) {
	at := boundIn(book, func(_ model.Rule, bd model.Binding) bool { return bd.Tool == tool && bd.Target == target })
	pluginTools{book: book, judged: r.judged}.dropUnjudged(tool, at, want, got)
}

// checkedWord is explain's word of an entry and, where it has none, why.
type checkedWord struct {
	word   model.ObservationWord
	reason string
}

// heldSides are the two configs check compares, and the release's side they
// came from, which says what of them is not judged for a place of the pin.
type heldSides struct {
	want, got toolConfig
	side      explainSide
}

// checkedWords are, by key, the words of the entries of tool at target that
// rules of book stand behind: the project's read held to the release's own
// files, as check holds them. A binding that waits for a place is not judged.
// The key of one that only a held placed file reaches has no word at all: the
// release's side here is completed with the places, whether or not the config
// holds them.
func checkedWords(book model.Book, tool string, target model.TargetType, sides heldSides) map[string]checkedWord {
	out := map[string]checkedWord{}
	unsaid := map[string]string{}
	bound := boundIn(book, func(rule model.Rule, bd model.Binding) bool {
		if bd.Tool != tool || bd.Target != target {
			return false
		}
		why, waits := sides.side.waits[waitingBinding{string(rule.ID), tool, bd.Key}]
		if waits {
			out[bd.Key] = checkedWord{reason: why}
		}
		if sides.side.onlyHeld[waitingBinding{string(rule.ID), tool, bd.Key}] {
			unsaid[bd.Key] = why
		}
		if why, not := sides.want.Unbuilt[bd.Key]; not {
			unsaid[bd.Key] = why
		}
		return !waits
	})
	entries := make([]link.HeldEntry, len(bound))
	for i, b := range bound {
		entries[i] = b.HeldEntry
		if sides.want.Uncompared != "" {
			out[b.Key] = checkedWord{reason: sides.want.Uncompared}
		}
	}
	if sides.want.Uncompared != "" {
		return out
	}
	// what takes files away is said with the entry, and judged by check
	runs, _ := setAside(bound, sides.want.Entries, sides.got.Entries)
	for _, h := range link.HeldAgainst(entries, sides.want.Entries, runs) {
		if at := slices.IndexFunc(bound, func(b boundEntry) bool { return b.Key == h.Key }); at >= 0 {
			out[h.Key] = wordOfHeld(h, bound[at].On, sides.got)
		}
	}
	for key, why := range unsaid {
		out[key] = checkedWord{reason: why}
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
		// on where the rulebook binds it off is check's finding, not stricter
		if missing == "" {
			return checkedWord{word: model.ObservedTighter}
		}
	case link.HeldOff, link.HeldWeaker:
		return checkedWord{word: model.ObservedWeaker}
	case link.HeldAbsent:
		return checkedWord{word: model.ObservedAbsent}
	case link.HeldDiffers, link.HeldNotJudged, link.HeldUnmapped:
	}
	return checkedWord{reason: missing}
}

// releaseNames are the names of the release's preset of m: what it places,
// else what it builds.
func releaseNames(m plugin.Tool) []string {
	if len(m.Place) == 0 && m.Build != nil {
		return m.Build.Names
	}
	return m.Place
}

// releaseFilesOf are the files of the release got that the tool of m is held
// to, by the name each is placed under, and why one was not read.
func releaseFilesOf(tree port.Tree, got release.Fetched, m plugin.Tool) (files map[string][]byte, unlisted map[string]string) {
	files, unlisted = map[string][]byte{}, map[string]string{}
	for _, name := range releaseNames(m) {
		data, err := listedFile(tree, got, path.Join(presetsDir, m.Tool, name), "it is not compared")
		if err != nil {
			unlisted[name] = err.Error()
			continue
		}
		files[name] = data
	}
	return files, unlisted
}
