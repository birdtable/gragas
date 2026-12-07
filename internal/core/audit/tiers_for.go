package audit

import (
	"regexp"
	"strings"

	"github.com/birdtable/gragas/internal/ordered"
)

// maxForSystems bounds how many items of a for: a command is read through: a
// matrix of more is read as its commands that carry no system.
const maxForSystems = 256

// forOK says a command mapping's for: runs it on every host and lets a red
// iteration fail the task, as far as the audit can read what it iterates. go-task
// runs a for: command with its own shell, once for each item, and ends the task
// at the first iteration that fails. What it iterates is read as a call's for: is
// (forRuns): a literal list, a matrix of lists, a variable of the file. The
// task's own sources and generates are listed by go-task from the files, so a
// for: over either is read as it iterates them.
func (t *tierRun) forOK(m *ordered.Map, lists map[string]bool) bool {
	if v, ok := m.Get("for"); ok {
		if s, isWord := v.(string); isWord && (s == "sources" || s == "generates") {
			return lists[s]
		}
	}
	return t.forRuns(m)
}

// forSystems are the systems the commands of a for: name once the loop's own
// item is written in: GOOS={{.ITEM.OS}} GOARCH={{.ITEM.ARCH}} over a matrix of
// OS and ARCH is each pair of the two. A loop read from a variable, or of more
// than maxForSystems items, gives none. The variable is the as: name when there
// is one, else ITEM.
func forSystems(m *ordered.Map, text string) []string {
	f, ok := m.Get("for")
	if !ok {
		return nil
	}
	name, combos := forCombos(f)
	var out []string
	for _, c := range combos {
		s := text
		for _, w := range c {
			axis, val := w.axis, w.word
			field := regexp.QuoteMeta(name)
			if axis != "" {
				field += `\.` + regexp.QuoteMeta(axis)
			}
			s = regexp.MustCompile(`\{\{-?\s*\.`+field+`\s*-?\}\}`).ReplaceAllLiteralString(s, val)
		}
		if sys := systemOf(s); sys != "" && !strings.Contains(sys, "{{") {
			out = append(out, sys)
		}
	}
	return out
}

// forWord is one word of a loop item, under the matrix axis it is of ("" for a list).
type forWord struct{ axis, word string }

// forCombos is the variable's name and each item of a for: written out: one
// entry for each word of a list (under the axis ""), one for each combination
// of a matrix. None when the loop is read from elsewhere or is too long.
func forCombos(f any) (string, [][]forWord) {
	switch v := f.(type) {
	case []any:
		var combos [][]forWord
		for _, e := range v {
			s, isStr := e.(string)
			if !isStr || len(v) > maxForSystems {
				return "", nil
			}
			combos = append(combos, []forWord{{"", s}})
		}
		return "ITEM", combos
	case *ordered.Map:
		name := "ITEM"
		if as := v.Str("as"); as != "" {
			name = as
		}
		mx := v.Sub("matrix")
		if mx == nil {
			return "", nil
		}
		return name, matrixCombos(mx)
	}
	return "", nil
}

// matrixCombos is each combination of the words of a matrix's axes, none when
// an axis is not a list of words or the combinations pass maxForSystems.
func matrixCombos(mx *ordered.Map) [][]forWord {
	combos := [][]forWord{{}}
	for _, axis := range mx.Keys() {
		items, isList := mx.Val(axis).([]any)
		if !isList || len(items) == 0 || len(combos)*len(items) > maxForSystems {
			return nil
		}
		next := make([][]forWord, 0, len(combos)*len(items))
		for _, c := range combos {
			for _, e := range items {
				s, isStr := e.(string)
				if !isStr {
					return nil
				}
				n := append([]forWord{{axis, s}}, c...)
				next = append(next, n)
			}
		}
		combos = next
	}
	return combos
}

// listed says which of sources and generates a task lists at least one file under.
func listed(task *ordered.Map) map[string]bool {
	out := map[string]bool{}
	for _, k := range []string{"sources", "generates"} {
		if len(task.List(k)) > 0 {
			out[k] = true
		}
	}
	return out
}
