package coreapi

// The release's rule file of a tool that extends, cut to the project's rules.

import (
	"context"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// narrow puts, in the place of the release's rule file in side, the file the
// plugin builds of the rules judged here, so that the whole is not read. It
// does so only where every document of that part stands byte for byte in the
// release's file, so that nothing read is the installed plugin's own, and
// where each of those entries comes back from it. On anything else the whole
// file is left to be read.
func (f *placeFill) narrow(ctx context.Context, tree port.Tree, held release.Fetched, pl port.Plugin, bs []audit.Binding, side releaseSide) {
	m := pl.Manifest()
	if m.Config == nil || m.Config.RuleFiles == nil || f.read == nil || f.unchained != nil {
		return
	}
	reader := toolReader{manifest: m, entries: f.read}
	names, as := reader.presetNames()
	if len(names) != 1 {
		return
	}
	whole, there := side.presets[names[0]]
	all, _ := shippableBy(f.book, f.chain, map[string]port.Plugin{m.Tool: pl})
	wanted := f.judgedHere(m, bs, all[m.Tool])
	if !there || len(wanted) == 0 {
		return
	}
	// every rule that shares a key is built with it, as the release builds it
	entries := slices.DeleteFunc(all[m.Tool], func(e link.Entry) bool {
		return !slices.ContainsFunc(wanted, func(b boundEntry) bool { return b.Key == e.Binding.Key })
	})
	built, err := completedPreset(ctx, tree, held, f.book, pl, entries)
	if err != nil || len(built) != 1 {
		return
	}
	part, there := built[names[0]]
	if there && partOf(part, whole) && reader.allBack(ctx, as, part, wanted) {
		side.presets[names[0]] = part
	}
}

// judgedHere are the entries of m's tool that the release's file is read for:
// those of bs that are not left to wait. A withheld one is judged too, and the
// file holds its key only where shipped, what the release ships, has an entry
// of that key and target of another rule.
func (f *placeFill) judgedHere(m plugin.Tool, bs []audit.Binding, shipped []link.Entry) []boundEntry {
	return boundIn(f.book, func(rule model.Rule, bd model.Binding) bool {
		return standsFor(rule.ID, bd, m.Tool, bs) && !f.waits[waitingBinding{string(rule.ID), m.Tool, bd.Key}] &&
			(!f.chain.Withholds(bd.Ref(rule.ID)) || slices.ContainsFunc(shipped, func(e link.Entry) bool {
				return e.Binding.Key == bd.Key && e.Binding.Target == bd.Target
			}))
	})
}

// allBack reports whether the plugin reads each of wanted back from data, on
// where it is bound on.
func (r toolReader) allBack(ctx context.Context, name string, data []byte, wanted []boundEntry) bool {
	read := map[model.TargetType][]plugin.Entry{}
	for _, b := range wanted {
		entries, asked := read[b.Target]
		if !asked {
			got, err := r.ask(ctx, plugin.Target(b.Target), name, data)
			if err != nil || got.Uncompared != "" {
				return false
			}
			entries, read[b.Target] = got.Entries, got.Entries
		}
		if !slices.ContainsFunc(entries, func(e plugin.Entry) bool { return e.Key == b.Key && (e.On || !b.On) }) {
			return false
		}
	}
	return true
}

// partOf reports whether part opens with whole's comment lines and each of its
// documents is one of whole's, byte for byte.
func partOf(part, whole []byte) bool {
	head, docs := documents(part)
	wholeHead, all := documents(whole)
	if head != wholeHead {
		return false
	}
	left := map[string]int{}
	for _, d := range all {
		left[d]++
	}
	for _, d := range docs {
		if left[d] == 0 {
			return false
		}
		left[d]--
	}
	return true
}

// documents cuts a rule file into the comment lines it opens with and its
// documents, at each line that is exactly ---.
func documents(data []byte) (head string, docs []string) {
	lines := strings.SplitAfter(string(data), "\n")
	for len(lines) > 0 && strings.HasPrefix(lines[0], "#") {
		head, lines = head+lines[0], lines[1:]
	}
	var doc strings.Builder
	for _, line := range lines {
		if line == "---\n" || line == "---" {
			docs = append(docs, doc.String())
			doc.Reset()
			continue
		}
		doc.WriteString(line)
	}
	return head, append(docs, doc.String())
}

// onTrial says whether the rule id is on trial.
func (f *placeFill) onTrial(id model.RuleID) bool {
	return slices.ContainsFunc(f.book.Rules, func(r model.Rule) bool { return r.ID == id && r.Status == model.Trial })
}

// placesSaid are the sentences on the places of the rules that apply, as
// their bindings' fills and the pin's places give them. No plugin is opened.
func placesSaid(book model.Book, pinned map[string]any, groups []model.StatusGroup) []string {
	applies := map[model.RuleID]bool{}
	for _, g := range groups {
		for _, r := range g.Rules {
			applies[r.ID] = true
		}
	}
	return placesOfRules(book, pinned, applies)
}

// placesOfRules are placesSaid's sentences for the rules of applies.
func placesOfRules(book model.Book, pinned map[string]any, applies map[model.RuleID]bool) []string {
	f, err := newPlaceFill(book, pinned)
	if err != nil {
		return []string{"the places were not filled: " + err.Error()}
	}
	for _, rule := range book.Rules {
		if !applies[rule.ID] {
			continue
		}
		f.filledFor(rule, func(_ model.Binding, filled link.Filled, err error) {
			if err != nil {
				f.say(string(rule.ID) + ": " + err.Error())
				return
			}
			f.tell(rule.ID, filled)
		})
	}
	out := make([]string, len(f.rows))
	for i, row := range f.rows {
		out[i] = row.Msg
	}
	return out
}
