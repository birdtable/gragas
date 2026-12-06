package coreapi_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestABundleBookSaysWhatTheYAMLBookSaysOfWhatExplainReads: the book a
// release's bundle gives holds, for what explain and tools read (the explain
// index with its preset, the urls, the parent, the tested set, the parts and
// the kinds), what the rulebook's own files give, over the fixture rulebook.
// The bundle lists rules by id, so the files' book is put in that order.
// Risk: a bundle that drops a field explain reads answers an explain, from the
// release's bundle, otherwise than it was answered from its files.
func TestABundleBookSaysWhatTheYAMLBookSaysOfWhatExplainReads(t *testing.T) {
	t.Parallel()
	b, _ := fixtureAssembled(t, "parity/repo", true)
	doc, err := contract.BundleDoc(b)
	if err != nil {
		t.Fatalf("BundleDoc: %v", err)
	}
	files, bundled := b.Book, coreapi.BundleBook(doc)
	files.Rules = slices.Clone(files.Rules)
	slices.SortFunc(files.Rules, func(a, c model.Rule) int { return strings.Compare(string(a.ID), string(c.ID)) })
	if len(files.Rules) == 0 || len(bundled.Rules) != len(files.Rules) {
		t.Fatalf("the bundle's book holds %d rules, the files' %d", len(bundled.Rules), len(files.Rules))
	}
	index := func(book model.Book) project.Index {
		resolved, err := link.Resolve(book, nil)
		if err != nil {
			t.Fatalf("Resolve: %v", err)
		}
		return project.IndexOf(book, nil, resolved)
	}
	if got, want := index(bundled), index(files); !reflect.DeepEqual(got, want) {
		t.Errorf("the explain index of the bundle's book = %+v, want the files' %+v", got, want)
	}
	if got, want := bundled.Identity.Tested, files.Identity.Tested; !reflect.DeepEqual(got, want) {
		t.Errorf("tested = %+v, want %+v", got, want)
	}
	for name, pair := range map[string][2]any{
		"the parts":   {partSlugs(bundled), partSlugs(files)},
		"the kinds":   {kindSlugs(bundled), kindSlugs(files)},
		"the name":    {bundled.Identity.Name, files.Identity.Name},
		"the version": {bundled.Identity.Version, files.Identity.Version},
		"the kind":    {bundled.Identity.Kind, files.Identity.Kind},
		"the exclude": {len(bundled.Exclusions), len(files.Exclusions)},
	} {
		if !reflect.DeepEqual(pair[0], pair[1]) {
			t.Errorf("%s = %v, want %v", name, pair[0], pair[1])
		}
	}
}

func partSlugs(b model.Book) (out []string) {
	for _, l := range b.Structure.Layers {
		for _, p := range l.Parts {
			out = append(out, p.Slug)
		}
	}
	slices.Sort(out)
	return out
}

func kindSlugs(b model.Book) (out []string) {
	for _, k := range b.Structure.Kinds {
		out = append(out, k.Slug)
	}
	slices.Sort(out)
	return out
}

// TestAParentsSourceIsTakenOnlyFromAnExtendsThatNamesTheBundlesParent: the
// source of a release's parent is the one the held copy's own extends gives,
// when that extends names the bundle's rulebook, version and content hash;
// one that names another version or hash, one with no source and none at all
// are each refused naming the parent the bundle gives, and a release with no
// parent needs none.
// Risk: a source taken from an extends that names another parent fetches the
// parent from a place the release's author never gave for it.
func TestAParentsSourceIsTakenOnlyFromAnExtendsThatNamesTheBundlesParent(t *testing.T) {
	t.Parallel()
	bundle := model.Extends{Rulebook: "base", Version: "1.0.0", ContentHash: "t2:aa"}
	for _, tc := range []struct {
		name string
		held *model.Extends
		ok   bool
	}{
		{"the same parent with a source", &model.Extends{Rulebook: "base", Version: "1.0.0", ContentHash: "t2:aa", Source: "git@host:base"}, true},
		{"another version", &model.Extends{Rulebook: "base", Version: "1.1.0", ContentHash: "t2:aa", Source: "git@host:base"}, false},
		{"another content hash", &model.Extends{Rulebook: "base", Version: "1.0.0", ContentHash: "t2:bb", Source: "git@host:base"}, false},
		{"another rulebook", &model.Extends{Rulebook: "other", Version: "1.0.0", ContentHash: "t2:aa", Source: "git@host:other"}, false},
		{"no source", &model.Extends{Rulebook: "base", Version: "1.0.0", ContentHash: "t2:aa"}, false},
		{"no extends", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := bundle
			book := model.Book{Identity: model.RulebookIdentity{Extends: &e}}
			err := coreapi.WithParentSource(&book, tc.held)
			if tc.ok != (err == nil) {
				t.Fatalf("WithParentSource = %v, want a refusal: %v", err, !tc.ok)
			}
			if tc.ok && book.Identity.Extends.Source != "git@host:base" {
				t.Errorf("source = %q, want the held extends'", book.Identity.Extends.Source)
			}
			if !tc.ok && (!strings.Contains(err.Error(), "base 1.0.0") || book.Identity.Extends.Source != "") {
				t.Errorf("WithParentSource = %v, source %q, want a refusal naming base 1.0.0 and no source given", err, book.Identity.Extends.Source)
			}
		})
	}
	none := model.Book{}
	if err := coreapi.WithParentSource(&none, nil); err != nil {
		t.Errorf("a release with no parent: %v, want none", err)
	}
}
