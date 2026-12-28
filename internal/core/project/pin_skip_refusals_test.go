package project_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// pinSkipping is a pin whose skip member is skip, on line 2.
func pinSkipping(skip string) []byte {
	return []byte(`{"format":1,"rulebooks":[{"name":"fixture-parent","source":"https://example.com/book.git","version":"0.9.0"}],"tags":["part:base"],` + "\n" + `"skip":` + skip + `}`)
}

// TestASkipsRefusalSaysNoLogin: no refusal of a skip line says a login written
// in one of its members.
func TestASkipsRefusalSaysNoLogin(t *testing.T) {
	t.Parallel()
	const bad = lockLogin
	for name, line := range map[string]string{
		"rule":     `{"rule":"` + bad + `","until":"2027-01-01"}`,
		"reason":   `{"rule":"a.b.1","reason":"` + bad + `\n"}`,
		"owner":    `{"rule":"a.b.1","owner":"` + bad + `\n"}`,
		"in":       `{"rule":"a.b.1","in":["` + bad + `"]}`,
		"until":    `{"rule":"a.b.1","until":"` + bad + `"}`,
		"a member": `{"rule":"a.b.1","` + bad + `":1}`,
	} {
		_, err := project.ParsePin(nil, "pin.json", pinSkipping("["+line+"]"))
		if err == nil || strings.Contains(err.Error(), "bob:zq") || strings.Contains(err.Error(), "zq@") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestASkipLineTheReaderRefuses: each is refused at the skip's line.
func TestASkipLineTheReaderRefuses(t *testing.T) {
	t.Parallel()
	for name, skip := range map[string]string{
		"an escape sequence in reason": `[{"rule":"a.b.1","reason":"why\u001b[2J"}]`,
		"a line end in reason":         `[{"rule":"a.b.1","reason":"why\nnot"}]`,
		"an escape sequence in owner":  `[{"rule":"a.b.1","owner":"o\u001b[2J"}]`,
		"a line end in owner":          `[{"rule":"a.b.1","owner":"o\r\n"}]`,
		"until that is no date":        `[{"rule":"a.b.1","reason":"why","owner":"o","until":"soon"}]`,
		"a key twice":                  `[{"rule":"a.b.1","rule":"a.b.2"}]`,
		"skip that is no list":         `{"rule":"a.b.1"}`,
		"in of a point":                `[{"rule":"a.b.1","in":["."]}]`,
		"in with an escape sequence":   `[{"rule":"a.b.1","in":["a\u001b[2J"]}]`,
		"in with a line end":           `[{"rule":"a.b.1","in":["a\nb"]}]`,
		"in of a rooted path":          `[{"rule":"a.b.1","in":["/x"]}]`,
	} {
		if _, err := project.ParsePin(nil, "pin.json", pinSkipping(skip)); err == nil || !strings.HasPrefix(err.Error(), "pin.json:2: ") {
			t.Errorf("%s: %v, want a refusal at line 2", name, err)
		}
	}
	p, err := project.ParsePin(nil, "pin.json", pinSkipping(`[]`))
	if err != nil || len(p.Skips) != 0 {
		t.Errorf(`"skip": [] reads as %v, %v; want none`, p.Skips, err)
	}
}

// waive refuses what the reader refuses of reason and owner.
func TestWaiveRefusesAControlCharacter(t *testing.T) {
	t.Parallel()
	for _, val := range []string{"why\u001b[2J", "why\nnot"} {
		req := model.WaiveRule{Rule: "a.b.1", Path: "a.go", Reason: "why", Owner: "o", Expiry: "2027-01-01"}
		reason, owner, at := req, req, req
		reason.Reason, owner.Owner, at.Path = val, val, val
		for _, r := range []model.WaiveRule{reason, owner, at} {
			if err := project.WaiveFields(r, "2026-01-01"); err == nil {
				t.Errorf("waive takes %q", val)
			}
		}
	}
}

// The move of an upgrade leaves the list it is handed as it was.
func TestSkipMovesLeavesItsListAsItWas(t *testing.T) {
	t.Parallel()
	skips := []model.Skip{{Rule: "a.b.1"}, {Rule: "a.b.2", In: []string{"src"}}}
	was := []model.Skip{{Rule: "a.b.1"}, {Rule: "a.b.2", In: []string{"src"}}}
	moves := project.SkipMoves(project.UpgradeInput{Skips: skips, Old: []model.Rule{{ID: "a.b.1"}, {ID: "a.b.2"}}, To: "2.0.0"})
	if len(moves) != 2 || !slices.EqualFunc(skips, was, func(a, b model.Skip) bool { return a.Rule == b.Rule && slices.Equal(a.In, b.In) }) {
		t.Errorf("%d moves, and the list is %+v", len(moves), skips)
	}
}
