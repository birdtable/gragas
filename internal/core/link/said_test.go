package link_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
)

// TestAValueACheckerDeclarationRefusesIsSaidMasked: a refusal that writes a
// value, a word or a key of a declaration writes what Said gives for it, and
// with no Said what was read. Risk: a login or a listed name in a declaration is printed.
func TestAValueACheckerDeclarationRefusesIsSaidMasked(t *testing.T) {
	t.Parallel()
	s := checkerSchema(t)
	for name, decl := range map[string]string{
		"text":   strings.Replace(ownDecl, "licence: Apache-2.0", "licence: [zorbquux]", 1),
		"format": strings.Replace(ownDecl, "format: 3", "format: zorbquux", 1),
		"word":   strings.Replace(ownDecl, "tool: lint-a", `tool: "x\tzorbquux"`, 1),
		"held":   strings.Replace(ownDecl, "tool: lint-a", `tool: "$zorbquux"`, 1),
		"key":    ownDecl + "zorbquux: 1\n",
		"path":   strings.Replace(ownDecl, "tests: testdata", `tests: "x\tzorbquux/.."`, 1),
		"spelt":  strings.Replace(ownDecl, "tests: testdata", `tests: "x\t$zorbquux"`, 1),
	} {
		in := cleanCheckers()
		file(&in, "checkers/own-plugin/checker.yaml", decl)
		for _, said := range []struct {
			say  func(any) any
			want bool
		}{{nil, true}, {func(any) any { return "hidden" }, false}} {
			in.Said = said.say
			_, found := link.Checkers(s, in)
			if len(found) == 0 || strings.Contains(found[0].Msg, "zorbquux") != said.want {
				t.Errorf("%s, said %t: %+v", name, !said.want, found)
			}
		}
	}
}
