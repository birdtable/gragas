package coreapi

// What check says of a named place that takes in no file: a rule that fills
// from it is then checked nowhere.

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// emptyPlaces is a row for each place the pin names that takes in no file of
// tracked while files are there that a rule that fills from it is about. For a
// must rule in force the row ends the run; for any other rule it is a line. A
// place that exempts takes in nothing at no cost, and a place of words names no
// file.
func emptyPlaces(book model.Book, pinned map[string]any, ids []model.RuleID, folder string, tracked []string, by waitingLook) []model.NotChecked {
	named, err := newPlaceFill(book, pinned)
	if err != nil || len(pinned) == 0 || !by.known {
		return nil
	}
	none, err := newPlaceFill(book, nil)
	if err != nil {
		return nil
	}
	found := emptyFound{at: map[string]*emptyPlace{}}
	for _, r := range book.Rules {
		if !slices.Contains(ids, r.ID) || len(r.Files) == 0 {
			continue
		}
		for _, label := range byGroup(allWaits(book, r.ID, none.places), named.places) {
			set, _, _ := strings.Cut(label, ".")
			values := heldBy(set, named.places[set])[label]
			place := declaredPlace(book, set)
			if len(values) == 0 || named.places[set].Exempts || place.Shape == "words" || takesAny(tracked, folder, readAs(place, values)) {
				continue
			}
			if match := about(by.look().paths, r.Files); match > 0 {
				found.add(label, place, values, r, match)
			}
		}
	}
	return found.rows()
}

// emptyPlace is a named place that takes in no file: rule is the one its line
// speaks of, a must rule where one fills from it, and must are all of those.
type emptyPlace struct {
	place               model.Place
	values, files, must []string
	rule                model.RuleID
	match               int
}

// emptyFound are the empty places by label, in the order they were found.
type emptyFound struct {
	labels []string
	at     map[string]*emptyPlace
}

// add says that the rule r, with match files, fills from the empty place label.
func (f *emptyFound) add(label string, place model.Place, values []string, r model.Rule, match int) {
	at := f.at[label]
	if at == nil {
		at = &emptyPlace{place: place, values: values}
		f.at[label], f.labels = at, append(f.labels, label)
	}
	held := r.Status == model.Active && r.Strength == model.Must
	if held {
		at.must = append(at.must, string(r.ID))
	}
	if at.rule == "" || held && len(at.must) == 1 {
		at.rule, at.files, at.match = r.ID, r.Files, match
	}
}

// rows is what check says of each place found.
func (f *emptyFound) rows() []model.NotChecked {
	var out []model.NotChecked
	for _, label := range f.labels {
		p := f.at[label]
		said := "files that match what " + string(p.rule) + " is about (" + strings.Join(p.files, ", ") + "): " + strconv.Itoa(p.match)
		if len(p.must) == 0 {
			out = append(out, model.NotChecked{Msg: label + " takes in 0 files, and " + said + unreadSign(p.place, p.values)})
			continue
		}
		sign, how := unreadSign(p.place, p.values), " takes in no tracked file"
		if sign != "" {
			how = " could not be matched"
		}
		out = append(out, model.NotChecked{Contract: true, Counted: true, Cause: model.CauseEmptyPlace,
			Msg: strings.Join(p.must, ", ") + " not checked in full: the place " + label + " (" + strings.Join(p.values, ", ") + ")" + how + ", and " + said +
				"; mend the pattern, take " + label + " out of the pin's places until the file is there, or skip the rule with a reason in the pin" + sign})
	}
	return out
}

// declaredPlace is the place id of the book.
func declaredPlace(book model.Book, id string) model.Place {
	at := slices.IndexFunc(book.Vocabulary.Places, func(p model.Place) bool { return p.ID == id })
	if at < 0 {
		return model.Place{}
	}
	return book.Vocabulary.Places[at]
}

// takesAny is whether the patterns values of a place take in a file of paths.
func takesAny(paths []string, folder string, values []string) bool {
	return slices.ContainsFunc(paths, func(f string) bool { return takes(values, strings.TrimPrefix(f, folder+"/")) })
}

// about counts the files of paths that a rule of the files files is about, all
// of them for a rule of the repository.
func about(paths, files []string) int {
	if slices.Equal(files, []string{"repository"}) {
		return len(paths)
	}
	n := 0
	for _, f := range paths {
		if takes(files, f) {
			n++
		}
	}
	return n
}

// heldByAny are the rules of book that a binding of inPlay holds and no skip
// waives, of every strength and status.
func heldByAny(book model.Book, inPlay []audit.Binding, waived func(rule string) (string, bool)) []model.RuleID {
	var out []model.RuleID
	for _, r := range book.Rules {
		if _, ok := waived(string(r.ID)); !ok && slices.ContainsFunc(inPlay, func(b audit.Binding) bool { return b.Rule == string(r.ID) }) {
			out = append(out, r.ID)
		}
	}
	return out
}

// byGroup is labels with a set that is waited for whole as each group the pin
// names of it.
func byGroup(labels []string, named map[string]link.Place) []string {
	var out []string
	for _, label := range labels {
		if !named[label].Sets {
			out = append(out, label)
			continue
		}
		out = append(out, slices.Sorted(maps.Keys(heldBy(label, named[label])))...)
	}
	return out
}
