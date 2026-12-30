package coreapi

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// unknownNames is the usage error of a form that gives a tag the release's book
// does not declare, all of them in one, and nil for none: each is said as tags
// add says it. A tag the pin it replaces holds was given by nobody now, and
// check says what is wrong with it.
func (f ProjectInit) unknownNames(book model.Book) error {
	old := f.replaced
	if f.moved != nil {
		old = f.moved
	}
	tags := f.tags()
	if old != nil {
		tags = without(tags, old.Tags)
	}
	said, err := unknownWords(book, tags)
	if err != nil {
		return err
	}
	if said == "" {
		return nil
	}
	return &apply.UsageError{Reason: said, Hint: "gragas help init"}
}

// unknownWords says each tag of tags that book does not declare, with the
// declared ones that come nearest, "" where it declares them all.
func unknownWords(book model.Book, tags []string) (string, error) {
	declared := declaredTags(book)
	var why []string
	for _, tag := range tags {
		if slices.Contains(declared, tag) {
			continue
		}
		shown := ShownTags([]string{tag}, tags)[0]
		mask := func(s string) string {
			if s == tag {
				return shown
			}
			return s
		}
		ref, err := unknownTag(declared, PlacesAsk{Tag: tag}, mask)
		if err != nil {
			return "", err
		}
		why = append(why, ref.Observed())
	}
	return strings.Join(why, "; "), nil
}

// UnknownTags is what the plan would say of the tags of tags that the release
// does not declare, "" for none: a question says it and asks again.
func (c ProjectChoices) UnknownTags(tags []string) string {
	said, err := unknownWords(c.Book, tags)
	if err != nil {
		return err.Error()
	}
	return said
}

// OtherTags are the tags a project is asked about beside its parts, as a pin
// writes them: the release's, but for the parts and for the layers, which a
// package draws on and nobody picks for a project.
func (c ProjectChoices) OtherTags() []string {
	return slices.DeleteFunc(declaredTags(c.Book), func(t string) bool {
		return strings.HasPrefix(t, model.TagName(model.PartDimension, "")) || strings.HasPrefix(t, "layer:")
	})
}

// without is names less those in drop.
func without(names, drop []string) []string {
	return slices.DeleteFunc(slices.Clone(names), func(n string) bool { return slices.Contains(drop, n) })
}

// OtherPinTags are the tags of pin of other dimensions than the part's and the
// kind's, as written.
func OtherPinTags(pin model.Pin) []string { return project.ScopeFrom(pin.Tags).Tags }
