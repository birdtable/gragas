package coreapi_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	firstPlaced  = ".gragas/presets/lint-a/a.mjs"
	secondPlaced = ".gragas/presets/lint-a/b.mjs"
)

// saysItHolds is a plugin of lint-a that needs placed-held and answers held,
// keeping what it was sent.
func saysItHolds(sent *[]string, needs []string, held []string) func(*porttest.StandinPlugin, *coreapi.ProjectAsk) {
	return func(p *porttest.StandinPlugin, _ *coreapi.ProjectAsk) {
		p.Facts.Needs = needs
		p.OnEntries = func(q plugin.EntriesRequest) (plugin.EntriesResponse, error) {
			read := plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "deny", On: true}}}
			if q.Config[0].Path == "a.json" {
				*sent, read.Held = slices.Clone(q.Placed), held
			} else if q.Placed != nil {
				return read, errors.New("placed came with a preset")
			}
			return read, nil
		}
	}
}

func projectWithPlaced() map[string]string {
	return map[string]string{firstPlaced: "one\n", secondPlaced: "two\n", "a.json": "{}\n"}
}

// TestAnExtendingToolsFilledRuleIsHeldOnlyWithEveryPlacedFile: a tool that
// extends a preset takes a filled rule from the files gragas placed, so the
// rule is held only where the plugin says the config holds them all, in order.
//
// Risk: a rule reads as held in a config that dropped the placed file, holds
// one of two, or holds them the other way round.
func TestAnExtendingToolsFilledRuleIsHeldOnlyWithEveryPlacedFile(t *testing.T) {
	t.Parallel()
	both := []string{firstPlaced, secondPlaced}
	needs := []string{plugin.FeaturePlacedHeld}
	const extends = "lint-a extends a preset, so no place is filled"
	for name, c := range map[string]struct {
		needs, held []string
		placed      bool
		sent        []string
		want        string
	}{
		"all held":       {needs: needs, held: both, placed: true, sent: both},
		"no held":        {needs: needs, placed: true, sent: both, want: "a.json of lint-a does not hold the placed " + firstPlaced},
		"an empty held":  {needs: needs, held: []string{}, placed: true, sent: both, want: "a.json of lint-a does not hold the placed " + firstPlaced},
		"one missing":    {needs: needs, held: []string{firstPlaced}, placed: true, sent: both, want: "a.json of lint-a does not hold the placed " + secondPlaced},
		"two swapped":    {needs: needs, held: []string{secondPlaced, firstPlaced}, placed: true, sent: both, want: "a.json of lint-a holds the placed " + firstPlaced + " out of order"},
		"no feature":     {placed: true, want: extends},
		"nothing placed": {needs: needs, want: extends},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			more := projectWithPlaced()
			if !c.placed {
				more = map[string]string{"a.json": "{}\n"}
			}
			var sent []string
			rows := placeRows(checkedWithDeny(t, `"places":{"views":["ui/**"]},`, more, map[string]any{"/deny/0": "views"}, saysItHolds(&sent, c.needs, c.held)))
			if !slices.Equal(sent, c.sent) {
				t.Errorf("the plugin was sent %q, want %q", sent, c.sent)
			}
			if said := strings.Contains(rows, "std.errors.1 isn't held"); said != (c.want != "") || !strings.Contains(rows, c.want) {
				t.Errorf("the rows are %s\nwant %q", rows, c.want)
			}
		})
	}
}

// TestExplainSaysAHeldOnlyRuleIsJudgedByCheck: explain reads no config with
// the placed files, so it says check judges such a rule.
//
// Risk: explain calls a rule held in a config nobody looked at, or says no
// place reaches the tool though one does.
func TestExplainSaysAHeldOnlyRuleIsJudgedByCheck(t *testing.T) {
	t.Parallel()
	var sent []string
	ports, root, ask := projectWithDeny(t, "", `"places":{"views":["ui/**"]},`, projectWithPlaced(), map[string]any{"/deny/0": "views"},
		saysItHolds(&sent, []string{plugin.FeaturePlacedHeld}, nil))
	got, err := coreapi.ExplainProject(t.Context(), ports, string(root), pinFile, []string{"std.errors.1"}, ask)
	if err != nil {
		t.Fatal(err)
	}
	said := fmt.Sprintf("%+v", got)
	const want = "gragas check judges it only where the config holds the placed files of lint-a"
	if !strings.Contains(said, want) || strings.Contains(said, "extends a preset") {
		t.Errorf("explain says %s, want %q", said, want)
	}
}

// TestAProjectInAFolderNamesItsPlacedFilesFromThere: the plugin is sent the
// names the config of that folder has for them, and its answer is held to the
// files of the repository.
//
// Risk: every filled rule of such a project reads as not held.
func TestAProjectInAFolderNamesItsPlacedFilesFromThere(t *testing.T) {
	t.Parallel()
	var sent []string
	both := []string{firstPlaced, secondPlaced}
	ports, start, ask := projectWithDeny(t, "svc", `"places":{"views":["ui/**"]},`, projectWithPlaced(), map[string]any{"/deny/0": "views"},
		saysItHolds(&sent, []string{plugin.FeaturePlacedHeld}, both))
	got, err := coreapi.CheckProjectAt(t.Context(), ports, string(start), pinFile, ask)
	if err != nil {
		t.Fatal(err)
	}
	if rows := placeRows(got); !slices.Equal(sent, both) || strings.Contains(rows, "isn't held") || strings.Contains(rows, "placed came with a preset") {
		t.Errorf("the plugin was sent %q and the rows are %s", sent, rows)
	}
}

