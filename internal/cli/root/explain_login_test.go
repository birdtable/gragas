package root

import (
	"slices"
	"strings"
	"testing"
)

// TestAnExplainedRuleIsSaidWithoutTheLoginOfAFile: explain of a rule, on the
// screen and in the document, hides each login in what the rulebook's files
// give as free text: a binding's key and value, a version of the grid and one
// of the tested set, the links and the reason of a demote, and in the entry
// that was typed, with a names list and with none. A key and a version that
// name a package at its version are said as they stand.
//
// Risk: a password of a file of the rulebook in a build's log.
func TestAnExplainedRuleIsSaidWithoutTheLoginOfAFile(t *testing.T) {
	t.Parallel()
	const login, hid = "someone:zq12pw@host.example", "(not shown: it may hold a login)"
	const rules, book, grid, history = "language/go/rules/errors.yaml", "rulebook.yaml", "proof/grid.json", "history.jsonl"
	base := below(t, "../../host/assets/fixture/base")
	base[grid] = oneCellGrid
	tool := boundTool(t)
	_, third, _ := strings.Cut(base[rules], "  - id: go.errors.3\n")
	_, key, _ := strings.Cut(third, "        key: ")
	key, _, _ = strings.Cut(key, "\n")
	key = "        key: " + key + "\n"
	const demote = `{"command":"gragas rule demote go.errors.2 --reason 'see someone:zq12pw@host.example'","entity":"rule:go.errors.2","format":3,"kind":"demote","number":17,"when":"2026-11-09T09:00:00Z","who":"alex"}` + "\n"
	for name, c := range map[string]struct {
		file, old, put string
		asked          string
		screen, json   string
	}{
		"the key":                  {rules, key, `        key: "` + login + "\"\n", "go.errors.3", "source: " + hid, `"key":"` + hid + `"`},
		"the value":                {rules, "        value: 3.5\n", `        value: "` + login + "\"\n", "go.errors.3", "go.errors.3", `"value":"` + hid + `"`},
		"a value of a mapping":     {rules, "        value: 3.5\n", "        value: {list-mode: \"" + login + "\"}\n", "go.errors.3", "go.errors.3", `"value":"` + hid + `"`},
		"a key of a mapping":       {rules, "        value: 3.5\n", "        value: {\"" + login + "\": lax}\n", "go.errors.3", "go.errors.3", `"value":"` + hid + `"`},
		"a mapping in a list":      {rules, "        value: 3.5\n", "        value: [{list-mode: \"" + login + "\"}]\n", "go.errors.3", "go.errors.3", `"value":"` + hid + `"`},
		"a user as the key":        {rules, "        value: 3.5\n", "        value: {someone: zq12pw@host.example}\n", "go.errors.3", "go.errors.3", `"value":"` + hid + `"`},
		"a mapping with no login":  {rules, "        value: 3.5\n", "        value: {list-mode: lax}\n", "go.errors.3", "go.errors.3", `"value":{"list-mode":"lax"}`},
		"an entry typed":           {rules, "", "", tool + " " + login, "no rule of this rulebook binds " + tool + " " + hid, `"asked":"` + tool + ` ` + hid + `"`},
		"an entry typed of a rule": {rules, key, `        key: "` + login + "\"\n", tool + " " + login, tool + " " + hid + " is bound by 1 rule", `"entry":"` + hid + `"`},
		"a version of a cell":      {grid, `"tool_version":"2.1.0"`, `"tool_version":"` + login + `"`, "go.errors.3", hid, `"tool_version":"` + hid + `"`},
		"a version not tested":     {book, "{name: " + tool + ", version: 2.1.0}", "{name: " + tool + `, version: "` + login + `"}`, "go.errors.3", hid, `"untested":["` + hid + `"]`},
		"the page":                 {book, "https://example.com/fixture-base/", "https://" + login + "/", "go.errors.3", "page " + hid, `"page":"` + hid + `"`},
		"the explorer":             {book, "https://example.org/fixture-base/explorer/", "https://" + login + "/", "go.errors.3", "explorer " + hid, `"explorer":"` + hid + `"`},
		"a demote's reason":        {history, "", demote, "go.errors.2", "demoted to proposed: see " + hid, `"demoted":"see ` + hid + `"`},
		"a package as the key":     {rules, key, "        key: npm:lint-a@1.2.3\n", "go.errors.3", "source: npm:lint-a@1.2.3", `"key":"npm:lint-a@1.2.3"`},
		"a package as a version": {grid, `"tool_version":"2.1.0"`, `"tool_version":"lint-a@1.2.3"`, "go.errors.3",
			"lint-a@1.2.3", `"tool_version":"lint-a@1.2.3"`},
	} {
		text := base[c.file] + c.put
		if c.old != "" {
			text = strings.Replace(base[c.file], c.old, c.put, 1)
		}
		if c.old+c.put != "" && text == base[c.file] {
			t.Fatalf("%s: %s does not hold %q", name, c.file, c.old)
		}
		files := map[string]string{grid: oneCellGrid}
		files[c.file] = text
		for _, mode := range [][]string{nil, {"--json"}} {
			for _, list := range []string{"", "elsewhere\n"} {
				t.Run(strings.Join(append(slices.Clone(mode), name, "list "+strings.TrimSpace(list)), " "), func(t *testing.T) {
					t.Parallel()
					r := provingOver(t, files, append(append([]string{"explain"}, strings.Fields(c.asked)...), mode...)...)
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
