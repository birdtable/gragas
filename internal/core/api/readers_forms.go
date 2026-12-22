package coreapi

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/pathglob"
)

// kindCountOnly is a row that reads no config: it holds a tool's ignore
// comments for the counts alone, so the tool's rules stay not checked.
const kindCountOnly = "count-only"

const (
	maxForms = 16
	maxFiles = 32
)

// countOnly holds a count-only row to its shape.
func countOnly(r Reader) error {
	if r.Tool == "" || len(r.Forms) == 0 || len(r.Files) > 0 || r.Host != "" || len(r.Slots) > 0 || r.SlotKind != "" || len(r.Exclusions) > 0 || len(r.Loosening) > 0 || r.Directive != "" {
		return fmt.Errorf("a row of the kind %s names a tool and counted.directives, and nothing else", r.Kind)
	}
	return nil
}

// formsOf is the forms of counted.directives: one to 16 mappings of kind,
// words, after and files, the narrowings of model.CommentForm, and nothing
// else.
func formsOf(items []any) ([]model.CommentForm, error) {
	if len(items) == 0 || len(items) > maxForms {
		return nil, fmt.Errorf("counted.directives holds %d forms, and holds one to %d", len(items), maxForms)
	}
	var out []model.CommentForm
	for i, it := range items {
		m, isMap := it.(*ordered.Map)
		if !isMap || slices.ContainsFunc(m.Keys(), func(k string) bool {
			return !slices.Contains([]string{"kind", "words", "after", "files", "any_case", "between", "whole_word", "closed", "leading"}, k)
		}) {
			return nil, fmt.Errorf("counted.directives[%d] is not a mapping of kind, words, after, files and their narrowings", i)
		}
		kind, isText := m.Val("kind").(string)
		words, wordsOK := formStrings(m.List("words"), maxValues)
		after, afterOK := formStrings(m.List("after"), len(audit.AfterValues()))
		files, filesOK := formStrings(m.List("files"), maxFiles)
		between, betweenText := m.Val("between").(string)
		if _, has := m.Get("between"); has && (!betweenText || !slices.Contains([]string{audit.BetweenSpace, audit.BetweenStars, audit.BetweenNonLetter}, between)) {
			return nil, fmt.Errorf("counted.directives[%d].between is not space, stars or non-letters", i)
		}
		flags := map[string]bool{}
		for _, k := range []string{"any_case", "whole_word", "closed", "leading"} {
			on, isBool := m.Val(k).(bool)
			if _, has := m.Get(k); has && !isBool {
				return nil, fmt.Errorf("counted.directives[%d].%s is not true or false", i, k)
			}
			flags[k] = on
		}
		if !isText || kind == "" || len(kind) > maxDirective || !wordsOK || !afterOK || !filesOK ||
			slices.ContainsFunc(after, func(a string) bool { return !slices.Contains(audit.AfterValues(), a) }) ||
			slices.ContainsFunc(files, func(p string) bool { _, err := pathglob.Matches(p, ""); return err != nil }) {
			return nil, fmt.Errorf("counted.directives[%d] wants a kind, and lists of words, of after values and of file patterns", i)
		}
		out = append(out, model.CommentForm{Kind: kind, Words: words, After: after, Files: files, AnyCase: flags["any_case"],
			Between: between, WholeWord: flags["whole_word"], Closed: flags["closed"], Leading: flags["leading"]})
	}
	return out, nil
}

// formStrings is a form's list: one to limit strings, none empty or blank.
func formStrings(items []any, limit int) ([]string, bool) {
	var out []string
	for _, it := range items {
		s, ok := it.(string)
		if !ok || strings.TrimSpace(s) == "" || len(s) > maxSegment {
			return nil, false
		}
		out = append(out, s)
	}
	return out, len(out) > 0 && len(out) <= limit
}
