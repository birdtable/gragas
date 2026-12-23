package coreapi

// explain and tools in a project: how the project's effective config stands
// against the release its lock names. The release's preset is the explain
// index's (project.Index.Preset), the effective config is each tool's plugin's
// answer as the config cache keeps it, and the words are link.Observe's. A
// warm run reads the index and the cache and parses no bundle; only a cold one
// reads the book, and a tool's plugin is started only for a config set the
// cache does not hold. A rule asked for by its id is the exception: what it says
// is read from the book, and its example from the release's pair files
// (explain_rule_text.go).
//
// Everything is against the lock's release (S14): a pin bumped past it changes
// nothing said here until the lock follows it.

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// ExplainProjectSchema is the schema number of ProjectExplainDoc.
const ExplainProjectSchema = 3

// ToolsProjectSchema is the schema number of ProjectToolsDoc.
const ToolsProjectSchema = 1

// projectRead is what one explain or tools in a project reads: the project,
// its explain index, and the config cache, with the book read only when a
// cold read needs it.
type projectRead struct {
	p     port.Ports
	l     project.Loaded
	ask   ProjectAsk
	idx   project.Index
	cache project.Cache
	kept  bool
	// here is the working folder below the root, "" for the root itself.
	here string
	// noProject says why a folder above the path asked is no nested project.
	noProject string
	book      func() (model.Book, error)
}

// loadAtLock loads the project at start and reads it at the release its lock
// names, not the pin's: until upgrade runs the answer is the lock's (S14).
func loadAtLock(ctx context.Context, p port.Ports, start, pinFile string, ask ProjectAsk) (project.Loaded, error) {
	l, err := loadProject(ctx, p, ask.NamesFile, start, pinFile)
	if err != nil {
		return project.Loaded{}, projectNotReady(err)
	}
	rec, err := projectRecords(p, ask.NamesFile, l, ask.Files)
	if err != nil {
		return project.Loaded{}, fmt.Errorf("read the project's records: %w", err)
	}
	if l, err = atLock(ctx, p, ask.NamesFile, l, rec.Lock); err != nil {
		return project.Loaded{}, projectNotReady(err)
	}
	l.Records = rec // the lock's commit and file digests, which the book and the pairs are held to
	return l, nil
}

// readProject loads the project at start with the pin at pinFile and its
// explain index: the kept one where it still holds, else one built from the
// book the pin names, and kept. A pin or a book that is not ready is
// ErrNotReady.
func readProject(ctx context.Context, p port.Ports, start, pinFile string, ask ProjectAsk) (*projectRead, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	l, err := loadAtLock(ctx, p, start, pinFile, ask)
	if err != nil {
		return nil, err
	}
	here, err := hereOf(p.Tree, l.Root, start)
	if err != nil {
		return nil, err
	}
	r := &projectRead{p: p, l: l, ask: ask, here: here}
	var held *model.Book
	r.book = func() (model.Book, error) {
		if held != nil {
			return *held, nil
		}
		b, err := bookAtLock(ctx, p, l, ask)
		if err != nil {
			return model.Book{}, err
		}
		held = &b
		return b, nil
	}
	var failed error // what the cold build said, kept apart from the cache's own
	build := func() (project.Index, error) {
		b, err := r.book()
		if err == nil {
			var idx project.Index
			if idx, err = builtIndex(ctx, p, l, ask, b); err == nil {
				return idx, nil
			}
		}
		failed = err
		return project.Index{}, err
	}
	c, ok, err := ask.Kept.cache(p)
	if err != nil {
		return nil, err
	}
	key, keyed := project.BookKey(l)
	if !ok || !keyed {
		r.idx, err = build() // a folder book or a machine with no cache keeps none
		return r, err
	}
	r.cache, r.kept = c, true
	if r.idx, _, err = c.Explain(l, project.Names(ask.Files).Lock, key, build); err != nil {
		if failed != nil {
			return nil, failed
		}
		// the index could not be kept: build it for this run
		if r.idx, err = build(); err != nil {
			return nil, err
		}
		r.kept = false
	}
	return r, nil
}

