package coreapi_test

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// badRowTree is a release's tree whose one checker row carries no digest, as a
// rulebook's source writes it.
func badRowTree(t *testing.T) map[string]string {
	t.Helper()
	var book model.Book
	if err := json.Unmarshal([]byte(followed(t)), &book); err != nil {
		t.Fatal(err)
	}
	wholeValues(book.Rules)
	book.Identity.Version = "0.8.0"
	tree, _ := parentRelease(bookText(t, book))
	out := maps.Clone(tree)
	out["checkers.jsonl"] = `{"name":"house","tool":"golangci-lint","publisher":"alex","licence":"MIT"}` + "\n"
	out["checkers/house/checker.yaml"] = "tool: golangci-lint\n"
	return out
}

// TestAPinOfASourceTagIsSaidBeforeItsTable: a tag that states no fingerprint
// is the rulebook's source, and init and upgrade say so although its checker
// table, which carries no digest, would be refused. A hash typed over such a
// tag, a release's own tag and a refused tag message get no such answer. Risk:
// a person told that the release is bad, or a bad table taken.
func TestAPinOfASourceTagIsSaidBeforeItsTable(t *testing.T) {
	t.Parallel()
	const unmade = "was not made with gragas release"
	const silent = "the source at 0.8.0\n"
	for name, c := range map[string]struct {
		message          string // of the tag, "" for a release's own
		typed            bool
		initSays, upSays string
		not              string
	}{
		"a source tag":                  {message: silent, initSays: unmade, upSays: unmade, not: "checkers.jsonl"},
		"a source tag, its hash typed":  {message: silent, typed: true, initSays: "checkers.jsonl", not: unmade},
		"a release with a bad row":      {initSays: "checkers.jsonl", upSays: "checkers.jsonl", not: unmade},
		"a source tag, message refused": {message: "release other 9.9.9\n\nfingerprint: t2:00\n", initSays: "tag", upSays: "tag", not: unmade},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tree := badRowTree(t)
			sum := porttest.TreeSum(tree)
			seeded := func() (*porttest.World, model.Root, coreapi.ProjectInit) {
				w, root, f := pinnedByHand(t, tree, map[string]string{pinFile: handPin(sum), ".git": "gitdir: elsewhere\n"})
				if c.message != "" {
					w.SeedTag(bookFrom, "v0.8.0", strings.Repeat("ab", 20), c.message)
				}
				return w, root, f
			}
			said := func(road, all, want string) {
				if !strings.Contains(all, want) || strings.Contains(all, c.not) {
					t.Errorf("%s: want %q and no %q:\n%s", road, want, c.not, all)
				}
			}

			w, root, f := seeded()
			if c.typed {
				f.ContentHash = sum
			}
			out, _ := newProjectInit(t, w, root, f, true).Preview(t.Context())
			said("init", fmt.Sprintf("%s %+v %v %s", out.Word, out.Refusal, out.Cause, allLines(out.Plan)), c.initSays)

			if c.upSays == "" {
				return
			}
			w, root, _ = seeded()
			w.SeedRepo(root, porttest.Repo{})
			_, stopped, err := coreapi.Upgrade(t.Context(), w.Ports(),
				model.ChangeAsk{Command: "gragas upgrade", Applies: "gragas upgrade --apply", Who: testWho, Run: "dry-run"},
				coreapi.UpgradeAsk{Start: string(root), PinFile: pinFile, Project: upProject{}.asked(w)})
			all := fmt.Sprintf("%v", err)
			if stopped != nil {
				all += " " + stopped.Observed()
			}
			said("upgrade", all, c.upSays)
		})
	}
}

// TestABadTableIsTakenByNoRoadOverAPin: a pin whose release has a table that
// does not agree with its folders is refused whatever its tag says: the hash
// typed over a silent tag, a hash that is not the tree's, a refused tag
// message and a versions folder. Risk: a release taken as built past its table.
func TestABadTableIsTakenByNoRoadOverAPin(t *testing.T) {
	t.Parallel()
	const silent = "the source at 0.8.0\n"
	other := "t2:" + strings.Repeat("0", 64)
	for name, c := range map[string]struct {
		message   string
		folder    bool
		pin       string // "" for the tree's own hash
		typed     bool
		says, not string
	}{
		"the hash typed over a source tag": {message: silent, typed: true, says: "checkers.jsonl", not: "was not made"},
		"a hash that is not the tree's":    {message: silent, pin: other, says: "content_hash", not: "was not made"},
		"a refused tag message":            {message: "release other 9.9.9\n\nfingerprint: t2:00\n", typed: true, says: "tag", not: "checkers.jsonl"},
		"a versions folder":                {folder: true, says: "checkers.jsonl", not: "was not made"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tree := badRowTree(t)
			hash := cmp.Or(c.pin, porttest.TreeSum(tree))
			w, root, _ := pinnedByHand(t, tree, map[string]string{pinFile: handPin(hash)})
			if c.folder {
				w.SeedFolderRelease(bookFrom, "v0.8.0", tree)
			} else {
				w.SeedTag(bookFrom, "v0.8.0", strings.Repeat("ab", 20), c.message)
			}
			typed := ""
			if c.typed {
				typed = hash
			}
			rs := coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
			_, built, err := coreapi.UnlockedPin(t.Context(), w.Ports(), root, rs, "", typed)
			if built || err == nil || !strings.Contains(err.Error(), c.says) || strings.Contains(err.Error(), c.not) {
				t.Errorf("got built %v and %v; want a refusal saying %q and no %q", built, err, c.says, c.not)
			}
		})
	}
}

// TestARefusedTableLeavesOnlyTheTag: beside a checker table refusal the pinned
// read answers the tag and nothing else. Risk: a caller takes the files or the
// hash of a refused release.
func TestARefusedTableLeavesOnlyTheTag(t *testing.T) {
	t.Parallel()
	tree := badRowTree(t)
	sum := porttest.TreeSum(tree)
	w, _, _ := pinnedByHand(t, tree, map[string]string{pinFile: handPin(sum)})
	w.SeedTag(bookFrom, "v0.8.0", strings.Repeat("ab", 20), "the source at 0.8.0\n")
	pin := model.Pin{Rulebook: "fixture-parent", Version: "0.8.0", Source: bookFrom, ContentHash: sum}
	held, bare, err := coreapi.ReadPinnedAnswer(t.Context(), w.Ports(), releasesCache, pin)
	if ref, ok := errors.AsType[*release.Refused](err); !ok || ref.Cause != release.CheckerBad {
		t.Fatalf("got %v, want the table refused", err)
	}
	only := release.Fetched{Tag: held.Tag}
	if !bare || !reflect.DeepEqual(held, only) || held.Tag.Message == "" {
		t.Errorf("bare %v, held %+v: want the tag and nothing else", bare, held)
	}
}
