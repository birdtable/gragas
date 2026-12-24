package coreapi

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

type linkHistory struct {
	port.History
	texts map[string]string
}

func (h linkHistory) LinkTexts(context.Context, model.Root, string) (map[string]string, error) {
	return h.texts, nil
}

// TestAHookThatIsALinkIsFollowedOnceOrNotAtAll. Risk: a link hides the flag, or
// one waiver says yes to a file nobody read.
func TestAHookThatIsALinkIsFollowedOnceOrNotAtAll(t *testing.T) {
	t.Parallel()
	a := RepoAudit{
		Hooks: []string{"hooks/*"}, Counting: []Counting{{Tool: "scan", IgnoreFlags: []string{"-i"}}},
		History: linkHistory{texts: map[string]string{
			"hooks/good": "../tools/run", "hooks/twice": "../tools/link", "tools/link": "run",
			"hooks/out": "../../run", "hooks/gone": "none", "hooks/abs": "/tools/run", "hooks/through": "../dir/run",
			"dir": "tools",
		}},
		Src: readFS{fstest.MapFS{"tools/run": {Data: []byte("scan -i x\n")}}},
	}
	tracked := []audit.Tracked{{Path: "tools/run"}, {Path: "tools/link", Link: true}, {Path: "dir", Link: true}}
	for _, name := range []string{"good", "twice", "out", "gone", "abs", "through"} {
		tracked = append(tracked, audit.Tracked{Path: "hooks/" + name, Link: true})
	}
	lines := &ignoreLines{}
	lines.flagged(context.Background(), a, tracked)
	var got []string
	for _, f := range lines.flags {
		got = append(got, f.file+" "+f.Flag)
	}
	want := []string{"tools/run -i", "hooks/twice ", "hooks/out ", "hooks/gone ", "hooks/abs ", "hooks/through "}
	if !slices.Equal(got, want) {
		t.Errorf("flagged %q, want %q", got, want)
	}
	s := suppressions{
		rules: []model.Rule{{ID: "sec.a.1", Strength: model.Must, Status: model.Active}},
		bound: []audit.Binding{{Rule: "sec.a.1", Tool: "scan", Key: "key-a"}},
		today: "2026-12-24", say: func(s string) string { return s },
		waivers: []model.Waiver{{ID: "w-1", Rule: "sec.a.1", Path: ".", Expiry: "2027-01-01", State: model.WaiverActive}},
	}
	if out := flagChecks(s, lines, model.ProjectCheck{}).Findings; len(out) != len(want) {
		t.Errorf("under a waiver of the whole project: %v", out)
	}
	s.waivers = nil
	for _, path := range want {
		file, _, _ := strings.Cut(path, " ")
		s.waivers = append(s.waivers, model.Waiver{ID: "w-" + file, Rule: "sec.a.1", Path: file, Expiry: "2027-01-01", State: model.WaiverActive})
	}
	if out := flagChecks(s, lines, model.ProjectCheck{}).Findings; len(out) != len(want)-1 {
		t.Errorf("under a waiver of each file: %v", out)
	}
}
