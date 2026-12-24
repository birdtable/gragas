package audit

import (
	"path"
	"slices"
	"strings"
)

// FlagLine is a line that passes a program one of the flags asked for.
type FlagLine struct {
	Flag string
	Line int
}

// FlagLines is each command of text that runs program and passes it one of
// flags, written "--x y", "--x=y", "-x y" or "-xy". A line that ends in "\"
// is read with the next. The program's file name may end in one of ends.
func FlagLines(text, program string, flags, ends []string) []FlagLine {
	var out []FlagLine
	held, at, n := "", 0, 0
	for line := range strings.SplitSeq(text, "\n") {
		n++
		if held == "" {
			at = n
		}
		if rest, goesOn := strings.CutSuffix(strings.TrimRight(line, "\r"), `\`); goesOn {
			held += rest + " "
			continue
		}
		whole := exeExt.ReplaceAllString(held+line, "$1")
		held = ""
		for _, words := range commandWords(whole) {
			for _, flag := range passed(words, program, flags, ends) {
				out = append(out, FlagLine{flag, at})
			}
		}
	}
	return out
}

// shellLine is a line being cut into commands and their words.
type shellLine struct {
	commands    [][]string
	words       []string
	word        strings.Builder
	quote, last byte
	depth       int
	escaped     bool
}

// commandWords is the words of each command of line, quotes taken off. A
// command ends at ";", "|" or "&" outside quotes and brackets, never at a
// redirect, and a "#" that begins an unquoted word ends the line. Outside
// single quotes a "\" takes the next character into the word, and both are
// kept, for a Windows path is written with them. Where the shell's grammar is
// in doubt the command goes on, so a flag is rather read once too often than
// missed.
func commandWords(line string) [][]string {
	s := &shellLine{}
	for i := range len(line) {
		c := line[i]
		if c == '#' && s.quote == 0 && s.word.Len() == 0 && s.last != '"' && s.last != '\'' {
			break
		}
		next := byte(0)
		if i+1 < len(line) {
			next = line[i+1]
		}
		s.read(c, next)
		s.last = c
	}
	s.endCommand()
	return s.commands
}

func (s *shellLine) read(c, next byte) {
	switch {
	case s.escaped || c == '\\' && s.quote != '\'':
		s.escaped = !s.escaped
		s.word.WriteByte(c)
	case c == '"' || c == '\'' || c == '`':
		switch s.quote {
		case 0:
			s.quote = c
		case c:
			s.quote = 0
		}
	case c == ' ' || c == '\t' || c == '\r' || c == '<' || c == '>':
		s.endWord()
	case s.ends(c, next):
		s.endCommand()
	default:
		if c == '(' && s.quote == 0 {
			s.depth++
		}
		if c == ')' && s.quote == 0 && s.depth > 0 {
			s.depth--
		}
		s.word.WriteByte(c)
	}
}

// ends says whether c ends a command here. An "&" or a "|" next to a
// redirect's sign is part of the redirect.
func (s *shellLine) ends(c, next byte) bool {
	if s.quote != 0 || s.depth > 0 {
		return false
	}
	switch c {
	case ';':
		return true
	case '|':
		return s.last != '>'
	case '&':
		return s.last != '>' && s.last != '<' && next != '>'
	}
	return false
}

func (s *shellLine) endWord() {
	if s.word.Len() > 0 {
		s.words = append(s.words, s.word.String())
		s.word.Reset()
	}
}

func (s *shellLine) endCommand() {
	s.endWord()
	if len(s.words) > 0 {
		s.commands = append(s.commands, s.words)
		s.words = nil
	}
}

// passed is the flags of flags that words pass to program.
func passed(words []string, program string, flags, ends []string) []string {
	var out []string
	runs := false
	for _, w := range words {
		w = strings.TrimRight(w, ")}")
		if !runs {
			// a path to it, an image of its name, or either in "$(" or "x=$("
			// cut at a backslash, as a Windows path is, or with each taken
			// out, as a shell does
			bare := strings.ReplaceAll(w, `\`, "")
			runs = isProgram(w[strings.LastIndexAny(w, `(=\`)+1:], program, ends) || isProgram(bare[strings.LastIndexAny(bare, "(=")+1:], program, ends)
			continue
		}
		bare := strings.ReplaceAll(w, `\`, "")
		if i := slices.IndexFunc(flags, func(f string) bool { return isFlag(bare, f) }); i >= 0 {
			out = append(out, flags[i])
		}
	}
	return out
}

// isProgram says whether word is program, by a path, or an image of its name.
// Its file name may end in one of ends.
func isProgram(word, program string, ends []string) bool {
	name, _, _ := strings.Cut(path.Base(word), ":")
	name, _, _ = strings.Cut(name, "@")
	return name == program || slices.ContainsFunc(ends, func(end string) bool { return name == program+end })
}

// isFlag says whether the word w passes flag. A one-letter flag may carry its
// value in the word, and stand behind -v, the one such flag that takes none.
func isFlag(w, flag string) bool {
	if strings.HasPrefix(flag, "--") {
		return w == flag || strings.HasPrefix(w, flag+"=")
	}
	rest, ok := strings.CutPrefix(w, "-")
	return ok && strings.HasPrefix("-"+strings.TrimLeft(rest, "v"), flag)
}
