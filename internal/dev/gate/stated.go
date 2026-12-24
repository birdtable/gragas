package gate

import (
	"io/fs"
	"strings"

	"github.com/birdtable/gragas/internal/ordered"
)

// Stated is a rule as a release that is a package states it: the fields the
// gate reads, with no file and no line of its own.
type Stated = struct {
	ID, Status, Strength, Statement, Definition string
	Pros, Cons, Paths                           []string
}

// Rules are the rules of a release: stated where bundled says it is a package,
// and else those of the rule files of source (ReadRules). A stated rule has no
// File, so a finding names it by its id. A package with no rule is refused, as
// rule files with none are.
func Rules(stated []Stated, bundled bool, source fs.FS) ([]Rule, error) {
	if !bundled {
		return ReadRules(source)
	}
	if len(stated) == 0 {
		return nil, &Unread{Lines: []string{"no rule read: the release's rule files state none"}}
	}
	out := make([]Rule, 0, len(stated))
	for _, s := range stated {
		part, rest, _ := strings.Cut(s.ID, ".")
		concern, _, _ := strings.Cut(rest, ".")
		why := ordered.NewMap(0)
		why.Set("definition", s.Definition, 0)
		why.Set("pros", anys(s.Pros), 0)
		why.Set("cons", anys(s.Cons), 0)
		scope := ordered.NewMap(0)
		scope.Set("paths", anys(s.Paths), 0)
		fields := ordered.NewMap(0)
		fields.Set("id", s.ID, 0)
		fields.Set("statement", s.Statement, 0)
		fields.Set("reasoning", why, 0)
		fields.Set("scope", scope, 0)
		out = append(out, Rule{ID: s.ID, Part: part, Concern: concern, Status: s.Status, Strength: s.Strength, Fields: fields})
	}
	return out, nil
}

// anys is words as an ordered list holds them.
func anys(words []string) []any {
	out := make([]any, len(words))
	for i, w := range words {
		out[i] = w
	}
	return out
}
