package model

import "strings"

// ShellWord is p as one word of a POSIX shell line: as it is where every
// character of it is plain, and in single quotes where not.
func ShellWord(p string) string {
	if p != "" && !strings.ContainsFunc(p, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && !strings.ContainsRune("._/-", r)
	}) {
		return p
	}
	return "'" + strings.ReplaceAll(p, "'", `'\''`) + "'"
}
