package coreapi

// explain's words of an entry a config is read for are check's: the release's
// side and the pin's values are taken for the folder of the governing config.

import (
	"context"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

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
	rel := r.releaseReader(t, book)
	want, err := rel.expected(ctx, plugin.Target(target), side.presets)
	if err != nil || want.Uncompared != "" {
		return nil, err
	}
	if _, err := r.preset(ctx); err != nil {
		return nil, err
	}
	want, err = r.sidedWant(ctx, rel, side, book, configAt{target: plugin.Target(target), folder: dir, placed: placed}, want)
	if err != nil || want.Uncompared == "" && len(want.Entries) == 0 {
		return nil, err
	}
	got := toolConfig{Entries: entries}
	given := r.given(book)
	r.dropUnjudged(book, tool, target, &want, &got)
	return checkedWords(given.book(book, dir), tool, target, heldSides{want, got, side}), nil
}

// releaseReader is t reading the release's files alone, by their bare names,
// as check reads them: each as if it stood in the project's folder.
func (r *projectRead) releaseReader(t toolReader, book model.Book) toolReader {
	own := r.ask.Plugins
	own.released = true
	t.entries = own.entries(book.Identity.Tested, sourcesOf(r.ask.Readers.Rows))
	return t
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
