package coreapi

import (
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
)

// ignoreForm is whose comments a kind of counted line is, the words that
// start one, and how its list of entries is written (Reader.Lists).
type ignoreForm struct {
	tool    string
	words   []string
	anyCase bool
	list    string
	// file says the kind is the lines of an ignore file, which cite nothing.
	file bool
}

// ignoreSaid is how a finding speaks of one kind of ignore line: the new
// thing, the line from before, how to take it out and what else to do.
type ignoreSaid struct{ thing, old, drop, then string }

// speaks is how a finding speaks of a line of f.
func (f ignoreForm) speaks() ignoreSaid {
	if f.file {
		return ignoreSaid{"line of an ignore file", "a line of an ignore file", "take the line out", ""}
	}
	return ignoreSaid{"ignore comment", "an ignore comment", "take the comment out", " and write the waiver's id in it"}
}

// ignoreForms is each kind of ignore comment and ignore file line the readers
// rows count.
func ignoreForms(rows []Reader) map[string]ignoreForm {
	out := map[string]ignoreForm{}
	add := func(r Reader, kind string, anyCase bool, words ...string) {
		f := out[audit.DirectiveKind(kind)]
		out[audit.DirectiveKind(kind)] = ignoreForm{tool: r.Tool, words: append(f.words, words...), anyCase: f.anyCase || anyCase, list: r.Lists[kind]}
	}
	for _, r := range rows {
		for _, name := range r.Ignores {
			out[audit.DirectiveKind(name)] = ignoreForm{tool: r.Tool, list: r.Lists[name], file: true}
		}
		if r.Directive != "" {
			add(r, r.Directive, false, r.Directive)
		}
		for _, f := range r.Forms {
			add(r, f.Kind, f.AnyCase, f.Words...)
		}
	}
	return out
}

// named is the entries the comments in line name, or all when one of them
// names none. Every comment of the form in the line is read, each from the
// end of the list before it.
func (f ignoreForm) named(line string, ids map[string]bool) (names []string, all bool) {
	in := line
	if f.anyCase {
		in = strings.ToLower(line)
	}
	if len(in) != len(line) {
		return nil, true
	}
	found := false
	for from := 0; ; {
		end := f.after(in, from)
		if end < 0 {
			return names, !found
		}
		found = true
		list := f.listAt(line[end:])
		got, everything := f.read(list, ids)
		if everything {
			return nil, true
		}
		names, from = append(names, got...), end+len(list)
	}
}

// after is where the first of the form's words at or past from ends, the
// longest where two start together, or -1.
func (f ignoreForm) after(in string, from int) int {
	at, end := -1, -1
	for _, w := range f.words {
		if f.anyCase {
			w = strings.ToLower(w)
		}
		i := strings.Index(in[from:], w)
		if i < 0 {
			continue
		}
		if i += from; at < 0 || i < at || i == at && i+len(w) > end {
			at, end = i, i+len(w)
		}
	}
	return end
}

// listAt is rest up to where the comment's list ends. A rule's settings hold
// text of their own, so only the comment's end and its reason end those.
func (f ignoreForm) listAt(rest string) string {
	marks := []string{"--", "//", "*/", "#"}
	if f.list == listSettings {
		marks = []string{"--", "*/"}
	}
	for _, mark := range marks {
		rest, _, _ = strings.Cut(rest, mark)
	}
	return rest
}

// read is the entries one comment's list names, or all. A form whose row says
// nothing of a list takes none, so it silences everything of its tool.
func (f ignoreForm) read(list string, ids map[string]bool) (names []string, all bool) {
	switch f.list {
	case listColon:
		rest, ok := strings.CutPrefix(list, ":")
		if !ok {
			return nil, true
		}
		list = rest
	case listSpace:
		if list != "" && !strings.ContainsRune(" \t", rune(list[0])) {
			return nil, true
		}
	case listSettings:
		return settingsNamed(list)
	default:
		return nil, true
	}
	for n := range strings.SplitSeq(list, ",") {
		n = strings.TrimSpace(n)
		switch {
		case strings.ToLower(n) == "all" || strings.ContainsAny(n, " \t"):
			return nil, true
		case n != "" && !ids[n]:
			names = append(names, n)
		}
	}
	return names, len(names) == 0
}

// settingsNamed is the rules a configuration comment's "rule: setting" list
// may loosen: all but those it sets to error or 2. A list it cannot tell
// apart is all.
func settingsNamed(list string) (names []string, all bool) {
	for _, item := range topLevel(list) {
		if item = strings.TrimSpace(item); item == "" {
			continue
		}
		name, value, ok := strings.Cut(item, ":")
		name, value = strings.Trim(name, " \t\"'"), strings.TrimSpace(value)
		nested := strings.HasPrefix(value, "[") || strings.HasPrefix(value, "{")
		switch {
		case !ok || name == "" || strings.ContainsAny(name, " \t"):
			return nil, true
		case nested && !strings.HasSuffix(value, "]") && !strings.HasSuffix(value, "}"):
			return nil, true
		case !nested && strings.ContainsAny(value, " \t"):
			return nil, true
		}
		if v := strings.Trim(value, "\"'"); v != "error" && v != "2" {
			names = append(names, name)
		}
	}
	return names, false
}

// topLevel splits s at the commas that stand in no bracket, brace or quote.
func topLevel(s string) []string {
	var out []string
	depth, start, quote := 0, 0, rune(0)
	for i, r := range s {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '"' || r == '\'':
			quote = r
		case r == '[' || r == '{':
			depth++
		case r == ']' || r == '}':
			depth--
		case r == ',' && depth == 0:
			out, start = append(out, s[start:i]), i+1
		}
	}
	return append(out, s[start:])
}
