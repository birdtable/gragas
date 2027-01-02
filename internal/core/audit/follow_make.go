package audit

import "strings"

// MakeRead reads one target of the root's Makefile: the targets it needs, its
// recipe's lines, and why it is not read.
type MakeRead func(name string) (file string, needs, recipe []string, why string)

// makeTarget is a make target as the follower runs it: each recipe line in a
// shell of its own that goes on after a failed command.
func makeTarget(read MakeRead, name string) (Target, string) {
	file, needs, recipe, why := read(name)
	out := Target{File: file, Calls: needs}
	for _, line := range recipe {
		forgiven := false
		for line != "" && strings.ContainsRune("@+- \t", rune(line[0])) {
			forgiven = forgiven || line[0] == '-'
			line = line[1:]
		}
		out.Runs = append(out.Runs, TargetRun{Text: shellText(line), Forgiven: forgiven || why != "", Loose: true})
	}
	return out, why
}

// shellText is a recipe line as make hands it to the shell: $$ is $, $(MAKE)
// is make, and any other variable of make's is a value that is not known.
func shellText(line string) string {
	var out strings.Builder
	for {
		before, after, found := strings.Cut(line, "$")
		out.WriteString(before)
		if !found {
			return out.String()
		}
		switch {
		case strings.HasPrefix(after, "$"):
			out.WriteString("$")
			line = after[1:]
		case strings.HasPrefix(after, "(") || strings.HasPrefix(after, "{"):
			end := strings.IndexAny(after, ")}")
			if end < 0 {
				out.WriteString(unknownWord)
				return out.String()
			}
			if after[1:end] == "MAKE" {
				out.WriteString("make")
			} else {
				out.WriteString(unknownWord)
			}
			line = after[end+1:]
		case after != "":
			out.WriteString(unknownWord)
			line = after[1:]
		default:
			return out.String()
		}
	}
}