// targetsOf are the targets the release's preset binds tool at, in its order.
func (r *projectRead) targetsOf(tool string) []model.TargetType {
	var out []model.TargetType
	for _, b := range r.idx.Preset {
		if t := model.TargetType(b.Target); b.Tool == tool && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}

// toolsOf are the tools the release's preset binds, in its order.
func (r *projectRead) toolsOf() []string {
	var out []string
	for _, b := range r.idx.Preset {
		if !slices.Contains(out, b.Tool) {
			out = append(out, b.Tool)
		}
	}
	return out
}

// configOf is the config files of tool at the project's root: the nearest of
// the names its reader gives, none when the project has none.
func (r *projectRead) configOf(tool string) ([]project.ConfigFile, error) {
	for _, rd := range r.ask.Readers.Rows {
		if rd.Tool == tool && len(rd.Files) > 0 {
			files, err := project.ConfigSet(r.p.Tree, r.l, []project.ToolFiles{{Tool: tool, Files: rd.Files}}, "")
			if err != nil {
				return nil, fmt.Errorf("find the config of %s: %w", tool, err)
			}
			return files, nil
		}
	}
	return nil, nil
}

// entriesOf are the entries of tool's effective config at target: the kept
// ones where the config set is the one they were read for, else its plugin's
// answer, kept.
func (r *projectRead) entriesOf(ctx context.Context, tool string, target model.TargetType, files []project.ConfigFile) ([]plugin.Entry, error) {
	read := func() ([]plugin.Entry, error) { return r.readEntries(ctx, tool, target, files) }
	if !r.kept {
		return read()
	}
	version, err := r.ask.Plugins.installed(ctx)
	if err != nil {
		return nil, err
	}
	// a plugin may answer from the names the repository tracks, so a kept
	// answer is old once they change
	tracked := trackedFiles(ctx, r.l.Root, r.ask.OpenHistory)
	if tracked.Known {
		version += "\x00" + digest.Hex([]byte(strings.Join(slices.Concat(tracked.Paths, tracked.Submodules), "\x00")))
	}
	set, err := project.ConfigSetDigest(r.p.Tree, r.l, tool+"/"+string(target), version, files)
	if err != nil {
		return nil, fmt.Errorf("digest the config of %s: %w", tool, err)
	}
	got, _, err := r.cache.Config(r.l, set, read)
	if err != nil {
		return nil, fmt.Errorf("read the config of %s: %w", tool, err)
	}
	return got, nil
}

// readEntries asks tool's installed plugin for the entries of the config in
// files, as the check asks it. A tool with no plugin is the refusal the check
// gives.
func (r *projectRead) readEntries(ctx context.Context, tool string, target model.TargetType, files []project.ConfigFile) ([]plugin.Entry, error) {
	book, err := r.book()
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return r.ask.entriesOf(ctx, book.Identity.Tested, tool, plugin.Target(target), "", nil)
	}
	data, err := r.p.Tree.Read(r.l.Root, files[0].Path)
	if err != nil {
		return nil, fmt.Errorf("%s cannot be read: %w", files[0].Path, err)
	}
	return r.ask.entriesOf(ctx, book.Identity.Tested, tool, plugin.Target(target), files[0].Path, data)
}

// toolRow is tool's row: its config files and the observation of each entry,
// at each target the release binds it at.
func (r *projectRead) toolRow(ctx context.Context, tool string) model.ProjectTool {
	row := model.ProjectTool{Tool: tool, Files: []string{}, Observations: []model.ObservedEntry{}}
	if r.ask.Readers.Refused != "" {
		row.Unknown = "the tool configs were not read: " + r.ask.Readers.Refused
		return row
	}
	if slices.ContainsFunc(r.ask.Readers.Rows, func(rd Reader) bool { return rd.Tool == tool && rd.RuleFiles != nil }) {
		row.Unknown = "the tool keeps its rules in files of their own, which explain does not read yet; gragas check compares only its rules bound at rung 0"
		return row
	}
	files, err := r.configOf(tool)
	if err != nil {
		row.Unknown = err.Error()
		return row
	}
	for _, f := range files {
		row.Files = append(row.Files, f.Path)
	}
	preset := r.idx.PresetEntries()
	tracked, base := trackedFiles(ctx, r.l.Root, r.ask.OpenHistory), ""
	if len(files) > 0 && path.Dir(files[0].Path) != "." {
		base = path.Dir(files[0].Path)
	}
	for _, target := range r.targetsOf(tool) {
		entries, err := r.entriesOf(ctx, tool, target, files)
		if err != nil {
			row.Unknown = err.Error()
			row.Observations = nil
			return row
		}
		for _, o := range link.Observe(tool, target, entries, preset).Entries {
			seen := r.observed(tool, target, o)
			r.sayMasked(&seen, tracked, base, o.Key, entries)
			row.Observations = append(row.Observations, seen)
		}
	}
	return row
}

// sayMasked gives seen what it quotes of the config, its reason and its
// exceptions, with the names of the names list masked; a list that cannot be
// read is said instead of what it might hide.
func (r *projectRead) sayMasked(seen *model.ObservedEntry, tracked audit.TrackedFiles, base, key string, entries []plugin.Entry) {
	excepts := len(exceptLines(tracked, base, key, entries, plugin.Shown)) > 0
	if !excepts && seen.Reason == "" {
		return
	}
	names, _, err := readBookNames(r.p.Owned, r.ask.NamesFile)
	if err != nil {
		if seen.Reason != "" {
			seen.Reason = "its reason is not shown: the names list was not read"
		}
		if excepts {
			seen.Except = []string{"its exceptions are not shown: the names list was not read"}
		}
		return
	}
	show := maskedShown(names)
	seen.Reason = show(seen.Reason)
	seen.Except = exceptLines(tracked, base, key, entries, show)
}

// hereOf is where the working folder start is below the repository's root,
// "" for the root itself.
func hereOf(tree port.Tree, root model.Root, start string) (string, error) {
	if start == string(root) {
		return "", nil
	}
	rel, err := tree.Within(root, start)
	if err != nil {
		return "", fmt.Errorf("place the working folder %s in the repository %s: %w", start, root, err)
	}
	return rel, nil
}
