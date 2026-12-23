package coreapi_test

import (
	"reflect"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// TestTheMaskedCopyLeavesTheProjectsOwnLists: an exception held by an owner and
// a file set are said with a listed name hidden where there is a list, and with
// a login hidden with a list and with none, and the project handed in keeps the
// words it had.
//
// Risk: the copy shares a list with the run's own result, which is what was
// judged.
func TestTheMaskedCopyLeavesTheProjectsOwnLists(t *testing.T) {
	t.Parallel()
	const login, hidden = "https://someone:zq12pw@host.example/x", "(not shown: it may hold a login)"
	list, err := format.ParseNames([]byte("zorbquux\n"))
	if err != nil {
		t.Fatal(err)
	}
	project := func() model.ProjectCheck {
		return model.ProjectCheck{
			Given: []string{"zorbquux", login, "plain"},
			FileSets: []model.FileSetRow{
				{Rule: "base.zorbquux", In: "zorbquux/*", Folders: 2},
				{Rule: "base.r", In: login},
				{Rule: login, In: "pkg/*"},
			},
		}
	}
	for name, c := range map[string]struct {
		names *format.Names
		word  string
	}{"with no list": {nil, "zorbquux"}, "with a list": {list, format.MaskedName}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p, before := project(), project()
			if c.names != nil {
				p.Names, before.Names = c.names, c.names
			}
			said := coreapi.MaskedProject(p)
			if want := []string{c.word, hidden, "plain"}; !reflect.DeepEqual(said.Given, want) {
				t.Errorf("the exceptions are said %q, want %q", said.Given, want)
			}
			want := []model.FileSetRow{{Rule: "base." + c.word, In: c.word + "/*", Folders: 2}, {Rule: "base.r", In: hidden}, {Rule: hidden, In: "pkg/*"}}
			if !reflect.DeepEqual(said.FileSets, want) {
				t.Errorf("the file sets are said %+v, want %+v", said.FileSets, want)
			}
			if !reflect.DeepEqual(p, before) {
				t.Errorf("the project handed in is now %+v, and was %+v", p, before)
			}
		})
	}
}
