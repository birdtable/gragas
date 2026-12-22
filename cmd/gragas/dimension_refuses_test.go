package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestADimensionThatRefusesIsOneAProjectCanDeclare: a rulebook whose dimension
// refuses a package with no tag of it is loaded only when a project can declare
// one. A pin takes a part or a kind by the tag alone, so there a tag is enough;
// any other dimension needs a declared matcher.
// Risk: no rulebook can refuse on kind, or one is loaded that refuses every
// project whatever it declares.
// Planted: the matcher asked of a part and a kind too (their rows red); part
// and kind left out with no tag of them (the row with no kind red); every
// dimension let through (the language row red).
func TestADimensionThatRefusesIsOneAProjectCanDeclare(t *testing.T) {
	t.Parallel()
	const check = "a dimension that refuses is one a project can declare"
	const matcher = `{"matcher_kind":"declared","name":"language:go","tag_id":"language.go"}`
	for name, c := range map[string]struct {
		dimension, tag, matcher string
		refused                 bool
	}{
		"a kind with no matcher":           {dimension: "kind", tag: "kind.cli"},
		"a part with no matcher":           {dimension: "part", tag: "go"},
		"a kind the rulebook has none of":  {dimension: "kind", refused: true},
		"a language with no matcher":       {dimension: "language", tag: "language.go", refused: true},
		"a language a project can declare": {dimension: "language", tag: "language.go", matcher: matcher},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := []model.StoreFile{{Name: "dimensions.jsonl", Data: []byte(`{"dimension_id":"` + c.dimension + `","description":"d","when_missing":"refuse"}` + "\n")}}
			if c.tag != "" {
				files = append(files, model.StoreFile{Name: "tags.jsonl", Data: []byte(`{"tag_id":"` + c.tag + `","dimension_id":"` + c.dimension + `","description":"d"}` + "\n")})
			}
			if c.matcher != "" {
				files = append(files, model.StoreFile{Name: "tag_matchers.jsonl", Data: []byte(c.matcher + "\n")})
			}
			rb, err := hoststore.New(contract.TableFiles(), nil).Load(t.Context(), contract.Tables(), contract.TableChecks(), nil, files)
			if err == nil {
				if cerr := rb.Close(); cerr != nil {
					t.Fatalf("Close: %v", cerr)
				}
			}
			if !c.refused {
				if err != nil {
					t.Errorf("Load: %v; want the rulebook loaded", err)
				}
				return
			}
			if !errors.Is(err, port.ErrRulebookRefused) || !strings.Contains(err.Error(), check) {
				t.Errorf("Load: %v; want it refused by the check %q", err, check)
			}
		})
	}
}
