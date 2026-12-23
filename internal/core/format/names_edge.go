package format

import (
	"cmp"
	"fmt"
	"regexp"
	"regexp/syntax"
	"slices"
	"strings"
	"unicode/utf8"
)

// name is one pattern of the list. The check and Mask read it by one form, in
// one pass over the line's compiled program, where ^ and $ say "no
// word character before" and "no word character after", a word character being
// an ASCII letter, digit or _: Go's regexp has no lookaround and answers one
// match at a place. Every stretch the line matches as it stands is among them.
type name struct {
	prog *syntax.Prog
	// loose is the line with nothing asked of any place (^, $, \b, \B), which
	// matches wherever prog does, so a text it does not match is not run. It is
	// the line as it stands when it asks nothing.
	loose *regexp.Regexp
}

// compileName reads one line of the list. It refuses a pattern that matches
// the empty text, which would hit nearly every line, and what respell does.
func compileName(text string) (name, error) {
	spelt, err := respell(text)
	if err != nil {
		return name{}, err
	}
	re, err := regexp.Compile("(?i)" + spelt)
	if err != nil {
		return name{}, fmt.Errorf("compile: %w", err)
	}
	tree, err := syntax.Parse("(?i)"+spelt, syntax.Perl)
	if err != nil {
		return name{}, fmt.Errorf("parse: %w", err)
	}
	prog, err := syntax.Compile(tree.Simplify())
	if err != nil {
		return name{}, fmt.Errorf("compile the program: %w", err)
	}
	p := name{prog: prog, loose: re}
	if slices.ContainsFunc(prog.Inst, func(in syntax.Inst) bool { return in.Op == syntax.InstEmptyWidth }) {
		loosen(tree)
		if p.loose, err = regexp.Compile(tree.String()); err != nil {
			return name{}, fmt.Errorf("compile with no place asked: %w", err)
		}
	}
	if len(stretches(p.prog, "")) > 0 {
		return name{}, errEmptyName
	}
	return p, nil
}

// loosen takes every question about a place out of re.
func loosen(re *syntax.Regexp) {
	switch re.Op {
	case syntax.OpBeginLine, syntax.OpEndLine, syntax.OpBeginText, syntax.OpEndText,
		syntax.OpWordBoundary, syntax.OpNoWordBoundary:
		re.Op = syntax.OpEmptyMatch
	default:
	}
	for _, sub := range re.Sub {
		loosen(sub)
	}
}

// spans is where the line is found in s.
func (p name) spans(s string) [][]int {
	if !p.loose.MatchString(s) {
		return nil
	}
	return stretches(p.prog, s)
}

// thread is a place in a program, and where in the text its match began.
type thread struct{ pc, from int }

// stretches is what prog matches in s: for each place a match ends, the
// longest one that ends there, which holds every other. It reads s once, so
// its cost grows with s and not with its square. Of the empty text it answers
// the empty match, when there is one.
func stretches(prog *syntax.Prog, s string) [][]int {
	var out [][]int
	var now, next []thread
	seen := make([]bool, len(prog.Inst))
	from := -1 // where the match that ends here began
	var add func(t thread, pos int, to *[]thread)
	add = func(t thread, pos int, to *[]thread) {
		if seen[t.pc] {
			return
		}
		seen[t.pc] = true
		in := prog.Inst[t.pc]
		switch in.Op {
		case syntax.InstAlt, syntax.InstAltMatch:
			add(thread{int(in.Out), t.from}, pos, to)
			add(thread{int(in.Arg), t.from}, pos, to)
		case syntax.InstCapture, syntax.InstNop:
			add(thread{int(in.Out), t.from}, pos, to)
		case syntax.InstEmptyWidth:
			if holds(asks(in), s, pos) {
				add(thread{int(in.Out), t.from}, pos, to)
			}
		case syntax.InstMatch:
			from = t.from
		case syntax.InstFail:
		default:
			*to = append(*to, t)
		}
	}
	// The threads stand earliest begun first, so the first to reach a place of
	// the program, or its match, is the longest there.
	for pos := 0; ; {
		add(thread{prog.Start, pos}, pos, &now)
		if from >= 0 && (from < pos || s == "") {
			out = append(out, []int{from, pos})
		}
		if pos >= len(s) {
			return out
		}
		r, size := utf8.DecodeRuneInString(s[pos:])
		pos += size
		clear(seen)
		from, next = -1, next[:0]
		for _, t := range now {
			if in := prog.Inst[t.pc]; takes(in, r) {
				add(thread{int(in.Out), t.from}, pos, &next)
			}
		}
		now, next = next, now
	}
}

// asks is the empty-width condition of an InstEmptyWidth, which its Arg holds.
func asks(in syntax.Inst) syntax.EmptyOp {
	return syntax.EmptyOp(in.Arg & 0xff)
}

func takes(in syntax.Inst, r rune) bool {
	switch in.Op {
	case syntax.InstRuneAny:
		return true
	case syntax.InstRuneAnyNotNL:
		return r != '\n'
	default:
		return in.MatchRune(r)
	}
}

// holds is whether the empty-width condition want holds at pos of s.
func holds(want syntax.EmptyOp, s string, pos int) bool {
	before, after := false, false
	if pos > 0 {
		r, _ := utf8.DecodeLastRuneInString(s[:pos])
		before = syntax.IsWordChar(r)
	}
	if pos < len(s) {
		r, _ := utf8.DecodeRuneInString(s[pos:])
		after = syntax.IsWordChar(r)
	}
	switch {
	case want&(syntax.EmptyBeginText|syntax.EmptyBeginLine) != 0 && before,
		want&(syntax.EmptyEndText|syntax.EmptyEndLine) != 0 && after,
		want&syntax.EmptyWordBoundary != 0 && before == after,
		want&syntax.EmptyNoWordBoundary != 0 && before != after:
		return false
	}
	return true
}

// Holds is whether s holds a name as the list is read.
func (n *Names) Holds(s string) bool {
	if n == nil {
		return false
	}
	return n.findHashed(s) || slices.ContainsFunc(n.patterns, func(p name) bool { return len(p.spans(s)) > 0 })
}

// Hide is s with each stretch a pattern holds replaced by MaskedName, stretches
// that overlap as one. A name found by its hash has no stretch: see Holds.
func (n *Names) Hide(s string) string {
	if n == nil {
		return s
	}
	var all [][]int
	for _, p := range n.patterns {
		all = append(all, p.spans(s)...)
	}
	slices.SortFunc(all, func(a, b []int) int { return cmp.Or(cmp.Compare(a[0], b[0]), cmp.Compare(b[1], a[1])) })
	var out strings.Builder
	done := 0
	for i := 0; i < len(all); {
		from, to := all[i][0], all[i][1]
		for i++; i < len(all) && all[i][0] < to; i++ {
			to = max(to, all[i][1])
		}
		out.WriteString(s[done:from])
		out.WriteString(MaskedName)
		done = to
	}
	out.WriteString(s[done:])
	return out.String()
}
