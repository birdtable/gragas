package coreapi_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

func TestACheckSaysARulebookIsPrivateAndItsTextsLeftOut(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		mark    string
		leftOut bool
	}{
		"a pin without the mark": {"", true},
		"a pin marked private":   {`"private":true,`, false},
	} {
		w := tableWorld(t)
		w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/sources.schema.json")
		w.Seed("/tried", projBook(goRules(rule("go.errors.1", "active", "task", "gate")), func(b *model.Book) { b.Identity.Private = true }))
		root := w.Seed("/proj", map[string]string{
			".git":              "gitdir: elsewhere\n",
			".gragas/pin.json":  strings.Replace(onePin(`"name":"example","source":"`+bookFrom+`","version":"1.1.0"`, `"part:go"`), "{", "{"+c.mark, 1),
			".gragas/lock.json": lockOfRelease("1.1.0", digest.Prefixed([]byte("bundle")), digest.Prefixed([]byte("tree"))),
		})
		ask := coreapi.ProjectAsk{Today: today, Engine: "v1.0.0", Unreleased: "/tried",
			Files:    coreapi.ProjectNames{Lock: lockPath, Holds: holdsName, State: ".gragas/state.json"},
			Releases: coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema},
			Readers:  coreapi.Readers{Words: coreapi.ShippedWords()}}
		got, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), pinFile, ask)
		if err != nil {
			t.Fatal(err)
		}
		want := []model.PrivateRulebook{{Rulebook: "example", TextsLeftOut: c.leftOut}}
		if doc := coreapi.ProjectDocOf(got, got.Word()); !reflect.DeepEqual(doc.PrivateRulebooks, want) {
			t.Errorf("%s: private_rulebooks = %+v, want %+v", name, doc.PrivateRulebooks, want)
		}
	}
}

func TestAMustRuleOfAPrivateRulebookThatCannotBeCheckedEndsTheRunNotReady(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		pin  string
		held bool
	}{
		"not marked": {"", true},
		"marked":     {`"private":true,`, false},
		"skipped":    {`"skip":[{"rule":"go.errors.1","reason":"later"}],`, false},
	} {
		w := tableWorld(t)
		w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/sources.schema.json")
		w.Seed("/tried", projBook(goRules(changed(rule("go.errors.1", "active", "task", "gate"), func(r *model.Rule) {
			r.Bindings[0].Value = "a sentence of the rulebook"
		})), func(b *model.Book) { b.Identity.Private = true }))
		root := w.Seed("/proj", map[string]string{
			".git":              "gitdir: elsewhere\n",
			".gragas/pin.json":  strings.Replace(onePin(`"name":"example","source":"`+bookFrom+`","version":"1.1.0"`, `"part:go"`), "{", "{"+c.pin, 1),
			".gragas/lock.json": lockOfRelease("1.1.0", digest.Prefixed([]byte("bundle")), digest.Prefixed([]byte("tree"))),
		})
		ask := coreapi.ProjectAsk{Today: today, Engine: "v1.0.0", Unreleased: "/tried",
			Files:    coreapi.ProjectNames{Lock: lockPath, Holds: holdsName, State: ".gragas/state.json"},
			Releases: coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema},
			Readers:  coreapi.Readers{Words: coreapi.ShippedWords()}}
		got, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), pinFile, ask)
		if err != nil {
			t.Fatal(err)
		}
		held := slices.ContainsFunc(got.Unjudged(), func(n model.NotChecked) bool {
			return n.Cause == model.CausePrivate && strings.HasSuffix(n.Msg, ": go.errors.1")
		})
		if held != c.held || held && got.Word() != model.NotReady {
			t.Errorf("%s: rows %+v, word %v, want the rule's row %v", name, got.NotChecked, got.Word(), c.held)
		}
	}
}
