package audit

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pathglob"
)

// The values of a form's After: a comment's opening, the start of a line, or
// nothing at all.
const (
	AfterLine = "line"
	AfterAny  = "any"
)

// AfterValues are the values a form's After may hold.
func AfterValues() []string {
	return []string{"//", "/*", "#", "--", "<!--", AfterLine, AfterAny}
}

// ReadsForm says whether f is read in the file at p.
func ReadsForm(f model.CommentForm, p string) bool {
	return slices.ContainsFunc(f.Files, func(glob string) bool {
		name := p
		if !strings.Contains(glob, "/") {
			name = path.Base(p)
		}
		ok, err := pathglob.Matches(glob, name)
		return ok && err == nil
	})
}

type compiledForm struct {
	model.CommentForm
	pattern *regexp.Regexp
}

// compileForms makes each form's pattern once. Between what a word stands
// after and the word, anything but a letter may stand: every space the tools
// take, a block comment's stars and new lines. A word is matched as a prefix.
// Each of these counts more than a tool reads, never less. A word that ends
// in a space wants one there.
func compileForms(tools []Counting) []compiledForm {
	var out []compiledForm
	for _, c := range tools {
		for _, f := range c.Forms {
			var words []string
			for _, w := range f.Words {
				q := regexp.QuoteMeta(strings.TrimSuffix(w, " "))
				if strings.HasSuffix(w, " ") {
					q += `(?:[\s\p{Z}\x{FEFF}])`
				}
				words = append(words, q)
			}
			var after []string
			for _, a := range f.After {
				switch a {
				case AfterAny:
					after = append(after, "")
				case AfterLine:
					after = append(after, `^[^\p{L}]*`)
				default:
					after = append(after, regexp.QuoteMeta(a)+`[^\p{L}]*`)
				}
			}
			flags := "(?m)"
			if f.AnyCase {
				flags = "(?mi)"
			}
			out = append(out, compiledForm{f, regexp.MustCompile(flags + "(?:" + strings.Join(after, "|") + ")(" + strings.Join(words, "|") + ")")})
		}
	}
	return out
}

// mayHold is a cheap look for any of the form's words, before its pattern
// runs: each word up to its first letter where the case is not kept.
func (f compiledForm) mayHold(text string) bool {
	return slices.ContainsFunc(f.Words, func(w string) bool {
		w = strings.TrimSuffix(w, " ")
		if f.AnyCase {
			if i := strings.IndexFunc(w, func(r rune) bool { return r >= 'a' && r <= 'z' }); i >= 0 {
				w = w[:i]
			}
		}
		return strings.Contains(text, w)
	})
}

// formCounted is the ignore comments of the forms that read f, found in its
// whole text with no lexer, so one in a string or an example counts too: each
// place a word stands is one of its kind, whichever forms of the kind match
// it.
func formCounted(f Doc, forms []compiledForm) []Counted {
	found := map[string][]int{}
	var kinds []string
	for _, c := range forms {
		if !ReadsForm(c.CommentForm, f.Path) || !c.mayHold(f.Text) {
			continue
		}
		for _, m := range c.pattern.FindAllStringSubmatchIndex(f.Text, -1) {
			if _, ok := found[c.Kind]; !ok {
				kinds = append(kinds, c.Kind)
			}
			found[c.Kind] = append(found[c.Kind], m[2])
		}
	}
	var out []Counted
	for _, kind := range kinds {
		at := found[kind]
		slices.Sort(at)
		line, seen, end, text := 1, 0, -1, ""
		for _, i := range slices.Compact(at) {
			line += strings.Count(f.Text[seen:i], "\n")
			seen = i
			if i > end {
				start := strings.LastIndexByte(f.Text[:i], '\n') + 1
				if end = strings.IndexByte(f.Text[i:], '\n'); end < 0 {
					end = len(f.Text)
				} else {
					end += i
				}
				// A copy, kept once for the line: the row outlives the file text.
				text = strings.Clone(strings.TrimSpace(f.Text[start:end]))
			}
			out = append(out, Counted{Kind: DirectiveKind(kind), File: f.Path, Line: line, Text: text, AsText: true})
		}
	}
	return out
}
