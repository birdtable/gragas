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
	"encoding/json"
	"fmt"
	"slices"
	"strings"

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
	// layers are, for a path, what the lines of the packages do there.
	layers []string
	// names is the names list, nil for none, read before the project is.
	names *format.Names
	book  func() (model.Book, error)
	// joined is the preset as preset answers it, nil until asked.
	joined []model.PresetEntry
	// judged says which rules are judged in some package, set with joined.
	judged func(model.RuleID) bool
	// taken are the project's packages, set with judged.
	taken []unit
}

// loadAtLock loads the project at start and reads it at the release its lock
// names, not the pin's: until upgrade runs the answer is the lock's (S14).
// Which copies it takes is ask.readers' to say.
func loadAtLock(ctx context.Context, p port.Ports, start, pinFile string, ask ProjectAsk) (project.Loaded, error) {
	rd := ask.readers(p)
	l, err := loadTried(p, ask, start, pinFile)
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
	if ask.Unreleased != "" {
		ask.ProjectAsk = writingNothing(ask.ProjectAsk)
	}
	l, err := loadAtLock(ctx, p, start, pinFile, ask.ProjectAsk)
	if err != nil {
		return nil, err
	}
	here, err := hereOf(p.Tree, l.Root, start)
	if err != nil {
		return nil, err
	}
	// where the project lies is ofProject's to say, as it says it for check
	ask.Plugins = ask.Plugins.ofProject(p.Tree, l, nil)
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
		b = toldBook(ctx, ask.Plugins.Plugins, ask.Plugins.Root, b)
		held = &b
		return b, nil
	}
	var failed error // what the cold build said, kept apart from the cache's own
	keeping := false
	build := func() (project.Index, error) {
		idx, cold, err := r.built(ctx, keeping)
		if cold {
			failed = err
		}
		return idx, err
	}
	c, ok, err := ask.Kept.cache(p)
	if err != nil {
		return nil, err
	}
	key, keyed, err := keptKey(l, dateOf(ask.Today))
	if err != nil {
		return nil, err
	}
	if !ok || !keyed {
		r.idx, err = build() // a folder book or a machine with no cache keeps none
		return r, err
	}
	r.cache, r.kept = c, true
	keeping = true
	if r.idx, _, err = c.Explain(l, project.Names(ask.Files).Lock, key, build); err != nil {
		if failed != nil {
			return nil, failed
		}
		// the index could not be kept: build it for this run
		keeping = false
		if r.idx, err = build(); err != nil {
			return nil, err
		}
		r.kept = false
	}
	return r, nil
}

// keptKey is the key the built index is kept under: false for a book that is
// kept under none.
func keptKey(l project.Loaded, today string) (string, bool, error) {
	key, keyed := project.BookKey(l)
	if !keyed || len(l.Pin.More) == 0 {
		return key, keyed, nil
	}
	key, err := heldKey(key, l.Pin, today)
	return key, true, err
}

// built is the index built from the book. cold says an error of it is the
// build's own, not one that only keeps the index out of the cache.
func (r *projectRead) built(ctx context.Context, keeping bool) (idx project.Index, cold bool, err error) {
	b, err := r.book()
	if err != nil {
		return project.Index{}, true, err
	}
	// observations are read against what holds, not a side that lost
	// where nothing says which holds, the answer says so of the setting
	if held, _, _, unsaid := booksAgree(ctx, r.p, r.l, dateOf(r.ask.Today), b); unsaid == nil {
		b = held
	} else if keeping {
		// built before the plugins answer, it would be read in place of
		// the one made after
		return project.Index{}, false, unsaid
	}
	idx, err = builtIndex(ctx, r.p, r.l, r.ask, b)
	if err != nil {
		return project.Index{}, true, err
	}
	return idx, false, nil
}

// heldKey is key with what else decides the value that holds where a pin lists
// several rulebooks: the pin's lines and the day one of them ends on.
func heldKey(key string, pin model.Pin, day string) (string, error) {
	data, err := json.Marshal(pin)
	if err != nil {
		return "", fmt.Errorf("key the explain index by the pin: %w", err)
	}
	return key + " " + day + " " + digest.Hex(data), nil
}

// targetsOf are the targets the release's preset binds tool at, in its order,
// without those that the tool's plugin in by does not serve: no release ships
// an entry there, so the project's config is not read for one.
func (r *projectRead) targetsOf(tool string, by pluginTools) []model.TargetType {
	var out []model.TargetType
	for _, b := range r.idx.Preset {
		if t := model.TargetType(b.Target); b.Tool == tool && !slices.Contains(out, t) && !by.unserved(model.Binding{Tool: tool, Target: t}) {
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
	units, _, _, err := takenUnits(ctx, r.p, repo, r.l, r.ask, takeOfBook{r.idx.Implies, namedRows(r.idx.Rows)})
	if err != nil {
		return nil, fmt.Errorf("read the project's packages: %w", err)
	}
	rules := make([]model.Rule, len(r.idx.Rows))
	for i, row := range r.idx.Rows {
		rules[i] = ruleOfIndexed(row)
	}
	r.taken, r.judged = units, judgedIn(units, rules)
	entries := r.idx.PresetEntries()
	toldEntries(ctx, r.ask.Plugins.Plugins, r.ask.Plugins.Root, entries)
	r.joined = link.JoinedPreset(entries, r.idx.ByHand, func(i int) bool { return r.judged(model.RuleID(r.idx.Preset[i].Rule)) })
	return r.joined, nil
}
