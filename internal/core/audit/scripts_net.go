package audit

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// readText is a text that was read, and the file it stands in.
type readText struct{ at, text string }

// namedIn is the file in which a text of kept names the script p, "" for none. A
// call written in a way the check does not follow still names what it calls.
func namedIn(kept []readText, p string) string {
	base := path.Base(p)
	names := []string{regexp.QuoteMeta(base)}
	// an import leaves these endings out, or writes another one
	ext := path.Ext(base)
	if slices.Contains([]string{".py", ".ts", ".js", ".tsx", ".jsx", ".mts", ".cts", ".mjs", ".cjs", ".rb"}, ext) {
		names = append(names, regexp.QuoteMeta(strings.TrimSuffix(base, ext)))
	}
	// a package is imported by its folder's name
	if base == "__init__.py" || base == "__main__.py" || ext == ".go" {
		names = append(names, regexp.QuoteMeta(path.Base(path.Dir(p))))
	}
	word := wordOf(names)
	i := slices.IndexFunc(kept, func(k readText) bool { return word.MatchString(k.text) })
	if i < 0 {
		return ""
	}
	return kept[i].at
}

// wordOf matches any of names, each a pattern, where it stands as a whole word.
func wordOf(names []string) *regexp.Regexp {
	return regexp.MustCompile(`(?:^|[^\w-])(?:` + strings.Join(names, "|") + `)(?:$|[^\w-])`)
}

// signed is one command of a text, with the sign that ends it, 0 for the last.
type signed struct {
	line string
	end  byte
}

// words is the command's words, in a Makefile without the "@" that only keeps
// a line from being printed.
func (c signed) words(makefile bool) []string {
	words := strings.Fields(c.line)
	if makefile && len(words) > 0 {
		words[0] = strings.TrimLeft(words[0], "@")
	}
	return words
}

func signedCommands(s string) []signed {
	var out []signed
	for {
		i := strings.IndexAny(s, "\n;|&()<>`")
		if i < 0 {
			return append(out, signed{line: s})
		}
		out = append(out, signed{s[:i], s[i]})
		s = s[i+1:]
	}
}

// subshell keeps whether a cd left the folder across the signs of a subshell: a
// cd in one ends with it.
func subshell(end byte, moved bool, outer []bool) (bool, []bool) {
	switch {
	case end == '(':
		return moved, append(outer, moved)
	case end == ')' && len(outer) > 0:
		return outer[len(outer)-1], outer[:len(outer)-1]
	}
	return moved, outer
}

func isMakefile(p string) bool {
	return slices.Contains([]string{"Makefile", "makefile", "GNUmakefile"}, path.Base(p)) || path.Ext(p) == ".mk"
}

func hasAnyPrefix(s string, prefixes ...string) bool {
	return slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(s, p) })
}
