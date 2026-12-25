package coreapi

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// Planted failure: an upgrade names no line for a package that moved, names one
// where nothing moved, leaves out a package added or gone, or says nothing
// where the held release cannot be read.
func TestAnUpgradeNamesTheInstallLineOfWhatMoved(t *testing.T) {
	t.Parallel()
	line := func(argv []string) (string, error) { return strings.Join(argv, " "), nil }
	side := func(words ...string) installSide {
		ask := ProjectWiringAsk{Line: line, Released: map[string]modelplugin.Tool{}}
		s := installSide{ask: ask}
		if len(words) > 0 {
			s.ask.Released["lint"] = modelplugin.Tool{Wiring: &modelplugin.Wiring{Install: words}}
			s.tools = []string{"lint"}
		}
		return s
	}
	npm := func(packages ...string) installSide {
		return side(append([]string{"npm", "install", "--save-dev"}, packages...)...)
	}
	unused := func(s installSide) installSide {
		s.tools = nil
		return s
	}
	two := func(first, second []string) installSide {
		s := side(append([]string{"npm", "install"}, first...)...)
		s.ask.Released["types"] = modelplugin.Tool{Wiring: &modelplugin.Wiring{Install: append([]string{"npm", "install"}, second...)}}
		s.tools = []string{"lint", "types"}
		return s
	}
	unread := npm("a@1.0.0")
	unread.ask.Released = nil
	for name, c := range map[string]struct {
		was, is installSide
		manager packageManager
		want    []string
	}{
		"one version moved": {npm("a@1.0.0", "b@1.0.0"), npm("a@1.1.0", "b@1.0.0"), packageManager{}, []string{
			"npm install --save-dev a@1.1.0 b@1.0.0", "changed: a 1.0.0 to 1.1.0",
		}},
		"one package added": {npm("a@1.0.0"), npm("a@1.0.0", "@s/b@2.0.0"), packageManager{}, []string{
			"npm install --save-dev a@1.0.0 @s/b@2.0.0", "added: @s/b 2.0.0",
		}},
		"one gone":        {npm("a@1.0.0", "b@1.0.0"), npm("a@1.0.0"), packageManager{}, []string{"npm install --save-dev a@1.0.0", "gone: b 1.0.0"}},
		"a tool gone":     {npm("a@1.0.0"), side(), packageManager{}, []string{"gone: a 1.0.0"}},
		"nothing changed": {npm("a@1.0.0"), npm("a@1.0.0"), packageManager{}, nil},
		"a tool only the new rules use": {unused(npm("a@1.0.0")), npm("a@1.0.0"), packageManager{}, []string{
			"npm install --save-dev a@1.0.0", "added: a 1.0.0",
		}},
		"a tool the new rules leave": {npm("a@1.0.0"), unused(npm("a@1.0.0")), packageManager{}, []string{"gone: a 1.0.0"}},
		"a package another tool still has": {
			two([]string{"a@1.0.0", "t@6.0.0"}, []string{"b@1.0.0"}),
			two([]string{"a@1.0.0"}, []string{"b@1.0.0", "t@6.0.0"}),
			packageManager{},
			[]string{"npm install a@1.0.0", "npm install b@1.0.0 t@6.0.0", "added: t 6.0.0"},
		},
		"the held release unread": {unread, npm("a@1.1.0"), packageManager{}, []string{
			"npm install --save-dev a@1.1.0", "what changed since release  is not known: its plugins' manifests could not be read",
		}},
	} {
		got, err := installMoves(c.was, c.is, c.manager)
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, %v; want %q", name, got, err, c.want)
		}
	}
}

