package coreapi

// The named holes of a place's pattern, such as {command}, which no glob reads.

import "strings"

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
		name := strings.IndexAny(s[open+1:], "{},/*?")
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

// unreadSign says of the first of patterns with a sign that no glob reads, and
// no hole, how gragas reads it; "" where there is none.
func unreadSign(patterns []string) string {
	for _, p := range patterns {
		rest := unholed(p, "x")
		if at := strings.IndexAny(rest, `[]{}\`); at >= 0 {
			return "; gragas reads the sign " + rest[at:at+1] + " of " + p + " only in a path that is there letter for letter: write one pattern for each name"
		}
	}
	return ""
}
