package coreapi

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/birdtable/gragas/internal/core/asking"
	"github.com/birdtable/gragas/internal/model"
)

// unmatched says which $name of q has no value and which --param no $name of q
// reads, compared as the store does, letter for letter; "" where every one has
// its match, and where a name may not be said. It says names, never a value.
func unmatched(q model.QueryAsk) string {
	// asking.Params ends a text at \', where E'' does not: what it reads next may
	// be a piece of the text.
	if strings.Contains(q.SQL, `\'`) || holdsLogin(q.SQL) {
		return ""
	}
	read := asking.Params(q.SQL)
	var missing, capital, unread, said []string
	for _, name := range read {
		if name != model.QueryFiles && !slices.ContainsFunc(q.Params, func(p model.QueryParam) bool { return p.Name == name }) {
			missing = append(missing, "$"+name)
			if strings.ToLower(name) != name {
				capital = append(capital, "$"+name)
			}
		}
	}
	for _, p := range q.Params {
		if !slices.Contains(read, p.Name) {
			unread = append(unread, "$"+p.Name)
		}
	}
	if slices.ContainsFunc(slices.Concat(missing, unread), func(name string) bool { return model.SecretFault(name[1:]) != "" || beyondParam(name) }) {
		return ""
	}
	if len(missing) > 0 {
		lower := ""
		if len(capital) > 0 {
			lower = "write " + strings.Join(capital, ", ") + " in lower case, since --param takes no capital, and "
		}
		said = append(said, "no value is given for "+strings.Join(missing, ", ")+": "+lower+"add --param name=value for each")
	}
	if q.Files == nil && slices.Contains(read, model.QueryFiles) {
		said = append(said, "no path is given for $files: add --file")
	}
	if len(unread) > 0 {
		said = append(said, "the SELECT does not read "+strings.Join(unread, ", ")+", which --param gives")
	}
	return strings.Join(said, "; ")
}

// beyondParam says whether name holds a letter outside ASCII, which the database
// reads and no --param can give.
func beyondParam(name string) bool {
	return strings.ContainsFunc(name, func(r rune) bool { return r >= utf8.RuneSelf })
}
