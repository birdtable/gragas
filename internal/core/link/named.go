package link

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/birdtable/gragas/internal/model"
)

// The shapes of a place a release declares.
const (
	shapeSets  = "sets"
	shapeWords = "words"
)

// Named is what a project's pin names, held to the places its release
// declares: every declared place, filled or not, by id. An id the release
// has not, a form that is not the place's, a group a set has not, unless it
// takes groups of the project's own, named by a word, a word of
// more than letters, digits and . _ - / @ :, or a path that is not clean and
// inside the project is refused. No value is quoted. groups are each set's
// names by its id, as its example gives them.
func Named(values map[string]any, declared []model.Place, groups map[string][]string) (map[string]Place, error) {
	out := make(map[string]Place, len(declared))
	of := make(map[string]model.Place, len(declared))
	for _, d := range declared {
		out[d.ID] = Place{Exempts: d.Exempts, One: d.One, Sets: d.Shape == shapeSets, Own: d.OwnGroups, Known: groups[d.ID]}
		of[d.ID] = d
	}
	for _, id := range keysOf(values) {
		place, known := out[id]
		if !known {
			return nil, fmt.Errorf("the pin names the place %s, which this release does not know", id)
		}
		if err := place.take(id, values[id], groups[id], of[id].Shape == shapeWords); err != nil {
			return nil, err
		}
		out[id] = place
	}
	return out, nil
}

// take reads what the pin holds at id into p, whose groups are those given.
func (p *Place) take(id string, v any, groups []string, words bool) error {
	var err error
	switch {
	case p.Sets:
		sets, ok := v.(map[string]any)
		if !ok {
			return fmt.Errorf("the place %s takes a list by each group's name", id)
		}
		p.Groups = map[string][]string{}
		for _, name := range keysOf(sets) {
			if !slices.Contains(groups, name) {
				switch {
				case !p.Own:
					return fmt.Errorf("the place %s has no group of that name: it has %s", id, strings.Join(groups, ", "))
				case name == "" || strings.ContainsFunc(name, notOfAWord):
					return fmt.Errorf("the place %s takes groups named by words of letters, digits and . _ - / @ : only", id)
				case name == "__proto__":
					// as a key of an object a JavaScript config writes, it adds no key
					return fmt.Errorf("the place %s takes no group of the name __proto__", id)
				}
			}
			if p.Groups[name], err = texts(id, sets[name], false, words); err != nil {
				return err
			}
		}
	default:
		p.Values, err = texts(id, v, p.One, words)
	}
	return err
}

// texts is v as the list a place holds: one bare text where one, else a list.
func texts(id string, v any, one, words bool) ([]string, error) {
	items, listed := v.([]any)
	switch {
	case one && listed:
		return nil, fmt.Errorf("the place %s takes one bare text, not a list", id)
	case one:
		items = []any{v}
	case !listed:
		return nil, fmt.Errorf("the place %s takes a list of texts", id)
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		text, ok := item.(string)
		switch {
		case !ok || text == "" || strings.HasPrefix(text, "!"):
			return nil, fmt.Errorf("the place %s has a value that is no text, empty or begins with an exclamation mark", id)
		case words && strings.ContainsFunc(text, notOfAWord):
			return nil, fmt.Errorf("the place %s takes words of letters, digits and . _ - / @ : only", id)
		case !words && !inside(text):
			return nil, fmt.Errorf("the place %s takes clean paths inside the project", id)
		}
		out = append(out, text)
	}
	return out, nil
}

func notOfAWord(r rune) bool {
	return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("._-/@:", r)
}

// inside is whether p, a path or a glob, is clean and stays in the project:
// no part of it is empty, "." or "..".
func inside(p string) bool {
	parts := strings.Split(p, "/")
	return !slices.Contains(parts, "") && !slices.Contains(parts, ".") && !slices.Contains(parts, "..") &&
		!strings.Contains(p, "\\") && !strings.ContainsFunc(p, model.Unshowable)
}
