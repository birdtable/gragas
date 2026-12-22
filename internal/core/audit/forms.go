package audit

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pathglob"
)

// The values of a form's After: a comment's opening, the start of a line, or
// nothing at all.
const (
	AfterLine = "line"
	AfterAny  = "any"
)

// The values of a form's Between, what may stand between After and a word:
// space, the default; space, stars and slashes; or anything but a letter.
const (
	BetweenSpace     = "space"
	BetweenStars     = "stars"
	BetweenNonLetter = "non-letters"
)

// The sizes a text is read by: one piece of a line, what the next piece keeps
// of it, and what a finding keeps of a line each side of its word.
const (
	formPiece   = 64 << 10
	formOverlap = 256
	formExcerpt = 120
)

// AfterValues are the values a form's After may hold.
func AfterValues() []string {
	return []string{"//", "/*", "#", "--", "<!--", AfterLine, AfterAny}
}

// ReadsForm says whether f is read in the file at p.
func ReadsForm(f model.CommentForm, p string) bool {
	return slices.ContainsFunc(f.Files, func(glob string) bool {
		name := p
		if !strings.Contains(glob, "/") {
			name = path.Base(p)
		}
		ok, err := pathglob.Matches(glob, name)
		return ok && err == nil
	})
}

// formPattern is one value of a form's After, compiled: find is a word after
// it, and open, for a comment that goes on over lines, is a text that ends
// with the opening and nothing that ends the wait for a word.
type formPattern struct {
	leader     string
	find, open *regexp.Regexp
}

type compiledForm struct {
	model.CommentForm
	patterns []formPattern
	// anyFile is a form read in every file, so not in a binary one.
	anyFile bool
}

const spaces = `\s\p{Z}\x{FEFF}`

// between is what may stand between leader and a word. A comment's end is not
// passed.
func between(kind, leader string) string {
	switch {
	case kind == BetweenStars:
		return `[` + spaces + `/*]*`
	case kind != BetweenNonLetter:
		return `[` + spaces + `]*`
	case leader == "/*":
		return `(?:[^\p{L}*]|\*+[^\p{L}*/])*\**`
	case leader == "<!--":
		return `(?:[^\p{L}-]|-[^\p{L}-]|--+[^\p{L}>-])*-*`
	}
	return `[^\p{L}]*`
}

// compileForms makes each form's patterns once.
func compileForms(tools []Counting) []compiledForm {
	var out []compiledForm
	for _, c := range tools {
		for _, f := range c.Forms {
			out = append(out, compileForm(f))
		}
	}
	return out
}

// compileForm is one form's patterns. A word that ends in a space wants one
// there; a whole word wants a space, the comment's end or the line's.
func compileForm(f model.CommentForm) compiledForm {
	var words []string
	for _, w := range f.Words {
		q := regexp.QuoteMeta(strings.TrimSuffix(w, " "))
		if strings.HasSuffix(w, " ") {
			q += `[` + spaces + `]`
		}
		words = append(words, q)
	}
	word := "(" + strings.Join(words, "|") + ")"
	if f.WholeWord {
		word += `(?:[` + spaces + `]|\*/|-->|$)`
	}
	flags := ""
	if f.AnyCase {
		flags = "(?i)"
	}
	out := compiledForm{CommentForm: f, anyFile: slices.Contains(f.Files, "*")}
	for _, a := range f.After {
		p := formPattern{leader: a}
		switch a {
		case AfterAny:
			p.find = regexp.MustCompile(flags + word)
		case AfterLine:
			p.find = regexp.MustCompile(flags + `\A` + between(f.Between, a) + word)
		default:
			p.find = regexp.MustCompile(flags + regexp.QuoteMeta(a) + between(f.Between, a) + word)
			if a == "/*" || a == "<!--" {
				p.open = regexp.MustCompile(regexp.QuoteMeta(a) + between(f.Between, a) + `\z`)
			}
		}
		out.patterns = append(out.patterns, p)
	}
	return out
}