// Planted failure: a flag that changed is not said, so the packages named under
// the line read as the whole difference.
func TestAnUpgradeSaysAChangedWordThatIsNoPackage(t *testing.T) {
	t.Parallel()
	const said = "the line's other words changed: compare it with the one you ran before"
	line := func(argv []string) (string, error) { return strings.Join(argv, " "), nil }
	side := func(words ...string) installSide {
		w := &modelplugin.Wiring{Install: words}
		ask := ProjectWiringAsk{Line: line, Released: map[string]modelplugin.Tool{"lint": {Wiring: w}}}
		return installSide{ask: ask, tools: []string{"lint"}}
	}
	for name, c := range map[string]struct {
		was, is installSide
		want    []string
	}{
		"a flag alone": {
			side("npm", "install", "--ignore-scripts", "a@1.0.0"),
			side("npm", "install", "--registry=https://r.example.test", "a@1.0.0"),
			[]string{"npm install --registry=https://r.example.test a@1.0.0", said},
		},
		"a flag beside a package": {
			side("npm", "install", "--ignore-scripts", "a@1.0.0"),
			side("npm", "install", "--registry=https://r.example.test", "a@1.1.0"),
			[]string{"npm install --registry=https://r.example.test a@1.1.0", "changed: a 1.0.0 to 1.1.0", said},
		},
		"a flag that is gone": {
			side("npm", "install", "--ignore-scripts", "a@1.0.0"),
			side("npm", "install", "a@1.0.0"),
			[]string{"npm install a@1.0.0", said},
		},
		"a package alone": {
			side("npm", "install", "--ignore-scripts", "a@1.0.0"),
			side("npm", "install", "--ignore-scripts", "a@1.1.0"),
			[]string{"npm install --ignore-scripts a@1.1.0", "changed: a 1.0.0 to 1.1.0"},
		},
	} {
		got, err := installMoves(c.was, c.is, packageManager{})
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, %v; want %q", name, got, err, c.want)
		}
	}
}

// Planted failure: a package is said to be gone while a line of the target that
// names a package with no version may hold it, or a tool that left with such a
// line, or with manifests that could not be read, is not said at all.
func TestAPackageIsGoneOnlyWhereEveryLineIsKnown(t *testing.T) {
	t.Parallel()
	line := func(argv []string) (string, error) { return strings.Join(argv, " "), nil }
	side := func(packages map[string][]string) installSide {
		s := installSide{ask: ProjectWiringAsk{Line: line, Version: "1.0.0", Released: map[string]modelplugin.Tool{}}}
		for _, tool := range slices.Sorted(maps.Keys(packages)) {
			w := &modelplugin.Wiring{Install: append([]string{"npm", "install"}, packages[tool]...)}
			s.ask.Released[tool] = modelplugin.Tool{Wiring: w}
			s.tools = append(s.tools, tool)
		}
		return s
	}
	unread := side(map[string][]string{"lint": {"a@1.0.0"}})
	unread.ask.Released = nil
	for name, c := range map[string]struct {
		was, is installSide
		want    []string
	}{
		"moved to a line with no version": {
			side(map[string][]string{"lint": {"a@1.0.0", "t@6.0.0"}, "types": {"t"}}),
			side(map[string][]string{"lint": {"a@1.0.0"}, "types": {"t"}}),
			[]string{"npm install a@1.0.0", "not known whether gone: t 6.0.0, since a line of the new release names a package with no version"},
		},
		"a tool gone that named no version": {
			side(map[string][]string{"lint": {"a"}}), side(nil),
			[]string{"what changed of the packages of lint is not known: a line of it names one with no version"},
		},
		"a tool gone whose manifests are unread": {
			unread, side(nil),
			[]string{"what changed since release 1.0.0 is not known: its plugins' manifests could not be read"},
		},
	} {
		got, err := installMoves(c.was, c.is, packageManager{})
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, %v; want %q", name, got, err, c.want)
		}
	}
}

// Planted failure: a line of the held release that cannot be made stops the
// upgrade away from it, or the plan does not say what it could not compare.
func TestAHeldReleasesLineThatCannotBeMadeIsNotKnown(t *testing.T) {
	t.Parallel()
	line := func(argv []string) (string, error) { return strings.Join(argv, " "), nil }
	side := func(pkg string) installSide {
		w := &modelplugin.Wiring{Install: []string{"npm", "install", pkg}}
		ask := ProjectWiringAsk{Line: line, Version: "1.0.0", Released: map[string]modelplugin.Tool{"lint": {Wiring: w}}}
		return installSide{ask: ask, tools: []string{"lint"}}
	}
	unfilled := side("{nothing}")
	unsaid := side("a@1.0.0")
	unsaid.ask.Line = func([]string) (string, error) { return "", errors.New("no line") }
	for name, was := range map[string]installSide{"a word that cannot be filled": unfilled, "a line that cannot be said": unsaid} {
		got, err := installMoves(was, side("a@1.1.0"), packageManager{})
		want := []string{"npm install a@1.1.0", "what changed of the packages of lint is not known: the install line of release 1.0.0 could not be made"}
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: %q, %v; want %q", name, got, err, want)
		}
	}
}

