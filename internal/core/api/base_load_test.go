package coreapi_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestLoadBookReadsItsBase: a rulebook that names a base is read with the
// release it names. Planted failure: rulebook.json's base is not read into the
// identity.
func TestLoadBookReadsItsBase(t *testing.T) {
	t.Parallel()
	want := &model.Base{Name: "acme", Version: "2.1.0", Source: "https://example.com/acme", Publishers: []string{"acme"}}
	below := []model.Base{{Name: "acme", Version: "2.1.0", Fingerprint: "t2:" + model.Digest(strings.Repeat("a", 64))}}
	w := tableWorld(t)
	root := w.Seed("repo", tableBook("book/", func(b *model.Book) { b.Identity.Base, b.Identity.Bases = want, below }))
	r, err := coreapi.LoadBook(t.Context(), w.Ports(), root)
	if err != nil || len(r.Findings) != 0 {
		t.Fatalf("LoadBook = %+v, %v", r.Findings, err)
	}
	if got, want := fmt.Sprintf("%+v", r.Book.Identity.Base), fmt.Sprintf("%+v", want); got != want {
		t.Errorf("base %s, want %s", got, want)
	}
	if got, want := fmt.Sprintf("%+v", r.Book.Identity.Bases), fmt.Sprintf("%+v", below); got != want {
		t.Errorf("bases %s, want %s", got, want)
	}
}

// TestLoadBookReadsWhereARuleCameFrom: a rule line that says the rulebook it
// was written in and its level is read with both. Planted failure: the rules
// table holds neither.
func TestLoadBookReadsWhereARuleCameFrom(t *testing.T) {
	t.Parallel()
	w := tableWorld(t)
	claimed := func(b *model.Book) { b.Rules[0].From, b.Rules[0].Level = "acme", model.LoudWarn }
	alone := w.Seed("alone", tableBook("book/", claimed))
	if r, err := coreapi.LoadBook(t.Context(), w.Ports(), alone); err != nil || !strings.Contains(fmt.Sprintf("%+v", r.Findings), "from or level") {
		t.Errorf("a rulebook on no base whose rule says where it was written: %+v, %v", r.Findings, err)
	}
	root := w.Seed("repo", tableBook("book/", func(b *model.Book) {
		claimed(b)
		b.Identity.Base = &model.Base{Name: "acme", Version: "2.1.0"}
		b.Identity.Bases = []model.Base{{Name: "acme", Version: "2.1.0", Fingerprint: "t2:" + model.Digest(strings.Repeat("a", 64))}}
	}))
	r, err := coreapi.LoadBook(t.Context(), w.Ports(), root)
	if err != nil || len(r.Findings) != 0 {
		t.Fatalf("LoadBook = %+v, %v", r.Findings, err)
	}
	got := slices.IndexFunc(r.Book.Rules, func(x model.Rule) bool { return x.From == "acme" && x.Level == model.LoudWarn })
	if got < 0 {
		t.Errorf("no rule read with from and level")
	}
}
