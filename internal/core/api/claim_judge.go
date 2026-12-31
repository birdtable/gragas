package coreapi

// How a claim's command is judged on one example pair: the bad side has to end
// by itself with a code other than 0 and say the linter's rule, and the good
// side has to end with 0 and not say it, or a linter that lists its rules at
// every start would prove any of them.

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// claimSide is what one side of a pair came to: what the command printed and
// how it ended. A side that did not end by itself is no claimSide but an
// error.
type claimSide struct {
	code int
	said bool
}

// claimSideOf reads the output of a command that ended by itself, looking for
// name, the linter's rule.
func claimSideOf(out model.Output, name string) claimSide {
	return claimSide{code: out.Code, said: saysWhole(string(out.Stdout), name) || saysWhole(string(out.Stderr), name)}
}

// badProblem is why a bad side does not prove, "" where it does.
func (s claimSide) badProblem(name string) string {
	switch {
	case s.code == 0:
		return "the bad example ends with 0"
	case !s.said:
		return "the output of the bad example does not say " + name
	}
	return ""
}

// goodProblem is why a good side is no control for a proof, "" where it is.
func (s claimSide) goodProblem(name string) string {
	switch {
	case s.code != 0:
		return "the good example ends with " + strconv.Itoa(s.code)
	case s.said:
		return "the output of the good example says " + name + " too"
	}
	return ""
}

// saysWhole is whether name stands in text, escapes taken out, as a whole
// word: no letter, digit, '-', '_', '/' or '.' stands before or after it.
func saysWhole(text, name string) bool {
	if name == "" {
		return false
	}
	text = proof.Unescaped(text)
	for from := 0; ; {
		i := strings.Index(text[from:], name)
		if i < 0 {
			return false
		}
		i += from
		before, _ := utf8.DecodeLastRuneInString(text[:i])
		after, _ := utf8.DecodeRuneInString(text[i+len(name):])
		if (i == 0 || !wordRune(before)) && (i+len(name) == len(text) || !wordRune(after)) {
			return true
		}
		from = i + 1
	}
}

// wordRune reports whether r goes on with a name: a digit, a letter that has
// two cases, or one of -_/. of ASCII.
func wordRune(r rune) bool {
	if (r >= '0' && r <= '9') || strings.ContainsRune("-_/.", r) {
		return true
	}
	s := string(r)
	return strings.ToLower(s) != strings.ToUpper(s)
}
