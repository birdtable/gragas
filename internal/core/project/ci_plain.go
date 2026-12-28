package project

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/ordered"
)

// plainCall looks for calls of a command that leave its last option out: of
// gragas check --ci, a gragas check with no --ci.
type plainCall struct {
	// program and verb are the command's two words, and option the one left out.
	program, verb, option string
	// named is the two words in a text, up to the end of what they are handed.
	named *regexp.Regexp
	// on is the option in a text, by itself or as true.
	on *regexp.Regexp
}

// withoutOption is the look for command's calls without its option, false for a
// command that is not two words and one option.
func withoutOption(command string) (plainCall, bool) {
	words := strings.Fields(command)
	if len(words) != 3 || !strings.HasPrefix(words[2], "--") || len(words[2]) == len("--") {
		return plainCall{}, false
	}
	named := regexp.MustCompile(`(?i)` + regexp.QuoteMeta(words[0]) + `[^\s;|&]*(?:\s+-\S+)*\s+["']?` + regexp.QuoteMeta(words[1]) + `(?:$|[^\w-][^;|&\n]*)`)
	on := regexp.MustCompile(regexp.QuoteMeta(words[2]) + `(?:=true)?(?:$|[^\w=-])`)
	return plainCall{words[0], words[1], words[2], named, on}, true
}

// in is the source line of the first such call a step of job makes, 0 where
// there is none, and why a text that may make one could not be judged. It asks
// nothing of when the job runs or of what the call's failing does.
func (c plainCall) in(file, name string, job *ordered.Map, data []byte) (line int, unjudged string) {
	unjudged = c.handedOn(file, "the job "+name, job, data, "env", "strategy", "container", "with")
	for _, step := range ordered.Maps(job.List("steps")) {
		plain, unsure := c.text(step.Str("run"))
		at := c.lineFrom(data, step.KeyLine("run"))
		if plain && line == 0 {
			line = at
		}
		if unsure {
			unjudged = first(unjudged, fmt.Sprintf("gragas cannot judge how the job %s runs %s %s at %s:%d", name, c.program, c.verb, file, at))
		}
		unjudged = first(unjudged, c.handedOn(file, "a step of the job "+name, step, data, "env"))
		if holds(step.Val("with"), c.left) {
			unjudged = first(unjudged, fmt.Sprintf("the job %s hands %s %s to an action at %s:%d, which gragas does not read", name, c.program, c.verb, file, step.KeyLine("with")))
		}
	}
	return line, unjudged
}

// handedOn is why a call that m, which who names, holds under one of keys is
// not judged, empty where there is none: a step may run what a variable, a
// matrix or a called workflow's input says. No name is asked, since none runs.
func (c plainCall) handedOn(file, who string, m *ordered.Map, data []byte, keys ...string) string {
	for _, key := range keys {
		if holds(m.Val(key), c.left) {
			return fmt.Sprintf("%s holds %s %s under %s at %s:%d, and gragas cannot judge what runs it", who, c.program, c.verb, key, file, c.lineFrom(data, m.KeyLine(key)))
		}
	}
	return ""
}

// left is whether text names the call and leaves the option out of it.
func (c plainCall) left(text string) bool {
	return slices.ContainsFunc(c.named.FindAllString(text, -1), func(call string) bool { return !c.on.MatchString(call) })
}

// text is whether a shell text makes the call without the option, and whether
// it holds one that cannot be judged.
func (c plainCall) text(text string) (plain, unsure bool) {
	for _, line := range joinedLines(ciExpression.ReplaceAllLiteralString(text, "${"+ciValue+"}")) {
		parts, whole := shellLine(line)
		if !whole {
			unsure = unsure || c.left(line)
			continue
		}
		for _, p := range parts {
			is, open := c.command(p.text)
			plain, unsure = plain || is, unsure || open
		}
	}
	return plain, unsure
}

// command is text for one command: a call by itself or through another program
// is judged by its words, and one inside a word is not judged. A word that is
// the program with no verb after it, as a package or an image of that name is,
// leaves the call to the words that follow.
func (c plainCall) command(text string) (plain, unsure bool) {
	words := shellWords(text)
	for i, w := range words {
		args := words[i+1:]
		if !c.starts(w) || !c.hasVerb(args) {
			continue
		}
		if name, _ := program(words); i > 0 && onlyNames(name) {
			break
		}
		if slices.ContainsFunc(args, c.turnsOn) {
			return false, false
		}
		open := slices.ContainsFunc(args, func(a string) bool { return strings.Contains(a, "$") })
		return !open, open
	}
	name, _ := program(words)
	return false, c.left(text) && (!onlyNames(name) || substitutes(text))
}

// starts is whether a word is the program, or a variable named after it.
func (c plainCall) starts(word string) bool {
	return toolName(unquoted(word)) == c.program || strings.HasPrefix(unquoted(word), "$") && strings.Contains(strings.ToLower(word), c.program)
}

// turnsOn is whether a word is the option, by itself or as true.
func (c plainCall) turnsOn(word string) bool {
	return unquoted(word) == c.option || unquoted(word) == c.option+"=true"
}

// hasVerb is whether args begin with the verb, options and their values before
// it left out.
func (c plainCall) hasVerb(args []string) bool {
	for i, a := range args {
		a = unquoted(a)
		if a == c.verb {
			return true
		}
		if !strings.HasPrefix(a, "-") && (i == 0 || !strings.HasPrefix(unquoted(args[i-1]), "-")) {
			return false
		}
	}
	return false
}

// onlyNames is whether a program prints or looks for the words it is handed
// and runs none.
func onlyNames(name string) bool {
	return slices.Contains([]string{"echo", "printf", "grep", "rg"}, toolName(name))
}

// lineFrom is the first line of data from the line from on that names the call
// without its option, from itself where the call is spread over lines.
func (c plainCall) lineFrom(data []byte, from int) int {
	lines := strings.Split(string(data), "\n")
	for i := max(from, 1); i <= len(lines); i++ {
		if c.left(lines[i-1]) && !strings.HasPrefix(strings.TrimSpace(lines[i-1]), "#") {
			return i
		}
	}
	return from
}
