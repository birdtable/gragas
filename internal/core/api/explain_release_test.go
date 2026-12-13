package coreapi_test

import (
	"encoding/json"
	"errors"
	"maps"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// marshalList writes l in the format release.ParseList reads, for the tests
// that seed a tagged release to read. No release writes one.
func marshalList(l release.List) []byte {
	var b strings.Builder
	b.WriteString("gragas-digests " + strconv.Itoa(release.ListVersion) + "\n")
	b.WriteString("format " + strconv.Itoa(l.Format) + "\n")
	b.WriteString("contract " + l.Contract + "\n")
	for _, e := range l.Files {
		b.WriteString(e.Digest + "  " + e.Path + "\n")
	}
	return []byte(b.String())
}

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
	// The fixture is an overlay: its parent holds each rule it excludes or
	// keeps a record of, the same for both books, as the chain the project's
	// own read hands. The bundle carries no records, so the files' name what
	// the parent holds.
	parent := model.Book{}
	for _, x := range files.Exclusions {
		parent.Rules = append(parent.Rules, model.Rule{ID: x.Rule})
	}
	// The bundle holds no records of a borrowed rule: bookAtLock reads the
	// copy's own (TestAReleasePinsBookKeepsTheRecordsItsCopyHolds...), the
	// files this book has.
	bundled.BindingRecords = files.BindingRecords
	records, _ := link.ReadRecords(files.BindingRecords)
	for _, r := range records {
		parent.Rules = append(parent.Rules, model.Rule{ID: r.Subject})
	}
	index := func(book model.Book) project.Index {
		resolved, err := link.Resolve(book, []model.ChainLayer{{Name: "fixture-base", Book: parent}})
		if err != nil {
			t.Fatalf("Resolve: %v", err)
		}
		return project.IndexOf(book, nil, resolved)
	}
	// Compared as explain prints it: a YAML integer is an int64 and a bundle's
	// an int, the same number in the output.
	got, err := json.Marshal(index(bundled))
	if err != nil {
		t.Fatalf("Marshal the bundle's index: %v", err)
	}
	want, err := json.Marshal(index(files))
	if err != nil {
		t.Fatalf("Marshal the files' index: %v", err)
	}
	if string(got) != string(want) {
		t.Errorf("the explain index of the bundle's book = %s, want the files' %s", got, want)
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

// releasePin is a project pinned to a release whose copy was fetched into
// the releases cache: the fixture bundle, edited by edit, with the digest
// list that holds it and each file of more, and no rule file at all.
func releasePin(t *testing.T, edit func(*mc.BundleDocument), more map[string]string) (*porttest.World, project.Loaded, coreapi.ProjectAsk) {
	t.Helper()
	doc := fixtureBundleDoc(t)
	edit(&doc)
	data, err := contract.Encode(contract.Bundle, doc)
	if err != nil {
		t.Fatalf("Encode the bundle: %v", err)
	}
	tag := map[string]string{coreapi.BundlePath: string(data)}
	maps.Copy(tag, more)
	var entries []release.Entry
	for _, name := range slices.Sorted(maps.Keys(tag)) {
		entries = append(entries, release.Entry{Path: name, Digest: digest.Hex([]byte(tag[name]))})
	}
	list := marshalList(release.List{Format: model.FormatVersion, Contract: model.ContractVersion, Files: entries})
	tag[release.ListPath] = string(list)
	hash := digest.Prefixed(list)
	w := porttest.NewWorld(t)
	w.SeedSchemas("v1/document-bundle.schema.json", "v3/identity.schema.json")
	assets := map[string]string{}
	for name, body := range filesBelow(t, bundleSchemas) {
		assets[path.Join(contract.SchemaDir, "v1", name)] = body
	}
	w.SeedAssets(assets)
	w.Seed(releasesCache, nil)
	w.SeedRelease(parentSource, parentTag, tag)
	got, err := release.Fetch(t.Context(), w.Ports().Remote, w.Ports().Tree, releasesCache, release.Want{Source: parentSource, Version: "0.9.0", ContentHash: hash}, nil)
	if err != nil {
		t.Fatalf("Fetch the release: %v", err)
	}
	root := w.Seed("/proj", map[string]string{})
	l := project.Loaded{Root: root, Rulebook: got.Root, PinPath: ".gragas/pin.yaml",
		Pin: model.Pin{Rulebook: "example", Source: parentSource, Version: "0.9.0", ContentHash: hash, Format: 1}}
	return w, l, coreapi.ProjectAsk{Releases: coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}}
}

// TestAReleasePinsBookIsReadFromItsBundleAlone: a project pinned to a release
// is explained from the release's bundle.json: the copy holds no rule file,
// and the book has the bundle's rules. A release that extends a parent is
// refused, naming the parent, when the copy's rulebook.yaml does not name that
// parent with a source.
// Risk: a release pin still read from rule files, which the lock's digest list
// holds only as a list the release's author could rewrite whole.
func TestAReleasePinsBookIsReadFromItsBundleAlone(t *testing.T) {
	t.Parallel()
	// No parent and no imported rule: the copy holds no record to read, and
	// none is asked of it.
	w, l, ask := releasePin(t, func(d *mc.BundleDocument) {
		d.Identity.Extends = nil
		for i := range d.Rules {
			if d.Rules[i].Origin == mc.OriginImported {
				d.Rules[i].Origin = mc.OriginAuthored
			}
		}
	}, nil)
	doc := fixtureBundleDoc(t)
	book, err := coreapi.BookAtLock(t.Context(), w.Ports(), l, ask)
	if err != nil {
		t.Fatalf("BookAtLock = %v, want the bundle's book", err)
	}
	if len(book.Rules) != len(doc.Rules) || len(book.Rules) == 0 {
		t.Errorf("the book holds %d rules; want the bundle's %d", len(book.Rules), len(doc.Rules))
	}
	// An imported rule and no rulebook.yaml: its records cannot be read, so the
	// book is refused and does not go without them.
	w, l, ask = releasePin(t, func(d *mc.BundleDocument) { d.Identity.Extends = nil }, nil)
	if _, err = coreapi.BookAtLock(t.Context(), w.Ports(), l, ask); !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), "binding records") {
		t.Errorf("a release with an imported rule and no rulebook.yaml: %v, want ErrNotReady naming the binding records", err)
	}
	w, l, ask = releasePin(t, func(d *mc.BundleDocument) {
		d.Identity.Extends = &mc.RulebookExtends{Rulebook: "base", Version: "1.0.0", ContentHash: mc.DigestOrEmpty("t2:" + strings.Repeat("b", 64))}
	}, nil)
	_, err = coreapi.BookAtLock(t.Context(), w.Ports(), l, ask)
	if !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), "base") {
		t.Errorf("an overlay release whose copy names no parent: %v, want ErrNotReady naming the parent base", err)
	}
}

