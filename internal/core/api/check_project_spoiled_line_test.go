package coreapi_test

import (
	"errors"
	"maps"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestASpoiledLineIsMendedAtItsStepAlone: gragas.yml holds the CI line after a
// step that writes the PATH. The one finding on the line names that step, and
// neither the workflow init prints nor a line to add. A gragas check without
// --ci in another file, read before or after it, changes nothing of that, and a
// check with nothing installed names that call, once.
// Risk: a second job beside the one that has the line, or a spoiled line that
// hides a call that passes with no rule checked.
func TestASpoiledLineIsMendedAtItsStepAlone(t *testing.T) {
	t.Parallel()
	const own = ".github/workflows/gragas.yml"
	spoiled := ciFile("      - run: echo x >> \"$GITHUB_PATH\"\n      - run: " + wiredCILine + "\n")
	for name, plain := range map[string]string{"alone": "", "a plain call read before": wiredCI, "a plain call read after": ".github/workflows/nightly.yml"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ci := map[string]string{own: spoiled}
			if plain != "" {
				ci[plain] = ciFile("      - run: gragas check\n")
			}
			files := wired()
			delete(files, wiredCI)
			maps.Copy(files, ci)
			got := ofKind(wiringOf(t, files), model.GateWiringMissing)
			if len(got) != 1 || !strings.Contains(got[0].Msg, own) {
				t.Fatalf("findings = %+v, want one, of %s", got, own)
			}
			if want := "in " + own + ", change step 1 of the job a, which comes before the line; the line is there already, so add no other"; got[0].Fix != want {
				t.Errorf("the fix = %q, want %q", got[0].Fix, want)
			}

			e := packageProjectOf(t)
			maps.Copy(e.files, ci)
			e.Seed(string(e.root), e.files)
			e.ask.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets)
			ran := e.run(t, "check")
			if plain == "" {
				if ran.err != nil {
					t.Errorf("with nothing installed and no plain call: %v", ran.err)
				}
				return
			}
			if !errors.Is(ran.err, coreapi.ErrNotReady) || strings.Count(ran.err.Error(), plain+":6") != 1 || strings.Contains(ran.err.Error(), own) {
				t.Errorf("with nothing installed: %v, want %s:6 named once and %s not", ran.err, plain, own)
			}
		})
	}
}
