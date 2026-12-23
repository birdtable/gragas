package coreapi_test

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestARefusedWithdrawnListSaysNoLogin: a withdrawn list is unsigned, and its
// refusal quotes a reason, a successor or a tag of it. Each is said with no
// login in it, with no names list set, and also where the cut of a long word
// falls before the @. Risk: a password on the screen. Planted failure: the
// finished sentence masked after its words were cut.
func TestARefusedWithdrawnListSaysNoLogin(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("a", 50) + " " + madeUpLogin
	listOf := func(reason string) release.Withdrawn {
		return release.Withdrawn{Entries: []release.Withdrawal{{Release: "1.0.0", Reason: reason, Date: "2026-01-02", Line: 3}}}
	}
	_, syntax := release.ParseWithdrawn([]byte("format: !<" + madeUpLogin + "> 1\n"))
	for name, err := range map[string]error{
		"a dropped withdrawal's reason":      release.AppendOnly(listOf(madeUpLogin), release.Withdrawn{}),
		"a dropped withdrawal's long reason": release.AppendOnly(listOf(long), release.Withdrawn{}),
		"a changed withdrawal's reasons":     release.AppendOnly(listOf(long), listOf("another")),
		"a dropped archive's successor": release.AppendOnly(
			release.Withdrawn{Archived: &release.Archived{Successor: long, Date: "2026-01-02"}}, release.Withdrawn{}),
		"an archive taken back": release.StillArchived(&model.StateArchive{Successor: long, Date: "2026-01-02"}, release.Withdrawn{}),
		"a syntax refusal":      syntax,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if err == nil {
				t.Fatal("no refusal")
			}
			got := coreapi.FetchSaid(nil, "", err).Error()
			if refused, ok := errors.AsType[*release.Refused](err); ok {
				if _, whole := refused.Masked(strings.ToUpper); !whole {
					t.Errorf("%q cannot be said again word by word", refused.Msg)
				}
			}
			if strings.Contains(got, "madeupsecret") {
				t.Errorf("said %q, which holds the password", got)
			}
		})
	}
}

// TestARefusedWithdrawnListHidesANameAcrossTheCut: a long reason or successor
// is cut before it is said, and a listed name the cut falls inside is still not
// said in part. Planted failure: the finished sentence masked after the cut.
func TestARefusedWithdrawnListHidesANameAcrossTheCut(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("a", 76) + " " + madeUpName
	listOf := func(reason string) release.Withdrawn {
		return release.Withdrawn{Entries: []release.Withdrawal{{Release: "1.0.0", Reason: reason, Date: "2026-01-02", Line: 3}}}
	}
	for name, err := range map[string]error{
		"a dropped withdrawal's reason":  release.AppendOnly(listOf(long), release.Withdrawn{}),
		"a changed withdrawal's reasons": release.AppendOnly(listOf(long), listOf("another")),
		"a dropped archive's successor": release.AppendOnly(
			release.Withdrawn{Archived: &release.Archived{Successor: long, Date: "2026-01-02"}}, release.Withdrawn{}),
		"an archive taken back": release.StillArchived(&model.StateArchive{Successor: long, Date: "2026-01-02"}, release.Withdrawn{}),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := explainWorld(t, nil)
			e.SeedOutside("/names", madeUpHash())
			got := coreapi.FetchSaid(e.Ports().Owned, "/names", err).Error()
			if strings.Contains(got, " "+madeUpName[:3]) {
				t.Errorf("said %q, which holds part of the name", got)
			}
		})
	}
}

// TestARefusedReleasesLongLoginIsNotSaid: a release's contract or format that
// holds a login is not said with no names list set, also where the cut of a
// long word falls before the @. Planted failure: the finished sentence hidden
// after its words were cut.
func TestARefusedReleasesLongLoginIsNotSaid(t *testing.T) {
	t.Parallel()
	long := "https://someone:madeupsecret" + strings.Repeat("q", 70) + "@example.test/r"
	contract := `"contract":"` + model.ContractVersion + `"`
	for name, with := range map[string]string{
		"a contract": `"contract":"` + long + `"`,
		"a format":   contract + `,"format":"` + long + `"`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			w.Seed(string(tagBook), map[string]string{"rulebook.yaml": "rulebook: example\n"})
			files := tagFolderFiles()
			// the file's own format member goes, so the planted one is its only
			bundle := regexp.MustCompile(`"format":\d+,?`).ReplaceAllString(files["bundle.json"], "")
			files["bundle.json"] = strings.Replace(bundle, contract, with, 1)
			w.Seed(tagFolder, files)
			w.SeedRepo(tagBook, aRepo())
			_, err := coreapi.PlanReleaseTag(t.Context(), w.Ports(), coreapi.TagAsk{Root: tagBook, Folder: tagFolder})
			if err == nil {
				t.Fatal("no refusal")
			}
			if !strings.Contains(err.Error(), "may hold a login") {
				t.Errorf("said %q, which is not the refusal of the planted word", err.Error())
			}
			if strings.Contains(err.Error(), "madeupsecret") {
				t.Errorf("said %q, which holds the password", err.Error())
			}
		})
	}
}