// TestAReleasePinsBookKeepsTheRecordsItsCopyHoldsOfABorrowedRule: an overlay
// release's book carries the binding records of its copy, which its bundle
// does not hold, so explain says of a rule the layer borrows what the YAML
// said: the layer tightened it. A parent whose source the copy's rulebook.yaml
// does not give is refused as before.
// Risk: a bundle read that loses the tightening of a borrowed rule (std.errors.1
// on the fixture overlay), so explain shows the lender's binding.
func TestAReleasePinsBookKeepsTheRecordsItsCopyHoldsOfABorrowedRule(t *testing.T) {
	t.Parallel()
	hash := "t2:" + strings.Repeat("b", 64)
	record := "subject: std.errors.1\ntool: golangci-lint\ntarget: source\nkey: wrapcheck\nvalue: true\nseverity: error\nrung: 1\nrun_point: commit\n"
	identity := strings.Replace(overlayIdentity(hash), "  version: 0.9.0\n", "  version: 0.9.0\n  source: "+parentSource+"\n", 1)
	w, l, ask := releasePin(t, func(d *mc.BundleDocument) {
		d.Identity.Extends = &mc.RulebookExtends{Rulebook: "fixture-parent", Version: "0.9.0", ContentHash: mc.DigestOrEmpty(hash)}
	}, map[string]string{"rulebook.yaml": identity, "bindings/std-errors-1.yaml": record})
	book, err := coreapi.BookAtLock(t.Context(), w.Ports(), l, ask)
	if err != nil {
		t.Fatalf("BookAtLock = %v, want the bundle's book", err)
	}
	if len(book.BindingRecords) != 1 || string(book.BindingRecords[0].Data) != record {
		t.Errorf("the book's binding records = %+v, want the copy's one record", book.BindingRecords)
	}
}

// TestAReleasePinsBookKeepsAnImportedRuleAndTheRecordsOfIt: a release that
// imports a rule keeps the rule's origin, and its copy's records are read, as
// the YAML book reads an importer's.
// Risk: a bundle read that drops the origin, so the records of an imported
// rule name a rule the layer did not borrow.
func TestAReleasePinsBookKeepsAnImportedRuleAndTheRecordsOfIt(t *testing.T) {
	t.Parallel()
	record := "subject: std.errors.1\ntool: golangci-lint\ntarget: source\nkey: wrapcheck\nvalue: true\nseverity: error\nrung: 1\nrun_point: commit\n"
	w, l, ask := releasePin(t, func(d *mc.BundleDocument) {
		d.Identity.Extends = nil
		d.Rules[0].Origin = mc.OriginImported
	}, map[string]string{"rulebook.yaml": overlayIdentity("t2:" + strings.Repeat("b", 64)), "bindings/std-errors-1.yaml": record})
	book, err := coreapi.BookAtLock(t.Context(), w.Ports(), l, ask)
	if err != nil {
		t.Fatalf("BookAtLock = %v, want the bundle's book", err)
	}
	if book.Rules[0].Origin != model.Imported || len(book.BindingRecords) != 1 {
		t.Errorf("origin = %q with %d records, want imported with the copy's one", book.Rules[0].Origin, len(book.BindingRecords))
	}
}
