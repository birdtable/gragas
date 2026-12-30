package audit

import (
	"bufio"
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
// it, and open, for an opening, is a text that ends with it and what may
// stand between. block is a comment that goes on over lines.
type formPattern struct {
	leader     string
	block      bool
	find, open *regexp.Regexp
}

type compiledForm struct {
	model.CommentForm
	patterns []formPattern
	// anyFile is a form read in every file, so not in one its scanner passes
	// over.
	anyFile bool
}

// spaces are the blanks and line ends JavaScript skips, as isSpace says them.
const spaces = `\s\x0B\x{85}\p{Z}\x{FEFF}`

func isSpace(r rune) bool {
	return unicode.IsSpace(r) || unicode.Is(unicode.Z, r) || r == '\uFEFF'
}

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
		switch a {
		case AfterAny:
			out.patterns = append(out.patterns, formPattern{leader: a, find: regexp.MustCompile(flags + word)})
		case AfterLine:
			// A lone carriage return ends a line too.
			out.patterns = append(out.patterns, formPattern{
				leader: a,
				find:   regexp.MustCompile(flags + `\A` + between(f.Between, a) + word),
				open:   regexp.MustCompile(`\A` + between(f.Between, a) + `\z`),
			}, leaderPattern(f, flags, word, "\r"))
		default:
			out.patterns = append(out.patterns, leaderPattern(f, flags, word, a))
		}
	}
	return out
}

// leaderPattern is the patterns of a word after the opening a.
func leaderPattern(f model.CommentForm, flags, word, a string) formPattern {
	return formPattern{
		leader: a,
		block:  a == "/*" || a == "<!--",
		find:   regexp.MustCompile(flags + regexp.QuoteMeta(a) + between(f.Between, a) + word),
		open:   regexp.MustCompile(regexp.QuoteMeta(a) + between(f.Between, a) + `\z`),
	}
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
	// keep is the end of a long line, which the next piece is read with.
	keep string
	// waits says, by form and pattern, an opening before what is kept still
	// waits for its word.
	waits   map[[2]int]bool
	done    []int // per form: the last word end already judged
	end     int   // the offset after what is read
	line    int
	lineAt  int // the offset the line begins at
	lead    leading
	seen    map[string]map[int]bool // per kind, its words' offsets, or less the line
	waiting []Counted               // for a comment's end on the same line
	out     []Counted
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
	s := &formScan{file: p, forms: forms, done: make([]int, len(forms)), line: 1, seen: map[string]map[int]bool{}, waits: map[[2]int]bool{}}
	return s.scan(bufio.NewReaderSize(r, formPiece))
}

// scan reads in to its end. The forms of a secret scanner are dropped first
// for a file it does not read.
func (s *formScan) scan(in *bufio.Reader) ([]Counted, error) {
	head, err := in.Peek(PassedHead)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("read the first bytes: %w", err)
	}
	if ofAnApplication(head) {
		s.forms = slices.DeleteFunc(s.forms, func(f compiledForm) bool { return f.anyFile })
		if len(s.forms) == 0 {
			return nil, nil
		}
		s.done = s.done[:len(s.forms)]
	}
	for {
		line, err := in.ReadSlice('\n')
		full := errors.Is(err, bufio.ErrBufferFull)
		if err != nil && !full && !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("read a line: %w", err)
		}
		s.read(strings.TrimSuffix(string(line), "\n"), !full)
		if errors.Is(err, io.EOF) {
			return s.out, nil
		}
		if !full {
			s.end++
			s.line++
			s.lineAt = s.end
		}
	}
}

