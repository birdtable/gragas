package project

import (
	"path"
	"slices"
	"strings"
)

// HookWrappers are the programs a hook may exec in front of a call, and the
// words each may carry before its --. Every one of those words passes the
// failing of what it runs on, so a word that is not listed is not taken.
type HookWrappers struct {
	Names  []string // the wrapper's own words
	Alone  []string // a word taken as it stands
	Valued []string // an option that takes a value, after = or as the next word
}

// HookRuns says whether a git hook's text runs call, so that the call's failing
// stops git, and why not where it only names it; word is the wrapper's word it
// does not know, raw, where that is why. Beside the call alone it reads
// two forms: exec before the call, and exec before one of the wrappers, which
// runs what follows its --. Either may carry assignments, the call may be run by
// go tool, and after exec the program may be named by a path.
func HookRuns(text, call string, wrappers HookWrappers) (ok bool, why, word string) {
	var b strings.Builder
	for line := range strings.Lines(text) {
		plain, unknown := execCall(strings.TrimRight(line, "\r\n"), call, wrappers)
		if plain != "" {
			// exec ends the shell, so no line below it runs
			b.WriteString(plain + "\n")
			break
		}
		if unknown != "" {
			word = unknown
		}
		b.WriteString(line)
	}
	ok, why = runs(heldText{text: b.String(), ends: shebangEnds(text)}, call)
	if ok {
		word = ""
	}
	return ok, why, word
}

// execCall is the call a line hands the shell to with exec, written plainly, or
// the word of its wrapper that is not listed.
func execCall(line, call string, wrappers HookWrappers) (plain, unknown string) {
	parts, whole := shellLine(line)
	// joined: a call left in the background with & is not waited for
	if !whole || len(parts) != 1 || !joined(parts) || !strings.HasPrefix(strings.TrimLeft(line, " \t"), "exec ") {
		return "", ""
	}
	words := shellWords(parts[0].text)
	if len(words) == 0 || words[0] != "exec" {
		return "", ""
	}
	words = assigned(words[1:])
	for _, w := range wrappers.Names {
		n := strings.Fields(w)
		if len(words) <= len(n) || !slices.Equal(words[:len(n)], n) {
			continue
		}
		at := slices.Index(words, "--")
		if at < len(n) {
			return "", ""
		}
		if word := unlisted(words[len(n):at], wrappers); word != "" {
			return "", word
		}
		words = words[at+1:]
		break
	}
	words = goTool(words)
	want := strings.Fields(call)
	if len(words) != len(want) || path.Base(words[0]) != want[0] || !slices.Equal(words[1:], want[1:]) {
		return "", ""
	}
	return call, ""
}

// unlisted is the first word of a wrapper's options that it does not list.
func unlisted(words []string, wrappers HookWrappers) string {
	for i := 0; i < len(words); i++ {
		// only a line's first word is unquoted
		bare := strings.Trim(words[i], `"'`)
		if slices.Contains(wrappers.Alone, bare) {
			continue
		}
		name, _, joinedValue := strings.Cut(bare, "=")
		if !slices.Contains(wrappers.Valued, name) {
			return bare
		}
		if !joinedValue {
			i++
		}
		if i < len(words) && splits(words[i]) {
			return strings.Trim(words[i], `"'`)
		}
	}
	return ""
}

// splits is whether the shell may make more of a word than it says: a variable,
// a command or a pattern outside quotes.
func splits(word string) bool {
	for i := 0; i >= 0 && i < len(word); i = pastOne(word, i) {
		if strings.IndexByte("$`*?[{", word[i]) >= 0 {
			return true
		}
	}
	return false
}

// goTool is words without a leading go tool and its -modfile, which run the
// program the words then name and end as it ends.
func goTool(words []string) []string {
	if len(words) < 3 || words[0] != "go" || words[1] != "tool" {
		return words
	}
	words = words[2:]
	// only a line's first word is unquoted, and this flag is often quoted
	if strings.HasPrefix(strings.TrimLeft(words[0], `"'`), "-modfile=") {
		words = words[1:]
	}
	return words
}

// assigned is words without a leading env and the assignments before the
// program.
func assigned(words []string) []string {
	if len(words) > 0 && words[0] == "env" {
		words = words[1:]
	}
	for len(words) > 0 && strings.Contains(words[0], "=") && !strings.HasPrefix(words[0], "-") {
		words = words[1:]
	}
	return words
}
