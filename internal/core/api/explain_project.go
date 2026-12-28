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
	"github.com/birdtable/gragas/internal/core/format"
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
	// units are the folders that hold a manifest, the pin's first, and unit
	// the one answered for, "" for the pin's (unitsFor).
	units []string
	unit  string
	// noProject says why a folder above the path asked is no nested project.
	noProject string
	// undecided are, for a path, the rules not decided there (rowsAt).
	undecided []model.RuleID
	// names is the names list, nil for none, read before the project is.
	names *format.Names
	book  func() (model.Book, error)
	// joined is the preset as preset answers it, nil until asked.
	joined []model.PresetEntry
	// judged says which rules are judged in some package, set with joined.
	judged func(model.RuleID) bool
}

// loadAtLock loads the project at start and reads it at the release its lock
// names, not the pin's: until upgrade runs the answer is the lock's (S14).
// Which copies it takes is ask.readers' to say.
func loadAtLock(ctx context.Context, p port.Ports, start, pinFile string, ask ProjectAsk) (project.Loaded, error) {
	rd := ask.readers(p)
	l, err := loadProject(p, ask.NamesFile, start, pinFile)
	if err != nil {
		return project.Loaded{}, projectNotReady(err)
	}
	rec, err := projectRecords(p, ask.NamesFile, l, ask.Files)
	if err != nil {
		return project.Loaded{}, fmt.Errorf("read the project's records: %w", err)
	}
	if l, err = atLock(ctx, p, rd, ask.NamesFile, l, rec.Lock); err != nil {
		return project.Loaded{}, projectNotReady(err)
	}
	l.Records = rec // the lock's commit and file digests, which the book and the pairs are held to
	return l, nil
}

// readProject loads the project at start with the pin at pinFile and its
// explain index: the kept one where it still holds, else one built from the
// book the pin names, and kept. A pin or a book that is not ready is
// ErrNotReady.
func readProject(ctx context.Context, p port.Ports, start, pinFile string, ask listedAsk) (*projectRead, error) {
	ask.Plugins.Plugins = maskingPlugins(ask.Plugins.Plugins, ask.names)
	l, err := loadAtLock(ctx, p, start, pinFile, ask.ProjectAsk)
	if err != nil {
		return nil, err
	}
	here, err := hereOf(p.Tree, l.Root, start)
	if err != nil {
		return nil, err
	}
	r := &projectRead{p: p, l: l, ask: ask.ProjectAsk, here: here, names: ask.names}
	var held *model.Book
	r.book = func() (model.Book, error) {
		if held != nil {
			return *held, nil
		}
		b, err := bookAtLock(ctx, p, l, ask.ProjectAsk)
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
			if idx, err = builtIndex(ctx, p, l, ask.ProjectAsk, b); err == nil {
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

// preset is the index's preset with the options of each entry joined over the
// rules judged in some package, as the build writes them.
func (r *projectRead) preset(ctx context.Context) ([]model.PresetEntry, error) {
	if r.joined != nil {
		return r.joined, nil
	}
	repo, err := r.p.Tree.FS(r.l.Root)
	if err != nil {
		return nil, fmt.Errorf("open the project to read: %w", err)
	}
	units, _, _, err := projectUnits(ctx, r.p, repo, r.l, r.ask, r.idx.Implies)
	if err != nil {
		return nil, fmt.Errorf("read the project's packages: %w", err)
	}
	rules := make([]model.Rule, len(r.idx.Rows))
	for i, row := range r.idx.Rows {
		rules[i] = ruleOfIndexed(row)
	}
	r.judged = judgedIn(units, rules)
	r.joined = link.JoinedPreset(r.idx.PresetEntries(), r.idx.ByHand, func(i int) bool { return r.judged(model.RuleID(r.idx.Preset[i].Rule)) })
	return r.joined, nil
}

// toolRow is tool's row in the unit at dir: its config files and the
// observation of each entry, at each target the release binds it at.
func (r *projectRead) toolRow(ctx context.Context, tool, dir string) model.ProjectTool {
	row := model.ProjectTool{Tool: tool, Files: []string{}, Observations: []model.ObservedEntry{}}
	if r.ask.Readers.Refused != "" {
		row.Unknown = "the tool configs were not read: " + r.ask.Readers.Refused
		return row
	}
	if m, found, err := r.manifestOf(ctx, tool); err != nil {
		row.Unknown = err.Error()
		return row
	} else if found && m.Config != nil && m.Config.RuleFiles != nil {
		return r.ruleFileRow(ctx, row, m, dir)
	}
	files, err := r.configOf(ctx, tool, dir)
	if err != nil {
		row.Unknown = err.Error()
		return row
	}
	for _, f := range files {
		row.Files = append(row.Files, f.Path)
	}
	preset, err := r.preset(ctx)
	if err != nil {
		row.Unknown = err.Error()
		return row
	}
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
		held, err := r.heldWords(ctx, tool, target, entries)
		if err != nil {
			row.Unknown, row.Observations = err.Error(), nil
			return row
		}
		for _, o := range link.Observe(tool, target, entries, preset).Entries {
			if said, ok := held[o.Key]; ok {
				o.Word, o.Reason = said.word, said.reason
			}
			seen := r.observed(tool, target, o)
			r.sayMasked(&seen, tracked, base, o.Key, entries)
			row.Observations = append(row.Observations, seen)
		}
	}
	return row
}

// sayMasked gives seen what it quotes of the config, its reason and its
// exceptions, each masked by the names list and then escaped.
func (r *projectRead) sayMasked(seen *model.ObservedEntry, tracked audit.TrackedFiles, base, key string, entries []plugin.Entry) {
	show := maskedShown(r.names)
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
