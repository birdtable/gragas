package coreapi

import (
	"slices"
	"strings"
)

// scriptTokens are the words, strings and marks of a JavaScript program,
// without its comments. A string keeps its opening quote.
func scriptTokens(text string) []string {
	var out []string
	for i := 0; i < len(text); {
		before := ""
		if len(out) > 0 {
			before = out[len(out)-1]
		}
		n, kept := scriptToken(text[i:], before)
		if kept {
			out = append(out, text[i:i+n])
		}
		i += n
	}
	return out
}

// scriptToken is the length of what text starts with, and whether it is a token
// rather than a comment or a space; before is the token in front of it. A quote
// ends at its line's end, a template only at its own mark.
func scriptToken(text, before string) (n int, kept bool) {
	switch {
	case strings.HasPrefix(text, "//"):
		line, _, _ := strings.Cut(text, "\n")
		return len(line), false
	case strings.HasPrefix(text, "/*"):
		if end := strings.Index(text[2:], "*/"); end >= 0 {
			return end + 4, false
		}
		return len(text), false
	case strings.HasPrefix(text, "..."):
		return 3, true
	case strings.IndexByte("\"'`", text[0]) >= 0:
		return quoted(text), true
	case text[0] == '/' && opensRegex(before):
		return regexLiteral(text), true
	}
	for n < len(text) && wordByte(text[n]) {
		n++
	}
	if n > 0 {
		return n, true
	}
	return 1, strings.IndexByte(" \t\r\n", text[0]) < 0
}

// quoted is the length of the string text starts with, its quotes counted.
func quoted(text string) int {
	for i := 1; i < len(text); i++ {
		switch {
		case text[i] == '\\':
			i++
		case text[i] == text[0]:
			return i + 1
		case text[i] == '\n' && text[0] != '`':
			return i
		}
	}
	return len(text)
}

// opensRegex is whether a slash after the token before opens a regular
// expression rather than divides.
func opensRegex(before string) bool {
	return before == "" || before == "return" || len(before) == 1 && strings.Contains("(,=:[!&|?{};>", before)
}

// regexLiteral is the length of the regular expression text starts with, its
// slashes counted. A slash in a class does not end it, and its line's end does.
func regexLiteral(text string) int {
	class := false
	for i := 1; i < len(text); i++ {
		switch text[i] {
		case '\\':
			i++
		case '[':
			class = true
		case ']':
			class = false
		case '/':
			if !class {
				return i + 1
			}
		case '\n':
			return i
		}
	}
	return len(text)
}

// wordByte is whether c may be part of a name. A byte past ASCII is taken as one.
func wordByte(c byte) bool {
	return c == '_' || c == '$' || c >= 0x80 || '0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

// importUse is whether a string of tokens holds want, and the name it is
// imported under where nothing uses it. unused is "" where the name is used or
// want is named any other way.
func importUse(tokens []string, want string) (named bool, unused string) {
	bound := map[string]bool{}
	at := map[int]bool{}
	other := false
	for i, t := range tokens {
		if strings.IndexByte("\"'`", t[0]) < 0 || !strings.Contains(t, want) {
			continue
		}
		named = true
		if name := boundName(tokens[:i]); name >= 0 {
			bound[tokens[name]], at[name] = true, true
			if unused == "" {
				unused = tokens[name]
			}
		} else {
			other = true
		}
	}
	for i, t := range tokens {
		// a property of that name is not the import
		if bound[t] && !at[i] && (i == 0 || tokens[i-1] != ".") {
			return named, ""
		}
		// a template's holes are not read, so a name in one counts as used
		if t[0] == '`' && strings.Contains(t, "${") && unused != "" && strings.Contains(t, unused) {
			return named, ""
		}
	}
	if other {
		return named, ""
	}
	return named, unused
}

// boundName is the index in before of the name that the string after it is
// imported under: `import x from`, `import * as x from`, or a const, let or
// var of a require or an import call. It is -1 for any other form.
func boundName(before []string) int {
	n := len(before)
	back := func(k int) string {
		if k > n {
			return ""
		}
		return before[n-k]
	}
	switch {
	case back(1) == "from" && back(3) == "import":
		return n - 2
	case back(1) == "from" && back(3) == "as" && back(4) == "*" && back(5) == "import":
		return n - 2
	case back(1) != "(" || back(2) != "require" && back(2) != "import":
		return -1
	}
	k := 3
	if back(k) == "await" {
		k++
	}
	if back(k) == "=" && slices.Contains([]string{"const", "let", "var"}, back(k+2)) {
		return n - k - 1
	}
	return -1
}
