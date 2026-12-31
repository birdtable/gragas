package coreapi

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestARefusedLoadOfAPrivateReleaseQuotesNoValue: a pinned release whose
// tables the store refuses is refused in words that quote the value, so a
// project whose pin is not marked is told the kind of refusal and no more.
//
// Planted failure: the load's error goes whole into the pin's message.
func TestARefusedLoadOfAPrivateReleaseQuotesNoValue(t *testing.T) {
	t.Parallel()
	const from = "https://example.com/rules.git"
	for name, c := range map[string]struct {
		private, marked, quoted bool
		role                    string
	}{
		"private": {private: true, role: "release"}, "marked": {private: true, marked: true, quoted: true, role: "release"},
		"public": {quoted: true, role: "release"}, "a rulebook's base": {private: true, quoted: true, role: "base"},
	} {
		for _, fails := range []error{format.ErrBadTables, errors.New("no store")} {
			files := map[string]string{
				release.RulebookTable: fmt.Sprintf(`{"contract":3,"name":"tabled","version":"1.0.0","private":%v,"rule_file_dimensions":[]}`, c.private) + "\n",
				"dimensions.jsonl":    "{}\n",
			}
			w := porttest.NewWorld(t)
			w.SeedRelease(from, "v1.0.0", files)
			hash, err := w.Ports().Remote.Sum(t.Context(), w.Seed("/same", files))
			if err != nil {
				t.Fatal(err)
			}
			w.SeedStore(porttest.StoreSeed{Fails: fmt.Errorf("%w: ZQXMARK", fails)})
			pin := pinned{role: c.role, rulebook: "tabled", version: "1.0.0", source: from, hash: hash, field: "content_hash", marked: c.marked}
			_, err = readPinned(t.Context(), w.Ports(), Releases{Cache: string(w.Seed("/cache", nil)), Fetch: true}, pin)
			parent, ok := errors.AsType[*ParentError](err)
			if !ok || errors.Is(fails, format.ErrBadTables) && !errors.Is(err, fails) {
				t.Fatalf("%s, %v: readPinned = %v", name, fails, err)
			}
			for said, text := range map[string]string{"message": parent.Msg, "cause": parent.Why, "error": fmt.Sprint(parent.Err)} {
				if strings.Contains(text, "ZQXMARK") != c.quoted {
					t.Errorf("%s, %v: the %s is %q, quoted want %v", name, fails, said, text, c.quoted)
				}
			}
		}
	}
}

// A held cause keeps what says the release is for a newer gragas: the next
// step is chosen by it, and it holds no text of the release.
func TestAHeldCauseStaysNotReady(t *testing.T) {
	t.Parallel()
	newer := &contract.NotReady{Kind: "changelog", Found: contract.Version{Major: 9}, Reads: contract.Current()}
	got := heldCause(fmt.Errorf("ZQXMARK: %w", newer))
	if _, ok := errors.AsType[*contract.NotReady](got); !ok || strings.Contains(got.Error(), "ZQXMARK") {
		t.Errorf("heldCause = %v, want the newer contract and no quoted text", got)
	}
}
