package link

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// Held is how one entry of a tool's config stands against what the release
// expects there.
type Held struct {
	Key  string
	Word HeldWord
	// Rules are the rules that stand behind the entry, none for an entry no
	// binding names.
	Rules []model.RuleID
	// Reason says why the entry differs or was not judged, "" for the other
	// words.
	Reason string
}

// HeldWord is the word of a Held.
type HeldWord string

// The words. NotJudged is the release's fault and never the project's.
const (
	HeldAsSet     HeldWord = "as-set"
	HeldTighter   HeldWord = "tighter"
	HeldWeaker    HeldWord = "weaker"
	HeldOff       HeldWord = "off"
	HeldDiffers   HeldWord = "differs"
	HeldAbsent    HeldWord = "absent"
	HeldUnmapped  HeldWord = "unmapped"
	HeldNotJudged HeldWord = "not-judged"
)

// HeldEntry is one entry that rules stand behind, the bindings of one tool, target
// and key joined.
type HeldEntry struct {
	Key string
	// On is whether the bindings set the entry on.
	On    bool
	Rules []model.RuleID
}

// HeldAgainst gives a word for each bound entry, in the order of bound, then one
// for each other entry that the project's config and the release's own file
// hold differently. want is what the tool's plugin reads from the release's
// file and got what it reads from the project's, both by the same plugin and
// tool version, so that defaults and spellings are the same on both sides.
//
// What is expected is never taken from a binding: an option the project adds
// is a difference, though no binding names it.
func HeldAgainst(bound []HeldEntry, want, got []plugin.Entry) []Held {
	wants, gots := byKey(want), byKey(got)
	var out []Held
	named := map[string]bool{}
	for _, b := range bound {
		named[b.Key] = true
		w := wants[b.Key]
		h := Held{Key: b.Key, Rules: b.Rules}
		if b.On && (len(w) == 0 || !w[0].On) {
			h.Word, h.Reason = HeldNotJudged, "the release's own file does not read the entry back as on"
		} else {
			h.Word, h.Reason = heldWord(w, gots[b.Key])
		}
		out = append(out, h)
	}
	for _, e := range slices.Concat(want, got) {
		if named[e.Key] {
			continue
		}
		named[e.Key] = true
		if word, reason := heldWord(wants[e.Key], gots[e.Key]); word != HeldAsSet {
			out = append(out, Held{Key: e.Key, Word: HeldUnmapped, Reason: reason})
		}
	}
	return out
}

func byKey(entries []plugin.Entry) map[string][]plugin.Entry {
	out := map[string][]plugin.Entry{}
	for _, e := range entries {
		out[e.Key] = append(out[e.Key], e)
	}
	return out
}

// sameExcepts says whether both sides hold the same exceptions, by what each
// says. A plugin judges each exception by itself, so their order says nothing.
func sameExcepts(want, got []plugin.Except) bool {
	texts := func(list []plugin.Except) []string {
		out := make([]string, 0, len(list))
		for _, x := range list {
			b, err := canon.Encode(x.ToCanon(), canon.Canonical)
			if err != nil {
				b = []byte(err.Error())
			}
			out = append(out, string(b))
		}
		slices.Sort(out)
		return out
	}
	return slices.Equal(texts(want), texts(got))
}

// heldWord is the word for the entries of one key. An entry that is off, or
// not there, is below every entry that is on.
func heldWord(want, got []plugin.Entry) (HeldWord, string) {
	if len(want) > 1 {
		return HeldNotJudged, fmt.Sprintf("the release's own file holds the entry %d times, so no one of them is the one that runs", len(want))
	}
	if len(got) > 1 {
		return HeldDiffers, fmt.Sprintf("the config holds the entry %d times, so no one of them is the one that runs", len(got))
	}
	wanted, runs := len(want) == 1 && want[0].On, len(got) == 1 && got[0].On
	switch {
	case !wanted && !runs:
		return HeldAsSet, ""
	case !wanted:
		return HeldTighter, ""
	case len(got) == 0:
		return HeldAbsent, ""
	case !runs:
		return HeldOff, ""
	}
	w, g := want[0], got[0]
	if (w.Severity == nil) != (g.Severity == nil) {
		return HeldDiffers, "a severity is given on one side only"
	}
	rank := same
	if w.Severity != nil {
		was, is := severityRank(model.Severity(*w.Severity)), severityRank(model.Severity(*g.Severity))
		if was < 0 || is < 0 {
			return HeldDiffers, "a severity is no severity of the engine"
		}
		rank = sign(is - was)
	}
	switch {
	case rank == looser:
		return HeldWeaker, ""
	case slices.ContainsFunc(g.Except, partial):
		return HeldDiffers, "a setting of the entry was not read whole"
	case stable(plain(w.Value)) != stable(plain(g.Value)):
		return HeldDiffers, "the value differs from the release's"
	case stable(plain(w.Options)) != stable(plain(g.Options)):
		return HeldDiffers, "the options differ from the release's"
	case !sameExcepts(w.Except, g.Except):
		return HeldDiffers, "the entry's exceptions differ from the release's"
	case rank == tighter:
		return HeldTighter, ""
	}
	return HeldAsSet, ""
}
