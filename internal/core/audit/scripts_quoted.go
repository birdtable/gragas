package audit

import (
	"regexp"
	"slices"
	"strings"
)

var (
	quotedText = regexp.MustCompile("\"(?:[^\"\\\\\n]|\\\\.)*\"|'(?:[^'\\\\\n]|\\\\.)*'|`[^`]*`")
	// callGap is what may stand between the strings of one call.
	callGap = regexp.MustCompile(`^[\s,\[\]{}]*$`)
	// handed is a name that follows the last string and is not one.
	handed = regexp.MustCompile(`^\s*(\+|,[\s\[]*[A-Za-z_.])`)
	// goesOn is a sentence after the comma: a word, then a space, then
	// another word or a quote, which no argument of a call is.
	goesOn = regexp.MustCompile("^\\s*,\\s*([A-Za-z_]+)[ \t]+([A-Za-z_]+|[\"'`])")
)

// sentence says whether what follows a quoted name is more of a sentence. A
// word that a call's argument may start or go on with is not counted as one.
func sentence(after string) bool {
	m := goesOn.FindStringSubmatch(after)
	return m != nil && !slices.Contains([]string{"await", "new", "typeof", "yield"}, m[1]) &&
		!slices.Contains([]string{"if", "unless", "while", "until", "then", "do", "rescue",
			"or", "and", "as", "satisfies", "for"}, m[2])
}

// quoted follows, in a file that is no shell script, a quoted call of a runner:
// a string that starts with its name, the next word in it or in the strings
// after it. at is the folder it runs in.
func (r *reach) quoted(text, at string) {
	spans := quotedText.FindAllStringIndex(text, -1)
	for i, s := range spans {
		words, end := strings.Fields(text[s[0]+1:s[1]-1]), s[1]
		if len(words) == 0 || !isRunner(words[0]) {
			continue
		}
		for _, n := range spans[i+1:] {
			if !callGap.MatchString(text[end:n[0]]) {
				break
			}
			words, end = append(words, strings.Fields(text[n[0]+1:n[1]-1])...), n[1]
		}
		name, args := words[0], words[1:]
		if len(args) > 0 && slices.Contains([]string{"run", "run-script"}, args[0]) {
			args = args[1:]
		}
		computed := len(args) == 0 && handed.MatchString(text[end:]) && !sentence(text[end:]) || len(args) == 1 && strings.ContainsAny(args[0], "$%{")
		switch {
		case computed && r.has(name):
			r.cannot("a line calls " + name + " with a name that is computed")
		case len(args) > 0 && r.knows(name, args[0]):
			r.runner(nil, name, []string{args[0]}, at)
		}
	}
}

// has says whether the runner has anything here to call.
func (r *reach) has(name string) bool {
	switch name {
	case "task":
		return r.tasks != nil
	case "make":
		return r.tracked["Makefile"]
	}
	return len(r.scripts) > 0
}

// knows says whether target is one the runner has here.
func (r *reach) knows(name, target string) bool {
	switch name {
	case "task":
		if r.tasks == nil {
			return false
		}
		_, task, _ := r.tasks.taskOf("", target)
		return task != nil
	case "make":
		if !r.tracked["Makefile"] {
			return false
		}
		text, err := r.in.Read("Makefile")
		return err == nil && regexp.MustCompile(`(?m)^`+regexp.QuoteMeta(target)+`\s*:`).MatchString(text)
	}
	_, ok := r.scripts[target]
	return ok
}
