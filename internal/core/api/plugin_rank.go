package coreapi

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// UnservedTools is a read ended by a value of a tool that no installed plugin
// serves: what the value is worth against another is the plugin's word alone
// (its rank op), and no adapter of the engine answers in its
// place. It matches ErrNotReady, and the ending names the install.
type UnservedTools struct {
	Tools []string
}

func (e *UnservedTools) Error() string {
	reads := ", so a value of it cannot be ranked"
	if len(e.Tools) > 1 {
		reads = ", so a value of theirs cannot be ranked"
	}
	return "no plugin is installed for " + strings.Join(e.Tools, ", ") + reads
}

// Unwrap is ErrNotReady.
func (e *UnservedTools) Unwrap() error { return ErrNotReady }

// PluginNext is the line to type after a read ended by the plugins, or by a pin
// with no rulebooks member, which each of its callers may meet first: the
// install of a tool no plugin serves, what to do about a lock that lacks a row,
// the one approval of a project's plugins, the approval of one Open refuses
// anywhere else, the listing where the newest version of one is not known or
// does not open, or how to get a release its source did not confirm; false for
// any other error. PluginProse says when it is no line but words.
func PluginNext(err error) (string, bool) {
	if _, ok := errors.AsType[*UnservedTools](err); ok {
		return "gragas plugin add <folder>", true
	}
	if _, ok := errors.AsType[*UnrowedLock](err); ok {
		return rowsAnew, true
	}
	if listsNoRulebook(err) {
		return pinAnew, true
	}
	if _, ok := errors.AsType[*UnapprovedLock](err); ok {
		return "gragas plugin approve --from-lock", true
	}
	if u, ok := errors.AsType[*UnapprovedPlugin](err); ok {
		return "gragas plugin approve " + u.Ref.Name + "@" + u.Ref.Version, true
	}
	if _, ok := errors.AsType[*newestUnread](err); ok {
		return "gragas plugin list", true
	}
	if isUnrunPlugin(err) {
		// otherwise the compile ran over its time, or the system refused the
		// compiler
		if errors.Is(err, port.ErrModule) {
			return "gragas plugin list", true
		}
		return "gragas version", true
	}
	if u, ok := errors.AsType[*unconfirmedCopy](err); ok {
		return u.next(), true
	}
	return "", false
}

// PluginProse says that what PluginNext gives for err is what to do in words.
func PluginProse(err error) bool {
	if _, ok := errors.AsType[*unconfirmedCopy](err); ok {
		return true
	}
	_, ok := errors.AsType[*UnrowedLock](err)
	return ok || listsNoRulebook(err)
}

// presetChain is the resolved chain of book, the rulebook at root, as its
// check reads it: what its presets hold is what its check judged. A tool no
// plugin serves ranks no value and writes no preset, so its two texts are two
// values and the read goes on; a plugin that is refused, or fails to open,
// rank or close, ends it (fail closed).
func presetChain(ctx context.Context, p port.Ports, root model.Root, book model.Book) (model.Book, model.Chain, error) {
	rk := newRankers(p.Plugins, root).reading(book.Identity)
	book = rk.told(ctx, book)
	chain := link.ChainOf(book, rk.of(ctx))
	if err := rk.close(); err != nil {
		if _, ok := errors.AsType[*UnservedTools](err); !ok {
			return model.Book{}, model.Chain{}, err
		}
	}
	return book, chain, nil
}

// told is book with each binding's MembersAdd as the plugin of its tool says
// it (link.Told): the chain, the presets and check all join by it. Nothing is
// opened for a book whose entries bring the same options from every binding. A
// plugin that fails to open is the error close gives.
func (r *rankers) told(ctx context.Context, book model.Book) model.Book {
	var all []model.Binding
	for _, rule := range book.Rules {
		if rule.Status == model.Active || rule.Status == model.Trial {
			all = append(all, rule.Bindings...)
		}
	}
	if !link.Differing(all) {
		return book
	}
	r.open(ctx)
	return link.Told(book, r.membersAdd)
}

// membersAdd is the options members_add of tool's open plugin lists for key.
func (r *rankers) membersAdd(tool, key string) []string {
	pl, ok := r.by[tool]
	if !ok {
		return nil
	}
	for _, a := range pl.Manifest().MembersAdd {
		if a.Key == key {
			return a.Options
		}
	}
	return nil
}

// toldEntries sets on preset what told sets on a book's bindings.
func toldEntries(ctx context.Context, plugins port.Plugins, root model.Root, preset []model.PresetEntry) {
	all := make([]model.Binding, len(preset))
	for i, e := range preset {
		all[i] = e.Binding
	}
	if root == "" || !link.Differing(all) {
		return
	}
	rk := newRankers(plugins, root)
	rk.open(ctx)
	said := make([][]string, len(preset))
	for i, e := range preset {
		said[i] = rk.membersAdd(e.Binding.Tool, e.Binding.Key)
	}
	if rk.close() != nil {
		return
	}
	for i := range preset {
		preset[i].Binding.MembersAdd = said[i]
	}
}

// toldBook is book as told gives it, for a read that goes on where a plugin
// does not open and says so itself: its fact is then not given, so nothing of
// its entries joins.
func toldBook(ctx context.Context, plugins port.Plugins, root model.Root, book model.Book) model.Book {
	if root == "" {
		return book
	}
	rk := newRankers(plugins, root).reading(book.Identity)
	told := rk.told(ctx, book)
	if rk.close() != nil {
		return book
	}
	return told
}

