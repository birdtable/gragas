package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAnUpgradeSaysTheSettingsOfTheProjectsTools: a rule of the project whose tool
// is set otherwise in the release moved to has its line in the plan, and where both
// releases give that tool to a part the project has none of, the setting is counted.
// Risk: a check is red after the yes over a setting the plan never named.
func TestAnUpgradeSaysTheSettingsOfTheProjectsTools(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		parts map[string][]string
		want  string
	}{
		"a tool of every part":  {nil, "rule std.errors.2: deny of other-lint: option all none to true"},
		"a tool of the project": {map[string][]string{"other-lint": {"std"}}, "rule std.errors.2: deny of other-lint: option all none to true"},
		"a tool of other parts": {map[string][]string{"other-lint": {"web"}}, "1 setting changes of a tool that is for other parts than this project's, and is not listed"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := betweenReleases(t, func(files map[string]string) { alsoBinds(files, "") }, func(files map[string]string) { alsoBinds(files, `, "options": {"all": true}`) })
			u.plant = func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
				w.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
					book, ok := bookIn(data)
					book.ToolParts = c.parts
					return book, ok
				})
			}
			_, plan := movedBy(t, u)
			var got []string
			for _, s := range plan.Sections {
				for _, l := range s.Lines {
					if strings.Contains(l, "other-lint") || strings.Contains(l, "other parts") {
						got = append(got, l)
					}
				}
			}
			if !slices.Equal(got, []string{c.want}) {
				t.Errorf("the plan says %q, want %q alone", got, c.want)
			}
		})
	}
}

// TestAnUpgradeSaysNoLoginOfASetting: a login in the key, the value, an option's
// name or an option's value of an entry is in no line of the plan, held or shown,
// with a names list and with none, and the two lines are the same. Two values that
// differ by their login alone are another value. The changelog's words lose theirs too.
// Risk: a release's setting prints a password on a screen and into the plan's file.
// Planted: each word past the hiding, the hiding laid after the escape, and the held
// lines left as they are.
func TestAnUpgradeSaysNoLoginOfASetting(t *testing.T) {
	t.Parallel()
	const secret, hidden = "zq12pw", "(not shown: it may hold a login)"
	login := func(password string) string { return "https://someone:" + password + "@host.example/r" }
	binds := func(key, value, options string) func(files map[string]string) {
		return func(files map[string]string) {
			alsoBinds(files, `, "options": {`+options+`}`)
			files[format.RulebookFile] = strings.Replace(files[format.RulebookFile], `"key": "deny", "value": true`, `"key": "`+key+`", "value": `+value, 1)
		}
	}
	const rule = "rule std.errors.2: "
	for name, c := range map[string]struct {
		was, now func(files map[string]string)
		log      string
		want     string
	}{
		"the key":                   {was: binds(login(secret), "1", ""), now: binds(login(secret), "2", ""), want: rule + hidden + " of other-lint: value 1 to 2"},
		"a key with an escape":      {was: binds(`\n`+login(secret), "1", ""), now: binds(`\n`+login(secret), "2", ""), want: hidden + " of other-lint: value 1 to 2"},
		"the value":                 {was: binds("deny", `"a"`, ""), now: binds("deny", `"`+login(secret)+`"`, ""), want: rule + "deny of other-lint: value is another"},
		"the value it leaves":       {was: binds("deny", `"`+login(secret)+`"`, ""), now: binds("deny", `"a"`, ""), want: rule + "deny of other-lint: value is another"},
		"a value of another login":  {was: binds("deny", `"`+login("other")+`"`, ""), now: binds("deny", `"`+login(secret)+`"`, ""), want: rule + "deny of other-lint: value is another"},
		"an option's name":          {was: binds("deny", "true", ""), now: binds("deny", "true", `"`+login(secret)+`": 1`), want: rule + "deny of other-lint: option " + hidden + " none to 1"},
		"an option's value":         {was: binds("deny", "true", `"at": "a"`), now: binds("deny", "true", `"at": "`+login(secret)+`"`), want: rule + "deny of other-lint: option at is another"},
		"what a changelog asks for": {was: binds("deny", "true", ""), now: binds("deny", "true", ""), log: "clone " + login(secret) + " now", want: "to do: clone " + hidden + " now"},
	} {
		for list, names := range map[string]string{"no list": "", "a list": "zorbquux\n"} {
			t.Run(name+", "+list, func(t *testing.T) {
				t.Parallel()
				u := betweenReleases(t, c.was, c.now)
				if c.log != "" {
					u.logs = map[string]string{"1.2.0": strings.Replace(logOf("3.0", "1.2.0", "1.0.0"), "run check", c.log, 1)}
				}
				plan, _ := upSaid(t, underList(u, names))
				var held, shown []string
				for _, s := range plan.Sections {
					held, shown = append(held, s.Lines...), append(shown, s.Shown.Lines...)
				}
				if all := strings.Join(held, "\n"); strings.Contains(all, secret) || !strings.Contains(all, c.want) {
					t.Errorf("the plan holds\n%s\nwant %q and no password", all, c.want)
				}
				if !slices.Equal(held, shown) {
					t.Errorf("the plan shows\n%s\nand holds\n%s", strings.Join(shown, "\n"), strings.Join(held, "\n"))
				}
			})
		}
	}
}
