// Package take holds what `task take` decides about a file: who writes it, what
// its generated block is, and what number a judging that both sides raised gets.
// It starts no program and reads no disk.
package take

import (
	"bytes"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/pathglob"
)

// File is the list of the files a generator owns, from the repository's root.
const File = "gate/generated.txt"

// Kind is who writes a file.
type Kind string

// The kinds, a file two lines hold taking the first of them.
const (
	Hand   Kind = "hand"
	Gen    Kind = "gen"
	Block  Kind = "block"
	Preset Kind = "preset"
	Golden Kind = "golden"
	Other  Kind = "other"
)

// Row is one line of the list.
type Row struct {
	Kind    Kind
	Pattern string
}

// List is the lines of the list.
type List []Row

// Parse reads the list, refusing a line that is not a kind and a pattern.
func Parse(data []byte) (List, error) {
	var list List
	n := 0
	for line := range strings.Lines(string(data)) {
		n++
		f := strings.Fields(line)
		if len(f) == 0 || strings.HasPrefix(f[0], "#") {
			continue
		}
		if len(f) != 2 || rank(Kind(f[0])) < 0 {
			return nil, fmt.Errorf("%s:%d: not a kind and a pattern: %w", File, n, fs.ErrInvalid)
		}
		if _, err := pathglob.Parse(f[1]); err != nil {
			return nil, fmt.Errorf("%s:%d: %w", File, n, err)
		}
		list = append(list, Row{Kind(f[0]), f[1]})
	}
	if len(list) == 0 {
		return nil, fmt.Errorf("%s names no file: %w", File, fs.ErrInvalid)
	}
	return list, nil
}

// kinds are the kinds, the one a file two lines hold takes first.
func kinds() []Kind { return []Kind{Hand, Gen, Block, Preset, Golden, Other} }

func rank(k Kind) int { return slices.Index(kinds(), k) }

// Holds says whether the row's pattern names file.
func (r Row) Holds(file string) bool {
	ok, err := pathglob.Matches(r.Pattern, file)
	return err == nil && ok
}

// Kind is who writes file: Hand for a file no line holds.
func (l List) Kind(file string) Kind {
	all := kinds()
	best := len(all)
	for _, r := range l {
		if i := rank(r.Kind); i < best && r.Holds(file) {
			best = i
		}
	}
	if best == len(all) {
		return Hand
	}
	return all[best]
}

var (
	blockBegin = regexp.MustCompile(`^<!-- ([a-z-]+):begin `)
	// spelled apart, so this file holds no generated-file header
	goHeader = regexp.MustCompile(`^// Code ` + `generated .* DO NOT ` + `EDIT\.$`)
	saysSo   = regexp.MustCompile(`^\s*(?:(?://|#|<!--)\s*(?:[Gg]enerated (?:by|from)|This file was automatically generated)|"(?:\$generated|generated_by)")`)
)

// SaysGenerated says whether file calls itself generated: by its name, or by
// one of its first lines.
func SaysGenerated(file string, data []byte) bool {
	base := path.Base(file)
	if strings.Contains(base, ".gen.") || strings.HasSuffix(base, "_gen.go") {
		return true
	}
	n := 0
	for line := range strings.Lines(string(data)) {
		line = strings.TrimRight(line, "\r\n")
		// Go has one way to say it, and a comment of its own may speak of generating.
		if goHeader.MatchString(line) || !strings.HasSuffix(base, ".go") && saysSo.MatchString(line) {
			return true
		}
		if n++; n == 8 {
			break
		}
	}
	return false
}

// span is the block of data between its begin and end markers, those included.
func span(data []byte) (from, to int, ok bool) {
	at, name := 0, ""
	for line := range bytes.Lines(data) {
		if name == "" {
			if m := blockBegin.FindSubmatch(line); m != nil {
				name, from = string(m[1]), at
			}
		} else if strings.TrimSpace(string(line)) == "<!-- "+name+":end -->" {
			return from, at + len(line), true
		}
		at += len(line)
	}
	return 0, 0, false
}

// WithBlock is data with the generated block of from in place of its own, and
// false when either holds none.
func WithBlock(data, from []byte) ([]byte, bool) {
	a, b, ok := span(data)
	c, d, other := span(from)
	if !ok || !other {
		return data, false
	}
	out := append([]byte{}, data[:a]...)
	out = append(out, from[c:d]...)
	return append(out, data[b:]...), true
}

// ByHandAlike says whether a and b differ in nothing but their generated block.
func ByHandAlike(a, b []byte) bool {
	with, ok := WithBlock(a, b)
	return ok && bytes.Equal(with, b)
}

// JudgedFile holds the line judgedAs.
const JudgedFile = "internal/core/proof/judging_test.go"

var judgedLine = regexp.MustCompile(`(?m)^const judgedAs = "judging-([0-9]{1,9}) [0-9a-f]*"`)

// Judged is the number of the line judgedAs in data, and the whole line.
func Judged(data []byte) (number int, line string, ok bool) {
	m := judgedLine.FindSubmatch(data)
	if m == nil {
		return 0, "", false
	}
	n, err := strconv.Atoi(string(m[1]))
	return n, string(m[0]), err == nil
}

// Holding is the number judgedAs holds once ours and theirs are one, both made
// from base: one above the higher when both raised it, else the raised one.
func Holding(base, ours, theirs int) int {
	if ours > base && theirs > base {
		return max(ours, theirs) + 1
	}
	return max(base, ours, theirs)
}

var hunk = regexp.MustCompile(`(?m)^(index [0-9a-f]+\.\.[0-9a-f]+.*|@@ .*)$`)

// Unplaced is a diff without what says where the change stands and between
// which versions: every other byte, spaces too, stays.
func Unplaced(diff []byte) []byte {
	return hunk.ReplaceAll(diff, []byte("@@"))
}
