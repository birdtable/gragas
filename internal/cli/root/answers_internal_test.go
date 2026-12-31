package root

import (
	"context"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestABuildThatCannotBeToldKeepsNoAnswer: what names a build for kept answers
// is all the toolchain wrote into it, and a build that says it was changed, or
// does not say what it was made from, has no name.
func TestABuildThatCannotBeToldKeepsNoAnswer(t *testing.T) {
	t.Parallel()
	info := func(version string, settings ...string) *debug.BuildInfo {
		b := &debug.BuildInfo{GoVersion: "go1.27.5", Main: debug.Module{Path: "example.com/m", Version: version},
			Deps: []*debug.Module{{Path: "example.com/runtime", Version: "v1.0.0"}}}
		for _, s := range settings {
			key, value, _ := strings.Cut(s, "=")
			b.Settings = append(b.Settings, debug.BuildSetting{Key: key, Value: value})
		}
		return b
	}
	for name, b := range map[string]*debug.BuildInfo{
		"changed":                 info("v1.0.0", "vcs.revision=abc", "vcs.modified=true"),
		"dirty":                   info("v1.0.1-0.20261230000000-abcdefabcdef+dirty", "vcs.revision=abc"),
		"says nothing":            info("(devel)"),
		"no version, no revision": info(""),
	} {
		if got := answersBuild(b); got != "" {
			t.Errorf("%s: the build is named %q", name, got)
		}
	}
	released, built := answersBuild(info("v1.0.0")), answersBuild(info("(devel)", "vcs.revision=abc", "vcs.modified=false"))
	other := info("v1.0.0")
	other.Deps[0].Version = "v1.0.1"
	if released == "" || built == "" || released == built || answersBuild(other) == released {
		t.Errorf("a release is named %q, a build of a commit %q, the release over another runtime %q", released, built, answersBuild(other))
	}
}

// keeperSpy counts the times a plugin it opened was given a place to keep its
// answers.
type keeperSpy struct {
	port.Plugins
	keeping *int
}

func (s keeperSpy) Open(ctx context.Context, root string, ref model.PluginRef) (port.Plugin, error) {
	return s.spy(s.Plugins.Open(ctx, root, ref))
}

func (s keeperSpy) spy(p port.Plugin, err error) (port.Plugin, error) {
	if err != nil {
		return nil, err
	}
	return spied{p, s.keeping}, nil
}

var _ port.Keeper = spied{}

type spied struct {
	port.Plugin
	keeping *int
}

func (p spied) Keeping(port.Answers) port.Keeper {
	*p.keeping++
	return p
}

// TestOnlyACheckThatIsNoCIRunKeepsAnswers: the plugins check opens are given
// a place to keep their answers. Those of check --ci, of a run the CI variable
// names, of an unreleased
// rulebook and of every other command are given none, so they read nothing kept
// and write nothing.
func TestOnlyACheckThatIsNoCIRunKeepsAnswers(t *testing.T) {
	t.Parallel()
	j := withHarnessOver(t, harnessManifest, helperFiles(), nil)
	j.p.BuildInfo = &debug.BuildInfo{Main: debug.Module{Version: "v1.0.0"}}
	ref := model.PluginRef{Name: "helper", Version: "1.0.0"}
	root := string(j.root)
	j.sc.out.PluginsOf().Install(root, ref, porttest.NewStandinPlugin())
	var keeping int
	j.p.World.Plugins = keeperSpy{j.p.World.Plugins, &keeping}
	k := kitSession{&session{p: j.p}}
	held := func(name string, want bool, ask func() coreapi.ProjectAsk) {
		t.Helper()
		keeping = 0
		a := ask()
		if _, err := a.Plugins.Plugins.Open(t.Context(), root, ref); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if (keeping > 0) != want || (a.Answers != nil) != want {
			t.Errorf("%s: a place to keep answers given %d times, the check holds %v", name, keeping, a.Answers)
		}
	}
	check := func(run kit.CheckRun) func() coreapi.ProjectAsk {
		return func() coreapi.ProjectAsk { return k.checkAsk(root, run) }
	}
	held("check", true, check(kit.CheckRun{}))
	held("check --ci", false, check(kit.CheckRun{CI: true}))
	held("another command", false, func() coreapi.ProjectAsk { return k.projectAsk(root) })
	k.s.tried = "/tried"
	held("check of an unreleased rulebook", false, check(kit.CheckRun{}))
	k.s.tried = ""
	k.s.p.Config.CI = true
	held("check where CI is set", false, check(kit.CheckRun{}))
}