// mayHold is a cheap look for any of the form's words, before its patterns
// run: each word up to its first letter where the case is not kept.
func (f compiledForm) mayHold(text string) bool {
	return slices.ContainsFunc(f.Words, func(w string) bool {
		w = strings.TrimSuffix(w, " ")
		if f.AnyCase {
			if i := strings.IndexFunc(w, unicode.IsLetter); i >= 0 {
				w = w[:i]
			}
		}
		return strings.Contains(text, w)
	})
}

// formScan reads one text line by line, a long line in pieces, so no text is
// too large for it. Places are offsets in the text.
type formScan struct {
	file  string
	forms []compiledForm
	// keep is the end of the text already read that the next piece is read
	// with: a piece's overlap, or a comment's opening still waiting for its word.
	keep    string
	done    []int // per form: the last word end already judged
	end     int   // the offset after what is read
	line    int
	lineAt  int // the offset the line begins at
	lead    leading
	seen    map[string]map[int]bool // per kind, the offsets of its words
	waiting []Counted               // for a comment's end on the same line
	out     []Counted
	// binary says the text holds a NUL byte, which drops what the forms that
	// read any file found: anyOut.
	binary bool
	anyOut []Counted
}

// CountForms is the ignore comments of the forms of tools that read the file
// at p, in the text r gives, found with no lexer, so one in a string or an
// example counts too.
func CountForms(tools []Counting, p string, r io.Reader) ([]Counted, error) {
	return countForms(compileForms(tools), p, r)
}

func countForms(all []compiledForm, p string, r io.Reader) ([]Counted, error) {
	var forms []compiledForm
	for _, f := range all {
		if ReadsForm(f.CommentForm, p) {
			forms = append(forms, f)
		}
	}
	if len(forms) == 0 {
		return nil, nil
	}
	s := &formScan{file: p, forms: forms, done: make([]int, len(forms)), line: 1, seen: map[string]map[int]bool{}}
	return s.scan(bufio.NewReaderSize(r, formPiece))
}

// scan reads in to its end. A binary text that only forms of any file read is
// read no further.
func (s *formScan) scan(in *bufio.Reader) ([]Counted, error) {
	onlyAny := !slices.ContainsFunc(s.forms, func(f compiledForm) bool { return !f.anyFile })
	for {
		line, err := in.ReadSlice('\n')
		full := errors.Is(err, bufio.ErrBufferFull)
		if err != nil && !full && !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("read a line: %w", err)
		}
		s.binary = s.binary || bytes.IndexByte(line, 0) >= 0
		if s.binary && onlyAny {
			return nil, nil
		}
		s.read(strings.TrimSuffix(string(line), "\n"), !full)
		if errors.Is(err, io.EOF) {
			break
		}
		if !full {
			s.end++
			s.line++
			s.lineAt = s.end
		}
	}
	if s.binary {
		return s.out, nil
	}
	return append(s.out, s.anyOut...), nil
}

// read judges one piece of a line; last says the line ends with it.
func (s *formScan) read(text string, last bool) {
	buf := s.keep + text
	at := s.end - len(s.keep) // the offset of buf's first byte
	s.end += len(text)
	bol := s.lineAt - at // where the line begins in buf, if it does
	leadEnd := s.lead.read(text, s.end-len(text), s.line == 1)
	// A word at the end of a piece waits for what follows it.
	limit := s.end
	if !last {
		limit -= 2
	}
	// An end of comment in what was kept came before any word that waits.
	s.closes(buf[max(0, len(s.keep)-1):], last)
	for i, form := range s.forms {
		if form.mayHold(buf) {
			s.match(i, form, piece{buf: buf, at: at, bol: bol, leadEnd: leadEnd, limit: limit, last: last})
		}
	}
	for i := range s.done {
		s.done[i] = max(s.done[i], limit)
	}
	s.carry(buf, last)
}

// piece is what one read judges: the text, the offset of its first byte,
// where the line and the first comments end in it, the offset a word may not
// pass, and whether the line ends with it.
type piece struct {
	buf                     string
	at, bol, leadEnd, limit int
	last                    bool
}

