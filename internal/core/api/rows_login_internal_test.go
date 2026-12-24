package coreapi

import (
	"context"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/answer"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

const (
	rowLogin  = "https://someone:kumquat@host.example/r"
	rowHidden = loginNotShown
)

// TestARowSaysNoLoginInAnAddress: a row of a query and of the grouped rules
// shows no login in an address, with a names list and with none. All else
// stands byte for byte: an ssh user with no password, a pattern, a package's
// scope, and the white space around them.
//
// Risk: a password in a row is printed, or a value a reader needs is lost.
func TestARowSaysNoLoginInAnAddress(t *testing.T) {
	t.Parallel()
	listed, err := format.ParseNames([]byte("zorbquux\n"))
	if err != nil {
		t.Fatal(err)
	}
	kept := []string{
		"ssh://git@host.example/r", "git+ssh://git@host.example/r.git", `"ssh://git@host.example/r",`,
		"@mui/* @radix-ui/*", "regex:@sha256:", `^(v?[0-9]+)@[^@"]+`, "a bare someone:kumquat@host.example", "two  spaces\n\tand a tab: ",
	}
	for _, names := range []*format.Names{nil, listed} {
		name := "zorbquux"
		if names != nil {
			name = format.MaskedName
		}
		row := []any{"see\t" + rowLogin + "  for zorbquux\n", 3, []any{rowLogin}}
		for _, k := range kept {
			row = append(row, k)
		}
		got := maskAnswer(names, model.QueryAnswer{Rows: model.StoreRows{Rows: [][]any{row}}}).Rows.Rows[0]
		if want := "see\t" + rowHidden + "  for " + name + "\n"; got[0] != want {
			t.Errorf("list %v: %q, want %q", names != nil, got[0], want)
		}
		if in, ok := got[2].([]any); !ok || in[0] != rowHidden {
			t.Errorf("list %v: a list in a row = %q", names != nil, got[2])
		}
		for i, k := range kept {
			if got[i+3] != k {
				t.Errorf("list %v: %q, want it as it stands, %q", names != nil, got[i+3], k)
			}
		}

		cell := `{"url":"` + rowLogin + `","x":1}`
		inCell := maskAnswer(names, model.QueryAnswer{Rows: model.StoreRows{Rows: [][]any{{cell}}}}).Rows.Rows[0][0]
		if want := `{"url":"` + rowHidden + `","x":1}`; inCell != want {
			t.Errorf("list %v: a cell of JSON = %q, want %q", names != nil, inCell, want)
		}
		for cell, want := range map[string]string{
			`{"` + rowLogin + `":1,"x":2}`:                                           `{"` + rowHidden + `":1,"x":2}`,
			`{"` + rowLogin + `":1,"url":"` + rowLogin + `"}`:                        `{"` + rowHidden + `":1,"url":"` + rowHidden + `"}`,
			`{"url":"` + rowLogin + `","z":"me@host.example"}`:                       `{"url":"` + rowHidden + `","z":"me@host.example"}`,
			`{"x ` + rowLogin + ` y":1,"x https://twin:kumquat@host.example/r y":2}`: `{"x ` + rowHidden + ` y":1,"x ` + rowHidden + ` y 2":2}`,
			`{"a":"https:\/\/someone:kumquat\u0040host.example\/r"}`:                 `{"a":"` + rowHidden + `"}`,
			// no string and no key holds a login: the cell keeps its bytes
			`{"a":"see https://h.test","b":"@x.y z","c":1}`:     `{"a":"see https://h.test","b":"@x.y z","c":1}`,
			`{"registry":"https://h.test","scope":"@acme"}`:     `{"registry":"https://h.test","scope":"@acme"}`,
			"{ \"b\": \"https://h.test\", \"a\": \"@acme\" }\n": "{ \"b\": \"https://h.test\", \"a\": \"@acme\" }\n",
		} {
			if got := maskAnswer(names, model.QueryAnswer{Rows: model.StoreRows{Rows: [][]any{{cell}}}}).Rows.Rows[0][0]; got != want {
				t.Errorf("list %v: a cell of JSON with a login = %q, want %q", names != nil, got, want)
			}
		}

		grouped := answer.Grouped{Unknown: []string{rowLogin}, Groups: []answer.Group{{
			ID: rowLogin, Description: rowLogin, Tags: []string{rowLogin},
			Rows: []answer.Row{{ID: rowLogin, Text: rowLogin, Except: []answer.Exemption{{Paths: rowLogin, Reason: rowLogin}}}},
		}}}
		maskGrouped(names, &grouped)
		g := grouped.Groups[0]
		said := []string{grouped.Unknown[0], g.ID, g.Description, g.Tags[0], g.Rows[0].ID, g.Rows[0].Text, g.Rows[0].Except[0].Paths, g.Rows[0].Except[0].Reason}
		if !slices.Equal(said, slices.Repeat([]string{rowHidden}, len(said))) {
			t.Errorf("list %v: the grouped answer says %q", names != nil, said)
		}
	}
}

// loginRows is a store that answers one row with a login.
type loginRows struct{ port.Rulebook }

func (loginRows) Select(context.Context, string, ...any) (model.StoreRows, error) {
	return model.StoreRows{Rows: [][]any{{rowLogin, 3}}}, nil
}

// TestAPagesStoreSaysNoLoginWithNoList: what the page and the docs export read
// from their store holds no login in an address, with no names list too.
//
// Risk: a password is published in the pages of an export.
func TestAPagesStoreSaysNoLoginWithNoList(t *testing.T) {
	t.Parallel()
	got, err := maskedBook{loginRows{}, nil}.Select(t.Context(), "SELECT 1")
	if err != nil || got.Rows[0][0] != rowHidden || got.Rows[0][1] != 3 {
		t.Errorf("Select = %v, %v", got.Rows, err)
	}
}