// read judges one piece of a line; last says the line ends with it.
func (s *formScan) read(text string, last bool) {
	buf := s.keep + text
	at := s.end - len(s.keep) // the offset of buf's first byte
	s.end += len(text)
	bol := s.lineAt - at // where the line begins in buf, if it does
	leadEnd := s.lead.read(text, s.end-len(text), s.line == 1, last)
	// A word at the end of a piece waits for what follows it, which may be as
	// long as "-->" or a blank of three bytes.
	limit := s.end
	if !last {
		limit -= 3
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
	s.carry(buf, bol, last)
}

// piece is what one read judges: the text, the offset of its first byte,
// where the line and the first comments end in it, the offset a word may not
// pass, and whether the line ends with it.
type piece struct {
	buf                     string
	at, bol, leadEnd, limit int
	last                    bool
}

// view is the text the pattern p is matched on: what was read, from its
// line's start for a form read there, or led by the opening still waiting for
// its word. off is where the view begins in buf.
func view(p formPattern, waits bool, buf string, bol int) (text string, off int, ok bool) {
	lead := p.leader + " "
	if p.leader == AfterLine {
		if !waits {
			return buf[max(bol, 0):], max(bol, 0), bol >= 0
		}
		lead = " "
	}
	if waits {
		return lead + buf, -len(lead), true
	}
	return buf, 0, true
}

// match notes each word of the i'th form f in p.
func (s *formScan) match(i int, f compiledForm, p piece) {
	for j, pat := range f.patterns {
		text, off, ok := view(pat, s.waits[[2]int{i, j}], p.buf, p.bol)
		if !ok {
			continue
		}
		for _, m := range pat.find.FindAllStringSubmatchIndex(text, -1) {
			start, word, wordEnd := off+m[0], off+m[2], off+m[3]
			end := p.at + wordEnd
			if end > p.limit || end <= s.done[i] || f.Leading && p.at+start >= p.leadEnd {
				continue
			}
			s.found(f, p.at+word, excerpt(p.buf, word), f.Closed && !strings.Contains(p.buf[wordEnd:], "*/"), p.last)
		}
	}
}

// found notes a word of f at the offset word, once for its kind: once a
// place, and once a line where f's words are read anywhere, since they are no
// directive of their own and the tool passes over the line. One that wants its
// comment's end waits for it while the line goes on.
func (s *formScan) found(f compiledForm, word int, text string, open, last bool) {
	key := word
	if slices.Contains(f.After, AfterAny) {
		key = -s.line // no offset is below zero
	}
	if open && last || s.seen[f.Kind][key] {
		return
	}
	if s.seen[f.Kind] == nil {
		s.seen[f.Kind] = map[int]bool{}
	}
	s.seen[f.Kind][key] = true
	c := Counted{Kind: DirectiveKind(f.Kind), File: s.file, Line: s.line, Text: text, AsText: true}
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

// carry keeps what the next piece is read with: the end of a long line, and
// which openings before it still wait for a word, however long ago. A line
// comment's opening does not pass the line's end.
func (s *formScan) carry(buf string, bol int, last bool) {
	tail := runeStart(buf, max(0, len(buf)-formOverlap))
	if last {
		tail = len(buf)
	}
	open := s.openings(buf, bol, last)
	// An opening cut in two is kept whole.
	for k, at := range open {
		if at >= 0 && at < tail && at+len(s.forms[k[0]].patterns[k[1]].leader) > tail && !last {
			tail = at
		}
	}
	clear(s.waits)
	for k, at := range open {
		s.waits[k] = last || at < tail
	}
	s.keep = strings.Clone(buf[tail:])
}

// pastWord is the most that may follow a word that is not judged yet: a
// blank or a comment's end of three bytes, and the three after it a piece
// holds back.
const pastWord = 6

// openings is where in buf each opening that waits for a word begins, by form
// and pattern; one before buf is negative.
func (s *formScan) openings(buf string, bol int, last bool) map[[2]int]int {
	open := map[[2]int]int{}
	for i, f := range s.forms {
		for j, p := range f.patterns {
			k := [2]int{i, j}
			if p.open == nil || last && !p.block {
				continue
			}
			text, off, ok := view(p, s.waits[k], buf, bol)
			if !ok || p.leader != AfterLine && !strings.Contains(text, p.leader) {
				continue
			}
			if at := f.opening(p, text, last); at >= 0 {
				open[k] = off + at
			}
		}
	}
	return open
}

// opening is where in text an opening of p begins that still waits for its
// word: nothing follows it but what may stand between and, where the line goes
// on, the start of one of f's words or of what ends it. Of several it is the
// first, so that a later one does not drop one that waits. -1 is none.
func (f compiledForm) opening(p formPattern, text string, last bool) int {
	whole := len(text) - cutRune(text)
	longest := 0
	if !last {
		for _, w := range f.Words {
			longest = max(longest, len(w)+pastWord)
		}
	}
	first := -1
	for n := 0; n <= min(longest, whole); n++ {
		if !f.starts(text[whole-n : whole]) {
			continue
		}
		if at := p.open.FindStringIndex(text[:whole-n]); at != nil && (first < 0 || at[0] < first) {
			first = at[0]
		}
	}
	return first
}

// starts says whether text is the start of one of f's words, or a word and the
// start of what ends it.
func (f compiledForm) starts(text string) bool {
	return text == "" || slices.ContainsFunc(f.Words, func(w string) bool {
		w = strings.TrimSuffix(w, " ")
		n := min(len(text), len(w))
		return len(text) <= len(w)+pastWord && (text[:n] == w[:n] || f.AnyCase && strings.EqualFold(text[:n], w[:n]))
	})
}

// runeStart is i moved back to the first byte of the rune it is in, which is
// at most three bytes before. Where none is there, the text is no rune and i
// stays, so a file of such bytes is not kept whole.
func runeStart(text string, i int) int {
	for j := i; j >= max(0, i-3) && j < len(text); j-- {
		if text[j]&0xC0 != 0x80 {
			return j
		}
	}
	return i
}

// cutRune is how many bytes at the end of text are a rune a piece cut short.
func cutRune(text string) int {
	if text == "" {
		return 0
	}
	i := runeStart(text, len(text)-1)
	// The first byte of a rune says how many bytes it has.
	need := 1
	for _, lead := range []byte{0xC0, 0xE0, 0xF0} {
		if text[i] >= lead {
			need++
		}
	}
	if need <= len(text)-i {
		return 0
	}
	return len(text) - i
}

// excerpt is the text of buf around the byte at i, a copy: the row outlives
// the text.
func excerpt(buf string, i int) string {
	return strings.Clone(strings.ToValidUTF8(strings.TrimSpace(buf[max(0, i-formExcerpt):min(len(buf), i+formExcerpt)]), ""))
}

// leading follows the comments a file opens with, past which a form that is
// read only there finds nothing.
type leading struct {
	block, line, over bool
	// held is the end of a piece that may begin or end a comment or a blank,
	// and at is where the first comments end, once over.
	held string
	at   int
}

// read is the offset up to which the text is still among the file's first
// comments, after the piece at from; last says the line ends with it.
func (l *leading) read(piece string, from int, first, last bool) int {
	if l.over {
		return l.at
	}
	end := from + len(piece)
	rest := l.held + piece
	l.held = ""
	for {
		if l.line {
			l.line = !last
			return end
		}
		if l.block {
			after, ok := l.closeBlock(rest, last)
			if !ok {
				return end
			}
			rest = after
		}
		rest = strings.TrimLeftFunc(rest, isSpace)
		switch {
		case rest == "":
			return end
		case strings.HasPrefix(rest, "//") || first && strings.HasPrefix(rest, "#!"):
			l.line = true
		case strings.HasPrefix(rest, "/*"):
			l.block, rest = true, rest[2:]
		case !last && (rest == "/" || first && rest == "#" || cutRune(rest) == len(rest)):
			l.held = rest
			return end
		default:
			l.over, l.at = true, end-len(rest)
			return l.at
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

// closeBlock is what follows the end of the block comment rest is in; ok is
// false where it has none yet.
func (l *leading) closeBlock(rest string, last bool) (after string, ok bool) {
	_, after, ok = strings.Cut(rest, "*/")
	if !ok {
		if !last && strings.HasSuffix(rest, "*") {
			l.held = "*"
		}
		return "", false
	}
	l.block = false
	return after, true
}