// match notes each word of the i'th form f in p.
func (s *formScan) match(i int, f compiledForm, p piece) {
	for _, pat := range f.patterns {
		from := 0
		if pat.leader == AfterLine {
			if from = p.bol; from < 0 {
				continue
			}
		}
		for _, m := range pat.find.FindAllStringSubmatchIndex(p.buf[from:], -1) {
			start, word, wordEnd := from+m[0], from+m[2], from+m[3]
			end := p.at + wordEnd
			if end > p.limit || end <= s.done[i] || f.Leading && p.at+start >= p.leadEnd {
				continue
			}
			s.found(f, p.at+word, excerpt(p.buf, word), f.Closed && !strings.Contains(p.buf[wordEnd:], "*/"), p.last)
		}
	}
}

// found notes a word of f at the offset word, once for its kind. One that
// wants its comment's end waits for it while the line goes on.
func (s *formScan) found(f compiledForm, word int, text string, open, last bool) {
	if open && last || s.seen[f.Kind][word] {
		return
	}
	if s.seen[f.Kind] == nil {
		s.seen[f.Kind] = map[int]bool{}
	}
	s.seen[f.Kind][word] = true
	c := Counted{Kind: DirectiveKind(f.Kind), File: s.file, Line: s.line, Text: text, AsText: true}
	if f.anyFile {
		s.anyOut = append(s.anyOut, c)
		return
	}
	if open {
		s.waiting = append(s.waiting, c)
		return
	}
	s.out = append(s.out, c)
}

// closes ends the wait of each word for a comment's end.
func (s *formScan) closes(buf string, last bool) {
	if strings.Contains(buf, "*/") {
		s.out = append(s.out, s.waiting...)
		s.waiting = nil
	}
	if last {
		s.waiting = nil
	}
}

// carry keeps what the next piece is read with: the end of a long line, and a
// comment's opening with what has followed it while a word may still come.
func (s *formScan) carry(buf string, last bool) {
	tail := max(0, len(buf)-formOverlap)
	open := ""
	for _, f := range s.forms {
		for _, p := range f.patterns {
			if p.open == nil || !strings.Contains(buf, p.leader) {
				continue
			}
			if at := p.open.FindStringIndex(buf); at != nil {
				if k := p.leader + " " + buf[max(at[0]+len(p.leader), tail):]; len(k) > len(open) {
					open = k
				}
			}
		}
	}
	switch {
	case open != "" && last:
		s.keep = open + "\n" // the offsets count the line's end
	case open != "":
		s.keep = open
	case last:
		s.keep = ""
	default:
		s.keep = strings.Clone(buf[tail:])
	}
}

// excerpt is the text of buf around the byte at i, a copy: the row outlives
// the text.
func excerpt(buf string, i int) string {
	return strings.Clone(strings.ToValidUTF8(strings.TrimSpace(buf[max(0, i-formExcerpt):min(len(buf), i+formExcerpt)]), ""))
}

// leading follows the comments a file opens with, past which a form that is
// read only there finds nothing.
type leading struct {
	block, over bool
}

// read is the offset up to which the piece at from is still among the file's
// first comments.
func (l *leading) read(piece string, from int, first bool) int {
	if l.over {
		return from
	}
	rest := piece
	for {
		if l.block {
			_, after, ok := strings.Cut(rest, "*/")
			if !ok {
				return from + len(piece)
			}
			l.block, rest = false, after
		}
		rest = strings.TrimLeft(rest, " \t\r\f\v\ufeff")
		switch {
		case rest == "" || strings.HasPrefix(rest, "//") || first && strings.HasPrefix(rest, "#!"):
			return from + len(piece)
		case strings.HasPrefix(rest, "/*"):
			l.block, rest = true, rest[2:]
		default:
			l.over = true
			return from + len(piece) - len(rest)
		}
	}
}

// formCounted is the forms' ignore comments of one text.
func formCounted(f Doc, forms []compiledForm) []Counted {
	// Most texts hold no form's word, and are not read line by line.
	var held []compiledForm
	for _, form := range forms {
		if form.mayHold(f.Text) {
			held = append(held, form)
		}
	}
	out, err := countForms(held, f.Path, strings.NewReader(f.Text))
	if err != nil {
		return nil // a string's reader gives no error
	}
	return out
}