// TestAPinWithARefusedPlaceStillAsksWhatIsHeld. Risk: a pin that names a place
// the release lacks has the rules said as out of the tool's reach.
func TestAPinWithARefusedPlaceStillAsksWhatIsHeld(t *testing.T) {
	t.Parallel()
	var sent []string
	rows := placeRows(checkedWithDeny(t, `"places":{"nowhere":["ui/**"]},`, projectWithPlaced(), map[string]any{"/deny/0": "views"},
		saysItHolds(&sent, []string{plugin.FeaturePlacedHeld}, nil)))
	if len(sent) != 2 || !strings.Contains(rows, "std.errors.1 isn't held: a.json") || strings.Contains(rows, "extends a preset") {
		t.Errorf("the plugin was sent %q and the rows are %s", sent, rows)
	}
}

// buildsWhatItReads is a plugin that builds its preset as the options of the
// entries and reads a config as those it holds; the release's own file holds
// the plain rule's.
func buildsWhatItReads(p *porttest.StandinPlugin, _ *coreapi.ProjectAsk) {
	p.Facts.Needs = []string{plugin.FeatureMembersAdd, plugin.FeaturePlacedHeld}
	p.Facts.MembersAdd = []plugin.MembersAdd{{Key: "deny", Options: []string{"deny"}}}
	p.OnBuild = func(q plugin.BuildRequest) (plugin.BuildResponse, error) {
		var text []byte
		var err error
		for _, e := range q.Packages[0].Entries {
			if e.Key == "deny" {
				text, err = canon.Encode(e.Options, canon.Canonical)
			}
		}
		return plugin.BuildResponse{Files: []plugin.BuiltFile{{Path: "standin.conf", Role: plugin.RoleBuilt, Text: string(text)}}}, err
	}
	p.OnEntries = func(q plugin.EntriesRequest) (plugin.EntriesResponse, error) {
		text := `{"deny":{"plain":"error"}}`
		if t := q.Config[0].Data.Text; t != nil && strings.HasPrefix(*t, `{"`) {
			text = *t
		}
		options, err := canon.Decode([]byte(text))
		return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "deny", On: true, Options: options}}}, err
	}
}

// TestAPlainRuleOnAFilledRulesKeyIsJudgedWithoutThePlaces: a config that holds
// no placed file is compared with the release's preset as it is with no place
// filled.
//
// Risk: the plain rule is told its options differ, by those of the filled one.
func TestAPlainRuleOnAFilledRulesKeyIsJudgedWithoutThePlaces(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		config  string
		differs bool
	}{
		"as the release has it": {config: `{"deny":{"plain":"error"}}`},
		"another":               {config: `{"deny":{"plain":"off"}}`, differs: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			more := projectWithPlaced()
			more["a.json"] = c.config
			var plain model.RuleID
			ports, root, ask := projectWithBook(t, denyAt{"", `"places":{"views":["ui/**"]},`}, more, map[string]any{"/deny/0": "views"},
				func(book *model.Book) {
					for i, r := range book.Rules {
						for k := range r.Bindings {
							bd := &book.Rules[i].Bindings[k]
							switch {
							case bd.Tool != "lint-a":
							case plain == "":
								plain, bd.Fills, bd.Options = r.ID, nil, map[string]any{"deny": map[string]any{"plain": "error"}}
							default:
								bd.Fills, bd.Options = map[string]any{"/deny/mine/0": "views"}, map[string]any{"deny": map[string]any{"mine": []any{nil}}}
							}
						}
					}
				}, buildsWhatItReads)
			got, err := coreapi.CheckProjectAt(t.Context(), ports, string(root), pinFile, ask)
			if err != nil {
				t.Fatal(err)
			}
			said := slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool { return f.Rule == plain })
			if rows := placeRows(got); said != c.differs || strings.Contains(rows, string(plain)+" isn't held") || !strings.Contains(rows, "isn't held") {
				t.Errorf("findings %+v\nrows %s", got.Findings, rows)
			}
			explained, err := coreapi.ExplainProject(t.Context(), ports, string(root), pinFile, []string{string(plain)}, ask)
			if err != nil {
				t.Fatal(err)
			}
			const why = "gragas check judges it only where the config holds the placed files of lint-a"
			if words := fmt.Sprintf("%+v", explained.Observations); strings.Contains(words, "differ") || !strings.Contains(words, why) {
				t.Errorf("explain of %s says %s, want %q and no word of the comparison", plain, words, why)
			}
		})
	}
}

// TestSidesStatedApartHoldWithoutThePlaces: a plugin that can say which placed
// files a config holds does not lose the sides the release holds apart, where
// the config holds none of them.
//
// Risk: a folder is held to the release's preset, which holds neither side.
func TestSidesStatedApartHoldWithoutThePlaces(t *testing.T) {
	t.Parallel()
	for config, want := range map[string]int{"max 3\n": 0, "max 5\n": 1} {
		got := checkedApart(t, apartProject{parts: `"part:react"`, config: config, extends: true, server: model.Active, placed: true})
		var found []string
		for _, f := range got.Findings {
			if strings.Contains(f.Msg, "max") {
				found = append(found, f.Msg)
			}
		}
		if len(found) != want {
			t.Errorf("%q: findings about max %q, want %d\n%s", config, found, want, placeRows(got))
		}
	}
}
