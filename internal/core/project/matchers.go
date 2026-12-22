package project

// Tag matchers: the rows of a rulebook that say what shows a tag in a
// project. A matcher is one of four kinds of evidence, and a fifth (a file's
// content, a condition on a value such as a version range) attaches as one more
// kind here and one more column of the scope's tags, with nothing stubbed now.

import (
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/pathglob"
)

// An Evidence is the kind of fact a matcher reads.
type Evidence string

// The four kinds of evidence of a tag matcher.
const (
	// EvidencePath is a file whose path matches the pattern: the tag is the
	// file's, one row for each file.
	EvidencePath Evidence = "path"
	// EvidenceFilePresent is the pattern matching any path: the tag is the
	// package's.
	EvidenceFilePresent Evidence = "file_present"
	// EvidenceDependency is a dependency of the project's manifests, named: the
	// tag is the package's.
	EvidenceDependency Evidence = "dependency"
	// EvidenceDeclared is a name the project declares of itself: the tag is the
	// package's.
	EvidenceDeclared Evidence = "declared"
)

// A Matcher is one row of tag_matchers: the tag it shows, the kind of evidence
// and its pattern (a path matcher and a file present) or its name (a
// dependency and a declared one).
type Matcher struct {
	ID       int64
	Tag      string
	Evidence Evidence
	// Pattern is a glob in pathglob's grammar, matched from the project's
	// root: **/go.mod holds a go.mod at any depth, a root one included.
	Pattern string
	// Name is the dependency's name, or the declared name.
	Name string
}

// ErrMatcher is what NewMatchers's refusals match: a row that is no matcher.
var ErrMatcher = errors.New("the tag matcher is refused")

// Matchers are the rows of a rulebook, judged once, ready to tag facts with.
type Matchers struct {
	rows  []Matcher
	globs []pathglob.Glob // a row's glob, by its place in rows; zero for a named one
	// declares is the tag of each part and kind by the name a project declares
	// it with (part:go, kind:cli).
	declares map[string]string
}

// Declaring is m that also gives a package the tag of each name of declares it
// declares, where no matcher gave it: a part and a kind are the project's own
// word, as check reads them, and need no matcher.
func (m Matchers) Declaring(declares map[string]string) Matchers {
	m.declares = declares
	return m
}

// NewMatchers judges rows: each has a tag, a kind of evidence that is one of the
// four, a pattern in the grammar for a path and a file present, and a name for a
// dependency and a declared one. A row that is none of these is refused,
// matching ErrMatcher, naming the row; none is dropped.
func NewMatchers(rows []Matcher) (Matchers, error) {
	m := Matchers{rows: append([]Matcher(nil), rows...), globs: make([]pathglob.Glob, len(rows))}
	for i, r := range rows {
		if r.Tag == "" {
			return Matchers{}, fmt.Errorf("matcher %d names no tag: %w", r.ID, ErrMatcher)
		}
		switch r.Evidence {
		case EvidencePath, EvidenceFilePresent:
			g, err := pathglob.Parse(r.Pattern)
			if err != nil {
				return Matchers{}, fmt.Errorf("matcher %d of tag %s: %w: %w", r.ID, r.Tag, err, ErrMatcher)
			}
			m.globs[i] = g
		case EvidenceDependency, EvidenceDeclared:
			if r.Name == "" {
				return Matchers{}, fmt.Errorf("matcher %d of tag %s (%s) names no name: %w", r.ID, r.Tag, r.Evidence, ErrMatcher)
			}
		default:
			return Matchers{}, fmt.Errorf("matcher %d of tag %s has the evidence %q, which is none of path, file_present, dependency and declared: %w", r.ID, r.Tag, r.Evidence, ErrMatcher)
		}
	}
	return m, nil
}

// PathGlob is Glob over pathglob's grammar, the matcher check judges a path
// with: the project's own folder ("") matches what matches no folder at all
// (**), and a glob outside the grammar matches nothing.
func PathGlob(glob, at string) bool {
	g, err := pathglob.Parse(glob)
	return err == nil && g.Match(at)
}
