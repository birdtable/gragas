package coreapi

import (
	"context"
	"errors"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// placeFillOf is what fills the places of the release from, nil with no
// release. A pin whose places the release refuses fills none: a finding at the
// pin says why, the rules with no place are still checked, and a tool with one
// is not compared.
func (p *pluginTools) placeFillOf(ctx context.Context, a AuditPlugins, from *pinnedRelease) (*placeFill, []model.NotChecked) {
	if from == nil {
		return nil, nil
	}
	fill, err := newPlaceFill(p.book, p.pinned)
	if err == nil {
		fill.reads(p.modules)
		fill.placed = p.placed
		fill.given = p.given
		if a.Root != "" {
			_, fill.chain, fill.unchained = presetChain(ctx, port.Ports{Plugins: a.Plugins}, a.Root, settledByLeftOut(p.book, goneOf(p.pinOut, func(r model.Rule) bool { return p.judged == nil || p.judged(r.ID) })))
			// the shared read run is not named yet, so this read is a run of
			// its own, and Reads keeps its answer for the comparison
			a.shared = nil
			// it reads the release's own files alone, by their bare names
			own := a
			own.released = true
			fill.read = own.entries(p.book.Identity.Tested, nil)
		}
		return fill, nil
	}
	if fill, err = newPlaceFill(p.book, nil); err != nil {
		return nil, []model.NotChecked{{Msg: "the places were not filled: " + p.show(err.Error())}}
	}
	fill.placed = p.placed
	fill.unchained = errors.New("the release refuses the pin's places")
	return fill, nil
}

// unheldExtending leaves out each binding of entries that fills from a place: a
// tool that extends a preset merges no file, so no place reaches its config.
func (f *placeFill) unheldExtending(tool string, entries []link.Entry) {
	for _, e := range entries {
		for _, b := range e.Bound {
			if b.Binding.Fills == nil {
				continue
			}
			f.waits[waitingBinding{string(b.Rule), tool, b.Binding.Key}] = true
			f.say(string(b.Rule) + " isn't held: " + tool + " extends a preset, so no place is filled into its config")
		}
	}
}

// stood is out with b behind the entry of its key and target, at holding where
// each entry stands.
func stood(out []link.Entry, at map[[2]string]int, b link.Bound) []link.Entry {
	k := [2]string{b.Binding.Key, string(b.Binding.Target)}
	i, there := at[k]
	if !there {
		i = len(out)
		at[k] = i
		out = append(out, link.Entry{Binding: b.Binding})
	}
	out[i].Bound = append(out[i].Bound, b)
	return out
}