// rankers are the rank ops of the plugins installed under root, by the tool
// each serves. Nothing is opened until a value is ranked: a read whose values
// are all the same as text calls no plugin. The first rank opens the newest
// version of every installed plugin and keeps one of each tool, as
// chosenPlugins chooses it. The rest are closed; close closes those kept. A
// plugin that is refused, fails to open or fails a rank is the error the read ends on, the first one kept: a
// rank it did not give is unknown, never the same (fail closed).
type rankers struct {
	plugins port.Plugins
	root    model.Root
	// tested is the tested set of the book being read, whose version of a
	// tool the plugin is asked to rank at.
	tested *model.Tested
	// handWritten are the tools the book's identity lists as hand-written:
	// no plugin is asked to rank a value of one, and none is wanted, so a
	// pair of one ranks unknown and never ends the read not ready.
	handWritten []string
	// calls, when set, bounds the rank calls with the command's plugin calls.
	calls slots

	opened   bool
	by       map[string]port.Plugin
	unserved []string
	err      error
}

func newRankers(plugins port.Plugins, root model.Root) *rankers {
	return &rankers{plugins: plugins, root: root}
}

// reading is r for the book of id: its tested set and its hand-written tools.
func (r *rankers) reading(id model.RulebookIdentity) *rankers {
	r.tested, r.handWritten = id.Tested, id.HandWrittenPresets
	return r
}

// of is the Rank of each tool's plugin over a value, over ctx. A tool no plugin
// serves ranks every pair unknown and is kept, to end the read not ready.
func (r *rankers) of(ctx context.Context) func(tool string) link.Rank {
	return r.ofAspect(ctx, plugin.AspectValue)
}

// ofAspect is of over one aspect of an entry.
func (r *rankers) ofAspect(ctx context.Context, aspect plugin.Aspect) func(tool string) link.Rank {
	return func(tool string) link.Rank {
		return func(key string, preset, found canon.Value) plugin.Word {
			return r.rank(ctx, tool, aspect, key, preset, found)
		}
	}
}

func (r *rankers) rank(ctx context.Context, tool string, aspect plugin.Aspect, key string, preset, found canon.Value) plugin.Word {
	if slices.Contains(r.handWritten, tool) {
		return plugin.WordUnknown
	}
	r.open(ctx)
	if r.err != nil {
		return plugin.WordUnknown
	}
	pl, ok := r.by[tool]
	if !ok {
		if !slices.Contains(r.unserved, tool) {
			r.unserved = append(r.unserved, tool)
		}
		return plugin.WordUnknown
	}
	m := pl.Manifest()
	if !slices.Contains(m.Provides, plugin.OpRank) {
		// as for a hand-written tool: nothing can say what the pair is worth
		return plugin.WordUnknown
	}
	version, err := r.versionOf(tool, m.ToolVersions)
	if err != nil {
		r.err = fmt.Errorf("the plugin %s %s serves no version of %s to rank at: %w", m.Name, m.Version, tool, err)
		return plugin.WordUnknown
	}
	resp, err := inSlot(ctx, r.calls, plugin.RankRequest{ToolVersion: version,
		Pairs: []plugin.Pair{{Key: key, Aspect: aspect, Preset: preset, Found: found}}}, pl.Rank)
	if err == nil && len(resp.Words) != 1 {
		err = fmt.Errorf("it gave %d words for one pair", len(resp.Words))
	}
	if err != nil {
		r.err = fmt.Errorf("the plugin %s %s could not rank %s at %s: %w", m.Name, m.Version, tool, key, err)
		return plugin.WordUnknown
	}
	return resp.Words[0]
}

// versionOf is the version of tool the plugin ranks at: the tested set's,
// where it names one the plugin's range serves, else the first version the
// range serves at its ends.
func (r *rankers) versionOf(tool, spec string) (string, error) {
	vr, err := link.ParseRange(spec)
	if err != nil {
		return "", fmt.Errorf("parse the version range: %w", err)
	}
	if r.tested != nil {
		for _, v := range r.tested.Tools {
			if v.Name != tool {
				continue
			}
			if in, err := link.InRange(vr, v.Version); err == nil && in {
				return v.Version, nil
			}
		}
	}
	served, _, err := rangeEnds(spec)
	if err != nil {
		return "", err
	}
	if len(served) == 0 {
		return "", fmt.Errorf("the range %s serves no version", spec)
	}
	return served[0], nil
}

// open opens the installed plugins once, keeping the one of each tool that
// chosenPlugins chooses.
func (r *rankers) open(ctx context.Context) {
	if r.opened {
		return
	}
	r.opened = true
	r.by, r.err = chosenPlugins(ctx, r.plugins, r.root, r.tested)
	if r.by == nil {
		r.by = map[string]port.Plugin{}
	}
}

// close closes every plugin kept open, and is the error the read ends on: the
// first a plugin gave, else a tool no plugin serves, else one of the closes.
func (r *rankers) close() error {
	var closed error
	for _, tool := range slices.Sorted(maps.Keys(r.by)) {
		pl := r.by[tool]
		if err := pl.Close(); err != nil && closed == nil {
			m := pl.Manifest()
			closed = fmt.Errorf("the plugin %s %s could not be closed: %w", m.Name, m.Version, err)
		}
	}
	r.by = nil
	switch {
	case r.err != nil:
		return r.err
	case len(r.unserved) > 0:
		return &UnservedTools{Tools: slices.Sorted(slices.Values(r.unserved))}
	}
	return closed
}
