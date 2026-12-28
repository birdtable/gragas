package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAPNPMInstallLineSaysHowToDecideOnAScript. Risk: a printed line ends red
// and nothing says why, or gragas lets a package's script run unasked.
func TestAPNPMInstallLineSaysHowToDecideOnAScript(t *testing.T) {
	t.Parallel()
	m := plugin.Tool{Tool: "alpha", Wiring: &plugin.Wiring{Install: []string{"npm", "install", "--save-dev", "alpha@1.0.0"}}}
	for lock, says := range map[string]bool{"pnpm-lock.yaml": true, "package-lock.json": false, "yarn.lock": false} {
		w := porttest.NewWorld(t)
		got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), coreapi.ProjectWiringAsk{
			Root: w.Seed("proj", map[string]string{lock: ""}), Tools: []string{"alpha"},
			Released: map[string]plugin.Tool{"alpha": m}, Line: markedLine,
		})
		if err != nil {
			t.Fatal(err)
		}
		installs := 0
		for _, l := range got.Lines {
			if l.Kind != model.WiringInstall {
				continue
			}
			installs++
			if strings.Contains(l.Where, "pnpm approve-builds '!<package>'") != says {
				t.Errorf("%s: the place says %q", lock, l.Where)
			}
			if strings.Contains(l.Text, "approve-builds") || strings.Contains(l.Text+l.Where, "--allow-build") {
				t.Errorf("%s: the line decides for the person: %q, %q", lock, l.Text, l.Where)
			}
		}
		if installs != 1 {
			t.Errorf("%s: %d install lines", lock, installs)
		}
	}
}
