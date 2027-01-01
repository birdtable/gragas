package coreapi

// The named holes of a place's pattern, such as {command}, which no glob reads.
// What holds a rule fills them only in a place whose example has one; anywhere
// else its tool reads the signs as they stand, so gragas does not read them.

import (
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
)

// unholed is s with each named hole, such as {command}, as with. A hole holds a
// name, with no comma in it.
func unholed(s, with string) string {
	var out strings.Builder
	for {
		open := strings.IndexByte(s, '{')
		if open < 0 {
			out.WriteString(s)
			return out.String()
		}
		name := strings.IndexAny(s[open+1:], "{},/*?\"")
		if name > 0 && s[open+1+name] == '}' {
			out.WriteString(s[:open] + with)
			s = s[open+name+2:]
			continue
		}
		out.WriteString(s[:open+1])
		s = s[open+1:]
	}
}

// holeGlob is pattern with each hole as the glob that takes what it stands
// for: a whole part of the path is one folder or more, as a command of two
// words has two, and a hole within a part is one character or more.
func holeGlob(pattern string) string {
	parts := strings.Split(pattern, "/")
	for i, part := range parts {
		// no part holds a /, so one stands for the hole
		switch unholed(part, "/") {
		case part:
		case "/":
			parts[i] = "*/**"
		default:
			parts[i] = strings.ReplaceAll(unholed(part, "?*"), "**", "*")
		}
	}
	return strings.Join(parts, "/")
}

// holed is whether the place d is one whose holes are filled.
func holed(d model.Place) bool { return unholed(d.Example, "") != d.Example }

// readAs are the patterns of the place d as the globs that take their files.
func readAs(d model.Place, patterns []string) []string {
	if !holed(d) {
		return patterns
	}
	out := make([]string, len(patterns))
	for i, p := range patterns {
		out[i] = holeGlob(p)
	}
	return out
}

// unreadSign says of the first of patterns of the place d with a sign that
// gragas does not read there what to write instead; "" where there is none.
func unreadSign(d model.Place, patterns []string) string {
	for _, p := range patterns {
		rest := p
		if holed(d) {
			rest = unholed(p, "x")
		}
		if at := strings.IndexAny(rest, `[]{}\`); at >= 0 {
			return "; gragas does not read the sign " + rest[at:at+1] + " of " + shown([]string{p}) + " here: write a * for the part that holds it, or one pattern for each name"
		}
	}
	return ""
}

// shown is the patterns of a pin as a row says them.
func shown(patterns []string) string {
	out := make([]string, len(patterns))
	for i, p := range patterns {
		out[i] = model.Shown(audit.Unlogged(p))
	}
	return strings.Join(out, ", ")
}