// Planted failure: a manager that gets no line is given npm's, or the plan says
// less than init does of it.
func TestAnUpgradeSaysAManagersLineAsInitDoes(t *testing.T) {
	t.Parallel()
	words := []string{"npm", "install", "--legacy-peer-deps", "a@1.1.0"}
	m := packageManager{Name: "pnpm"}
	line := func(argv []string) (string, error) { return strings.Join(argv, " "), nil }
	ask := ProjectWiringAsk{Line: line, Released: map[string]modelplugin.Tool{"lint": {Wiring: &modelplugin.Wiring{Install: words}}}}
	want, err := installText("lint", words, ask, m)
	if err != nil {
		t.Fatal(err)
	}
	was := installSide{ask: ProjectWiringAsk{Released: map[string]modelplugin.Tool{}}}
	got, err := installMoves(was, installSide{ask: ask, tools: []string{"lint"}}, m)
	if err != nil || !slices.Equal(got, []string{want, "added: a 1.1.0"}) {
		t.Errorf("got %q, %v; want %q and the package added", got, err, want)
	}
}

// Planted failure: what is said of a line stands behind its command, so that a
// person who copies the line runs the words too.
func TestAnUpgradesCommandStandsAloneOnItsLine(t *testing.T) {
	t.Parallel()
	line := func(argv []string) (string, error) { return strings.Join(argv, " "), nil }
	words := []string{"npm", "install", "--save-dev", "--legacy-peer-deps", "a@1.1.0"}
	ask := ProjectWiringAsk{Line: line, Released: map[string]modelplugin.Tool{"lint": {Wiring: &modelplugin.Wiring{Install: words}}}}
	was := installSide{ask: ProjectWiringAsk{Released: map[string]modelplugin.Tool{}}}
	got, err := installMoves(was, installSide{ask: ask, tools: []string{"lint"}}, packageManager{})
	if err != nil {
		t.Fatal(err)
	}
	commands := 0
	for _, l := range got {
		if strings.Contains(l, "a@1.1.0") {
			commands++
			if !strings.HasSuffix(l, "a@1.1.0") {
				t.Errorf("words stand behind the command: %q", l)
			}
		}
	}
	if commands == 0 || !slices.Contains(got, peersWaived) {
		t.Errorf("no command, or what it needs is not a line of its own: %q", got)
	}
}

// Planted failure: a line whose install raises the project's go line does not
// say so under its command, or one that raises nothing says it.
func TestAnUpgradeSaysALineRaisesTheGoLine(t *testing.T) {
	t.Parallel()
	line := func(argv []string) (string, error) { return strings.Join(argv, " "), nil }
	for name, raises := range map[string][]modelplugin.InstallRaise{"raises": {modelplugin.InstallRaiseGo}, "does not": nil} {
		w := &modelplugin.Wiring{Install: []string{"go", "get", "-tool", "example.test/lint@v1.1.0"}, InstallRaises: raises}
		ask := ProjectWiringAsk{Line: line, Released: map[string]modelplugin.Tool{"lint": {Wiring: w}}}
		was := installSide{ask: ProjectWiringAsk{Released: map[string]modelplugin.Tool{}}}
		got, err := installMoves(was, installSide{ask: ask, tools: []string{"lint"}}, packageManager{})
		said := slices.Contains(got, "It also raises the go line of your project")
		if err != nil || said != (raises != nil) {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
}

// Planted failure: a person runs the printed lines, the yes reads the project
// again, and the plan reads another way: npm's lock file is there then, or the
// module file a step made.
func TestAnUpgradesLinesReadTheSameAfterTheyAreRun(t *testing.T) {
	t.Parallel()
	line := func(argv []string) (string, error) { return strings.Join(argv, " "), nil }
	for name, words := range map[string][]string{
		"npm": {"npm", "install", "--save-dev", "a@1.1.0"},
		"go":  {"go", "get", "-modfile=tools/lint/go.mod", "-tool", "example.test/lint@v1.1.0"},
	} {
		ask := ProjectWiringAsk{Line: line, Released: map[string]modelplugin.Tool{"lint": {Wiring: &modelplugin.Wiring{Install: words}}}}
		was := installSide{ask: ProjectWiringAsk{Released: map[string]modelplugin.Tool{}}}
		is := installSide{ask: ask, tools: []string{"lint"}}
		before, err := installMoves(was, is, packageManager{})
		if err != nil {
			t.Fatal(err)
		}
		after, err := installMoves(was, is, packageManager{Name: "npm"})
		if err != nil || !slices.Equal(before, after) {
			t.Errorf("%s: %q before and %q after, %v", name, before, after, err)
		}
	}
}
