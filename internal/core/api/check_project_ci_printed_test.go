package coreapi_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestEveryCILineCheckAsksForIsAmongWhatInitPrints: in one project, each
// command check says no CI step runs is a CI line of the wiring init prints,
// which is the one value its text and its JSON are made from.
// Risk: a person learns a CI line from a red check alone.
func TestEveryCILineCheckAsksForIsAmongWhatInitPrints(t *testing.T) {
	t.Parallel()
	const flow = ".github/workflows/ci.yml"
	there := "on: [push]\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: gragas check\n"
	origin := func(host string) string { return "[remote \"origin\"]\n\turl = https://" + host + "/o/r\n" }
	for name, c := range map[string]struct {
		files map[string]string
		part  string
	}{
		"no CI file on GitHub":           {files: map[string]string{".git/config": origin("github.com")}},
		"a CI file without tools' lines": {files: map[string]string{".git/config": origin("github.com"), flow: there}},
		"not on GitHub":                  {files: map[string]string{".git/config": origin("example.org")}},
		"with the part supply":           {files: map[string]string{".git/config": origin("github.com")}, part: "supply"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c.files["a.ts"] = "x\n"
			part := c.part
			if part == "" {
				part = "ts"
			}
			w, l, a := linterPinned(t, part, c.files, false)
			a.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets)
			line := "golangci-lint run ./..."
			servedBy(w.World, l.Root, "lint-a", "1.0.0", "golangci-lint").Facts.Wiring = &plugin.Wiring{RunLine: &line}
			out, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			printed, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), releasedBy(t, w, coreapi.ProjectWiringAsk{
				Root: l.Root, Tools: []string{"golangci-lint"}, Line: func(argv []string) (string, error) { return strings.Join(argv, " "), nil }, Tiers: a.Tiers,
			}))
			if err != nil {
				t.Fatal(err)
			}
			asked := 0
			for _, f := range slices.Concat(ofKind(out, model.GateWiringMissing), ofKind(out, model.GateNotJudged)) {
				_, after, ok := strings.Cut(f.Msg, "no CI step runs ")
				if !ok {
					continue
				}
				quoted, err := strconv.QuotedPrefix(after)
				if err != nil {
					t.Fatalf("%q: %v", f.Msg, err)
				}
				command, err := strconv.Unquote(quoted)
				if err != nil {
					t.Fatal(err)
				}
				asked++
				if !slices.ContainsFunc(printed.Lines, func(l model.WiringLine) bool { return l.Kind == model.WiringCI && l.Text == command }) {
					t.Errorf("golangci-lint: check asks CI for %q, which init prints for CI nowhere", command)
				}
			}
			if asked != 1 {
				t.Errorf("check asked for %d CI lines of the tool: %+v, rows %+v", asked, out.Findings, out.NotChecked)
			}
		})
	}
}
