package project

import (
	"path"
	"slices"
	"strings"
)

// shellPart is one command of a line of shell, and the operator that ends it:
// &&, ||, ;, | or &, empty at the end of the line.
type shellPart struct{ text, end string }

// maxOpen is how many ( and { a line may hold: the functions below call
// themselves for each one inside another, and no line a person writes comes
// near it.
const maxOpen = 64

// unfit is whether a line is none to read: too many ( and {, or a carriage
// return, which the shell takes for a part of a word.
func unfit(line string) bool {
	return strings.Count(line, "(")+strings.Count(line, "{") > maxOpen || strings.Contains(line, "\r")
}

// shellLine is the commands of one line, its comment dropped. whole is false
// for a line gragas cannot read by itself: one that goes on in the next, that
// opens a quote, a subshell, a function or a here document, or that no shell
// would take. gragas knows no more shell than this: a form it does not know is
// refused, never guessed at.
func shellLine(line string) (parts []shellPart, whole bool) {
	if unfit(line) {
		return nil, false
	}
	start := 0
	before := byte(' ') // the character before i, 'a' for a quoted or escaped one
	for i := 0; i < len(line); {
		if n := pastQuoted(line, i); n != i {
			if n < 0 {
				return nil, false
			}
			i, before = n, 'a'
			continue
		}
		if line[i] == '#' && strings.IndexByte(" \t;|&", before) >= 0 && !redirects(line, i) {
			line = line[:i]
			break
		}
		if strings.IndexByte("()", line[i]) >= 0 || strings.HasPrefix(line[i:], "<<") || line[i] == '#' && redirects(line, i) {
			return nil, false
		}
		op := operatorAt(line, i)
		if op == "" {
			before = line[i]
			i++
			continue
		}
		text := strings.TrimSpace(line[start:i])
		if text == "" {
			return nil, false
		}
		parts = append(parts, shellPart{text, op})
		i += len(op)
		start, before = i, ';'
	}
	if rest := strings.TrimSpace(line[start:]); rest != "" {
		return append(parts, shellPart{rest, ""}), true
	}
	return parts, len(parts) == 0 || strings.Contains(";&", parts[len(parts)-1].end)
}

// redirects is whether a redirection stands right before i, where a # leaves
// it without its file.
func redirects(line string, i int) bool {
	return strings.HasSuffix(strings.TrimSuffix(line[:i], "&"), ">") || strings.HasSuffix(strings.TrimSuffix(line[:i], "&"), "<")
}

// operatorAt is the operator at i, empty where there is none: the & of a
// redirection (2>&1, &>log) is none.
func operatorAt(line string, i int) string {
	switch {
	case strings.HasPrefix(line[i:], "&&"), strings.HasPrefix(line[i:], "||"):
		return line[i : i+2]
	case line[i] == ';', line[i] == '|':
		return line[i : i+1]
	case line[i] != '&', i > 0 && strings.IndexByte("<>", line[i-1]) >= 0, strings.HasPrefix(line[i:], "&>"):
		return ""
	default:
		return "&"
	}
}

// pastQuoted is where the quoted piece at i ends (an escaped character, a
// quoted text, a $(command), a ${variable}): i where none starts, -1 where it
// does not end in this line or gragas cannot say where it does. That is so for
// a $'text' and a $[sum] too, which not every shell reads.
func pastQuoted(line string, i int) int {
	switch rest := line[i:]; {
	case rest[0] == '\\':
		if len(rest) < 2 {
			return -1
		}
		return i + 2
	case rest[0] == '\'':
		if n := strings.IndexByte(rest[1:], '\''); n >= 0 {
			return i + n + 2
		}
		return -1
	case strings.HasPrefix(rest, "$'"), strings.HasPrefix(rest, "$["):
		return -1
	case rest[0] == '"':
		return pastDouble(line, i+1)
	case rest[0] == '`':
		return pastBackticks(line, i+1)
	case strings.HasPrefix(rest, "$("):
		return pastCommand(line, i+2)
	case strings.HasPrefix(rest, "${"):
		return pastVariable(line, i+2)
	default:
		return i
	}
}

// pastDouble is the place after the " that ends the text at i. A ' is text in
// it, and so is a $ before one.
func pastDouble(line string, i int) int {
	for i >= 0 && i < len(line) {
		switch {
		case line[i] == '"':
			return i + 1
		case line[i] == '\'', strings.HasPrefix(line[i:], "$'"):
			i++
		default:
			i = pastOne(line, i)
		}
	}
	return -1
}

// pastCommand is the place after the ) that ends the $(command) at i. A
// comment and a here document in it can hide that ), and a case holds a ) that
// ends nothing: gragas reads none of them there.
func pastCommand(line string, i int) int {
	starts := true // whether a word starts at i
	for i >= 0 && i < len(line) {
		c := line[i]
		switch {
		case c == ')':
			return i + 1
		case strings.HasPrefix(line[i:], "<<"), starts && (c == '#' || strings.HasPrefix(line[i:], "case")):
			return -1
		case c == '(':
			i = pastCommand(line, i+1)
		default:
			i = pastOne(line, i)
		}
		starts = strings.IndexByte(" \t;|&<>(", c) >= 0
	}
	return -1
}

