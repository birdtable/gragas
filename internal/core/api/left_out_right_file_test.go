package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestPresetAndUpgradeNameALeftOutRuleOverARightFile: over a placed file that
// is already what the release and the project make, preset and upgrade each
// name the rule the file leaves out, with its reason. Risk: a rule that holds
// nothing, said only on the day the file is written.
func TestPresetAndUpgradeNameALeftOutRuleOverARightFile(t *testing.T) {
	t.Parallel()
	const want = "the file placed for standin leaves out base.a.1, for a target the tool's plugin doesn't cover"
	// a release with one rule bound at a target the tool's plugin doesn't serve
	uncovered := func(files map[string]string) {
		book := followedBook(t)
		rule := book.Rules[0]
		rule.ID, rule.Status, rule.Scope = "base.a.1", model.Active, nil
		rule.Bindings = []model.Binding{{Tool: "standin", Target: model.TargetType(plugin.TargetWorkflow), Key: "k"}}
		book.Rules = append(book.Rules, rule)
		var held struct{ Version string }
		if _, after, ok := strings.Cut(files[format.RulebookFile], `"version":"`); ok {
			held.Version, _, _ = strings.Cut(after, `"`)
		}
		book.Identity.Version = held.Version
		files[format.RulebookFile] = releaseJSON(bookText(t, book))
	}
	said := func(t *testing.T, ch *coreapi.Change) string {
		t.Helper()
		out, _ := ch.Preview(t.Context())
		var lines []string
		for _, s := range out.Plan.Sections {
			lines = append(lines, s.Lines...)
		}
		return strings.Join(lines, "\n")
	}
	t.Run("preset", func(t *testing.T) {
		t.Parallel()
		u := builtFor(upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}, ships: uncovered}, "1.0.0")
		u.files = map[string]string{placedAt: placedText}
		u.files[upLock] = presetHolds(t, u, placedText)
		_, _, _, change := presetIn(t, u)
		ch, err := change()
		if err != nil {
			t.Fatal(err)
		}
		if got := said(t, ch); !strings.Contains(got, want) {
			t.Errorf("preset says:\n%s\nwant %q", got, want)
		}
	})
	t.Run("upgrade", func(t *testing.T) {
		t.Parallel()
		u := builtFor(upProject{lists: []string{"1.0.0", "1.1.0"}, pin: "1.0.0", lock: "1.0.0", places: map[string]string{"1.0.0": placedText, "1.1.0": placedText}, ships: uncovered, files: map[string]string{placedAt: placedText}}, "1.1.0")
		r := u.release(t, "1.0.0")
		u.files[upLock] = holding(upLockOf("1.0.0", porttest.TreeSum(r), r), placedText)
		_, plan, refused, err := upgraded(t, u)
		if err != nil || refused != nil {
			t.Fatalf("got %+v, %v; want a plan", refused, err)
		}
		var lines []string
		for _, s := range plan.Sections {
			lines = append(lines, s.Lines...)
		}
		if got := strings.Join(lines, "\n"); !strings.Contains(got, want) {
			t.Errorf("upgrade says:\n%s\nwant %q", got, want)
		}
	})
}
