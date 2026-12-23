// Package pathglob is the one home for path matching: the match of a
// slash-separated path against a glob in gragas's grammar. The glob a plugin's
// read step names, a tag matcher of the rulebook and the gate's check of a
// rulebook's path matchers all write that grammar, the match is
// bmatcuk/doublestar's, and no matcher of ours is kept beside it.
//
// The grammar: a glob is a slash-separated path whose parts are names that may
// hold * (any run of characters but a slash, a leading dot among them, as
// gitignore reads it) and ? (exactly one character but a slash), or ** alone,
// which is any number of folders, none included. The match is case exact.
// Any other glob character ([, ], {, } and the backslash) and a ** beside other
// characters in its part are outside the grammar, so a form on which doublestar
// and the harnesses differ is refused and never matched.
//
// A glob matches from the root of the path it is given: *.go holds a root file
// alone, and **/*.go a file at any depth.
package pathglob

import (
	"errors"
	"fmt"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
)

// ErrGlob is what Parse's refusals match: the glob is outside the grammar.
var ErrGlob = errors.New("the glob is outside the grammar")

// A Glob is a text Parse judged to be in the grammar; the zero value is no
// glob and matches nothing.
type Glob struct{ text string }

// Parse judges g. It refuses, matching ErrGlob, an empty glob, a glob
// character beyond *, ? and **, and a ** with other characters in its part.
// That a part is a name that stays below a folder (not empty, not . or ..) is
// the reader's to judge, as the folder is its own.
func Parse(g string) (Glob, error) {
	if g == "" {
		return Glob{}, fmt.Errorf("the glob is empty: %w", ErrGlob)
	}
	if strings.ContainsAny(g, "[]{}\\") {
		return Glob{}, fmt.Errorf("the glob %q has a glob character beyond *, ? and **: %w", g, ErrGlob)
	}
	for part := range strings.SplitSeq(g, "/") {
		if part == "" {
			return Glob{}, fmt.Errorf("the glob %q has an empty part: %w", g, ErrGlob)
		}
		if strings.Contains(part, "**") && part != "**" {
			return Glob{}, fmt.Errorf("the glob %q has ** with other characters in its part: %w", g, ErrGlob)
		}
	}
	if !doublestar.ValidatePattern(g) {
		return Glob{}, fmt.Errorf("the glob %q is not a pattern: %w", g, ErrGlob)
	}
	return Glob{text: g}, nil
}

// String is the text Parse was given.
func (g Glob) String() string { return g.text }

// Match says whether path, slash-separated and relative to the root the glob
// is written for, matches g, case exact. The root unit, the empty path, is
// matched by a glob of ** alone and by no other; and a glob that ends in /**
// holds the folder it opens as well as what is below it, so gen*/** holds gen.
func (g Glob) Match(path string) bool {
	if g.text == "" {
		return false
	}
	if path == "" {
		return allDoubleStars(g.text)
	}
	return match(g.text, path, doublestar.Match)
}

// match is Match of a path below the root, by try. The ending /** parts but one
// are taken off first: x/**/** holds what x/** holds, so a glob is tried twice at most.
func match(glob, path string, try func(pattern, name string) (bool, error)) bool {
	for strings.HasSuffix(glob, "/**/**") {
		glob = strings.TrimSuffix(glob, "/**")
	}
	for {
		if ok, err := try(glob, path); err == nil && ok {
			return true
		}
		// a glob that ends in /** holds the folder it opens
		folder, ok := strings.CutSuffix(glob, "/**")
		if !ok {
			return false
		}
		glob = folder
	}
}

// allDoubleStars is whether every part of the glob is **.
func allDoubleStars(g string) bool {
	for part := range strings.SplitSeq(g, "/") {
		if part != "**" {
			return false
		}
	}
	return true
}

// Matches is Parse and Match in one call, for a caller that holds a glob as
// text and asks of one path: it answers ErrGlob for a glob outside the grammar.
func Matches(glob, path string) (bool, error) {
	g, err := Parse(glob)
	if err != nil {
		return false, err
	}
	return g.Match(path), nil
}
