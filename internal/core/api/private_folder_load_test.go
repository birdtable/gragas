package coreapi_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestALoadOfAPrivateFolderRulebookQuotesNoValue: a folder rulebook the store
// refuses is one finding that quotes the value it refused, and no identity, so
// check says no more than that it could not be read where the pin is not marked.
//
// Planted failure: a refused book is taken as public, having no identity.
func TestALoadOfAPrivateFolderRulebookQuotesNoValue(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		private, marked, quoted bool
	}{"private": {private: true}, "marked": {private: true, marked: true, quoted: true}, "public": {quoted: true}} {
		w := tableWorld(t)
		w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/sources.schema.json")
		files := projBook(goRules(changed(rule("go.errors.1", "active", "task", "gate"), func(r *model.Rule) {
			r.Bindings[0].Options = map[string]any{"cellword": 1}
		})), func(b *model.Book) { b.Identity.Private = c.private })
		broken := 0
		for file, text := range files {
			if strings.Contains(text, "cellword") {
				files[file] = strings.ReplaceAll(text, "cellword: 1", "- ZQXMARK")
				files[file] = strings.ReplaceAll(files[file], `{\"cellword\":1}`, `[\"ZQXMARK\"]`)
				files[file] = strings.ReplaceAll(files[file], `{"cellword":1}`, `["ZQXMARK"]`)
				broken++
				if !strings.Contains(files[file], "ZQXMARK") {
					t.Fatalf("%s is not broken: %s", file, files[file])
				}
			}
		}
		if broken == 0 {
			t.Fatal("no file holds the options")
		}
		seeded := map[string]string{}
		for file, text := range files {
			seeded["book/"+file] = text
		}
		seeded[".git"] = "gitdir: elsewhere\n"
		pin := nestedPin
		if c.marked {
			pin = strings.Replace(pin, "{", `{"private":true,`, 1)
		}
		seeded[".gragas/pin.json"] = pin
		root := w.Seed("/proj", seeded)
		got, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), pinFile, coreapi.ProjectAsk{Today: today, Engine: "v1.0.0",
			Files:   coreapi.ProjectNames{Lock: lockPath, Holds: holdsName, State: ".gragas/state.json"},
			Readers: coreapi.Readers{Words: coreapi.ShippedWords()}})
		said := printed(t, coreapi.ProjectDocOf(got, got.Word())) + fmt.Sprint(err)
		if strings.Contains(said, "ZQXMARK") != c.quoted {
			t.Errorf("%s: quoted %v, want %v: %.600s", name, !c.quoted, c.quoted, said)
		}
	}
}

// interrupted is a tree whose table reads answer that the run was stopped.
type interrupted struct {
	port.Tree
}

func (i interrupted) ReadWithin(root model.Root, path string, limit int64, names port.Names) ([]byte, error) {
	if strings.HasSuffix(path, ".jsonl") {
		return nil, context.Canceled
	}
	return i.Tree.ReadWithin(root, path, limit, names)
}

// Planted failure: an interrupted run is said to hold a private rulebook's text.
func TestAnInterruptedLoadOfAPrivateFolderRulebookSaysSo(t *testing.T) {
	t.Parallel()
	w := tableWorld(t)
	w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/sources.schema.json")
	seeded := map[string]string{".git": "gitdir: elsewhere\n", ".gragas/pin.json": nestedPin}
	for file, text := range projBook(goRules(rule("go.errors.1", "active", "task", "gate")), func(b *model.Book) { b.Identity.Private = true }) {
		seeded["book/"+file] = text
	}
	root := w.Seed("/proj", seeded)
	ports := w.Ports()
	ports.Tree = interrupted{ports.Tree}
	got, err := coreapi.CheckProjectAt(t.Context(), ports, string(root), pinFile, coreapi.ProjectAsk{Today: today, Engine: "v1.0.0",
		Files:   coreapi.ProjectNames{Lock: lockPath, Holds: holdsName, State: ".gragas/state.json"},
		Readers: coreapi.Readers{Words: coreapi.ShippedWords()}})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, check says %+v", err, got.NotChecked)
	}
}
