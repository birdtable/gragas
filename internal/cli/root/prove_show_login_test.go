package root

import (
	"slices"
	"strings"
	"testing"
)

// TestAGridIsShownWithoutTheLoginOfACell: prove --show, on the screen and in
// the document, says a cell of a grid file somebody wrote with each login in it
// hidden, in the binding, its rule and its entry, the tool and the version, with
// a names list and with none. A cell that names a tool at a version is said as
// it stands.
//
// Risk: a password of a file of the rulebook in a build's log.
func TestAGridIsShownWithoutTheLoginOfACell(t *testing.T) {
	t.Parallel()
	const login, hid = "someone:zq12pw@host.example", "(not shown: it may hold a login)"
	for name, c := range map[string]struct {
		put          []string
		screen, json string
	}{
		"in the tool":            {[]string{`"tool":"` + cellTool + `","tool_version"`, `"tool":"` + login + `","tool_version"`}, "go.errors.3", `"tool":"` + hid + `"`},
		"in the version":         {[]string{`"tool_version":"2.1.0"`, `"tool_version":"` + login + `"`}, hid, `"tool_version":"` + hid + `"`},
		"in the binding's rule":  {[]string{cellBinding, login + cellDigest}, hid, `"rule":"` + hid},
		"in the binding's entry": {[]string{cellBinding, "go.errors.3#" + login}, hid, `"binding":"` + hid},
		"with a # in it":         {[]string{cellBinding, "someone:zq12#pw@host.example"}, hid, `"binding":"` + hid},
		"none, a tool at a version": {[]string{`"tool":"` + cellTool + `","tool_version":"2.1.0"`, `"tool":"lint-b@1.2.3","tool_version":"lint-b@1.2.3"`},
			"lint-b@1.2.3", `"tool":"lint-b@1.2.3","tool_version":"lint-b@1.2.3"`},
	} {
		grid := strings.Replace(oneCellGrid, c.put[0], c.put[1], 1)
		if grid == oneCellGrid {
			t.Fatalf("%s: the grid does not hold %s", name, c.put[0])
		}
		for _, mode := range [][]string{nil, {"--json"}} {
			for _, list := range []string{"", "elsewhere\n"} {
				t.Run(strings.Join(append(slices.Clone(mode), name, "list "+strings.TrimSpace(list)), " "), func(t *testing.T) {
					t.Parallel()
					r := provingOver(t, map[string]string{"proof/grid.json": grid}, append([]string{"prove", "--show"}, mode...)...)
					var said string
					if list != "" {
						_, said = saidIn(t, r, list)
					} else {
						r.run()
						said = r.sc.output() + sayOf(r.journalProcess) + r.out.String()
					}
					want := c.screen
					if mode != nil {
						want, said = strings.Join(strings.Fields(c.json), ""), strings.Join(strings.Fields(said), "")
					}
					if strings.Contains(said, "zq1") || !strings.Contains(said, want) {
						t.Errorf("want %s and no part of the password:\n%s", want, said)
					}
				})
			}
		}
	}
}
