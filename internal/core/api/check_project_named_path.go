package coreapi

// The paths of check_project_named.go: whether a line of a file, or a text of
// a tool's config, names a placed file.

import (
	"path"
	"slices"
	"strings"
	"unicode/utf8"
)

// namesPath says whether a line of text, up to its comment, names rel for the
// project in folder, with nothing of a longer path after it. A path written
// under another folder is another project's; one under a variable, an absolute
// path or .. can't be told and counts. Nor can these, which count too: a bare
// path in a file at the root, for a project in a folder below, since a CI
// job's working folder makes that line right; and any mention, as an exclusion
// or a copy. -c<path> with no blank gives a row, which only says "can't tell".
func namesPath(text, folder, rel string) bool {
	for l := range strings.SplitSeq(text, "\n") {
		l = uncommented(l)
		for i := 0; ; {
			j := strings.Index(l[i:], rel)
			if j < 0 {
				break
			}
			at := i + j
			if endsName(l[at+len(rel):]) && ownPrefix(l[:at], folder) {
				return true
			}
			i += j + len(rel)
		}
	}
	return false
}

// endsName says whether rest, what follows a path, leaves the path's name
// ended: not a letter, a digit, _ or -, nor a . or / with one of those after.
func endsName(rest string) bool {
	if rest != "" && (rest[0] == '.' || rest[0] == '/') {
		rest = rest[1:]
	}
	r, _ := utf8.DecodeRuneInString(rest)
	return rest == "" || !nameRune(r)
}

// nameRune says whether r is a letter or a digit of a name, or _ or -.
func nameRune(r rune) bool {
	return r == '_' || r == '-' || '0' <= r && r <= '9' || 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || r >= utf8.RuneSelf
}

// uncommented is line up to its comment, which a # opens at the start of the
// line or after a blank, outside quotes, as in a shell and in YAML. A quote
// opens none after a letter or a digit, where it is an apostrophe.
func uncommented(line string) string {
	var quote rune
	last := ' '
	for i, r := range line {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case (r == '"' || r == '\'') && !nameRune(last):
			quote = r
		case r == '#' && (last == ' ' || last == '\t'):
			return line[:i]
		}
		last = r
	}
	return line
}

// pathStarts are the marks a path written bare begins after.
const pathStarts = " \t\r\"'`=:,;([<>|&"

// ownPrefix says whether what stands before a placed path leaves it this
// project's.
func ownPrefix(before, folder string) bool {
	prefix := before[strings.LastIndexAny(before, pathStarts)+1:]
	if prefix == "" || strings.ContainsAny(prefix, "$})%") || strings.HasPrefix(prefix, "/") ||
		slices.Contains(strings.Split(prefix, "/"), "..") {
		return true
	}
	clean := path.Join(prefix)
	return clean == "." || clean == folder
}

// mayReach says whether item, a pattern a config in dir writes, may match the
// placed file or a folder that holds it: what stands before its first mark
// does not lead elsewhere.
func mayReach(dir, item, placed string) bool {
	mark := strings.IndexAny(item, "*?[")
	if mark < 0 {
		return false
	}
	if strings.HasPrefix(item, "/") || strings.ContainsAny(item[:mark], "$%{}") {
		return true
	}
	fixed := path.Join(dir, item[:strings.LastIndex(item[:mark], "/")+1])
	return fixed == "." || strings.HasPrefix(placed, fixed+"/")
}

// holdsPlaced says whether item, a path a config in dir writes, is the placed
// file or a folder that holds it inside .gragas/: a tool that walks a folder
// passes over a hidden one below it. A path that can't be resolved counts
// when it ends the same way.
func holdsPlaced(dir, item, placed string) bool {
	unresolved := strings.HasPrefix(item, "/") || strings.ContainsAny(item, "$%{}")
	full := path.Join(dir, item)
	if unresolved {
		full = path.Join(item)
	}
	for p := placed; strings.Contains(p, ".gragas"); p = path.Dir(p) {
		if full == p || unresolved && strings.HasSuffix(full, "/"+p) {
			return true
		}
	}
	return false
}