// pastBackticks is the place after the ` that ends the command at i: the next
// one that is not escaped, whatever stands between. A comment or a here
// document in it is not read, a quoted one neither.
func pastBackticks(line string, i int) int {
	from := i
	for ; i < len(line) && line[i] != '`'; i++ {
		if line[i] == '\\' {
			i++
		}
	}
	if i >= len(line) {
		return -1
	}
	inner := line[from:i]
	for at := range len(inner) {
		if inner[at] == '#' && (at == 0 || strings.IndexByte(" \t;|&<>(", inner[at-1]) >= 0) {
			return -1
		}
	}
	if strings.Contains(inner, "<<") {
		return -1
	}
	return i + 1
}

// pastVariable is the place after the } that ends the ${variable} at i. Shells
// differ on a ' and a { in it, and on a command in place of the name.
func pastVariable(line string, i int) int {
	if i < len(line) && strings.IndexByte(" \t|(", line[i]) >= 0 {
		return -1
	}
	for i >= 0 && i < len(line) {
		switch line[i] {
		case '}':
			return i + 1
		case '\'', '{':
			return -1
		default:
			i = pastOne(line, i)
		}
	}
	return -1
}

// pastOne is the place after the quoted piece or the one character at i.
func pastOne(line string, i int) int {
	if n := pastQuoted(line, i); n != i {
		return n
	}
	return i + 1
}

// shellWords are the words of one command as they are written, without the
// variables set for it and a ! before it. A blank in quotes ends no word.
func shellWords(part string) []string {
	words := rawWords(part)
	for len(words) > 0 && (words[0] == "!" || isAssignment(words[0])) {
		words = words[1:]
	}
	return words
}

// rawWords are the words of part, its assignments among them.
func rawWords(part string) []string {
	var words []string
	start := 0
	for i := 0; i < len(part); {
		if part[i] != ' ' && part[i] != '\t' {
			if i = pastOne(part, i); i < 0 {
				break
			}
			continue
		}
		if start < i {
			words = append(words, part[start:i])
		}
		i++
		start = i
	}
	if start < len(part) {
		words = append(words, part[start:])
	}
	return words
}

// unquoted is a word as the shell takes it, its quotes and backslashes gone:
// \exit and 'exit' leave a text as exit does.
func unquoted(word string) string {
	return strings.NewReplacer(`\`, "", `'`, "", `"`, "").Replace(word)
}

// nameable is whether a word says itself what it is: it holds no variable, no
// command, no pattern and no redirection.
func nameable(word string) bool {
	return word == "[" || word == "[[" || !strings.ContainsAny(word, "$`{}*?[<>")
}

// program is the first word of a command as the shell takes it, empty where
// the command only sets variables, and whether gragas can name it: not where a
// \ may be left standing, as in a quoted path of Windows.
func program(words []string) (name string, ok bool) {
	if len(words) == 0 {
		return "", true
	}
	w := words[0]
	if strings.Contains(w, `\`) && strings.ContainsAny(strings.Replace(w, `\`, "", 1), "\"'\\") {
		return unquoted(w), false
	}
	return unquoted(w), w == "{" || nameable(w)
}

// substitutes is whether a text holds a command in $( ) or in backticks.
func substitutes(text string) bool {
	return strings.Contains(text, "$(") || strings.Contains(text, "`")
}

// callsInside is whether a command in $( ) or in backticks calls a script or a
// task, whose failing the command around it does not see. Only the first word
// of a command is read without its ending: a later one may be a file's name.
func callsInside(text string) bool {
	between := func(r rune) bool { return strings.ContainsRune(";|&()<>{}=$`", r) }
	called := func(command string) bool {
		words := strings.Fields(command)
		return len(words) > 0 && (calls(words[0]) || slices.ContainsFunc(words, func(w string) bool { return path.Ext(w) == "" && calls(w) }))
	}
	for i := 0; i < len(text); {
		n := pastOne(text, i)
		if n < 0 {
			return false // no line gragas reads
		}
		if text[i] != '\'' && substitutes(text[i:n]) && slices.ContainsFunc(strings.FieldsFunc(unquoted(text[i:n]), between), called) {
			return true
		}
		i = n
	}
	return false
}

// turned is whether a ! turns a command's result round.
func turned(part string) bool { return strings.HasPrefix(part, "! ") || strings.HasPrefix(part, "!\t") }

func isAssignment(word string) bool {
	name, _, ok := strings.Cut(word, "=")
	return ok && name != "" && !strings.ContainsAny(name, "'\"`$/\\-{}<>")
}
