package coreapi_test

import (
	"cmp"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	ownAt   = ".gragas/presets/standin/project.json"
	ownText = "{\"mine\": 1}\n"
	// joined is what the stand-in plugin merges ownText into placedText as.
	joined = placedText + ownText
	// approveWords and mendWords begin the ways on of init and upgrade over
	// the plugins of a release: to approve them, and to have one mended.
	approveWords = "approve them with gragas plugin approve and --from"
	mendWords    = "ask the maintainers of the rulebook to mend the plugins"
)

// mergesOwn is the change of the release's manifest that says its plugin
// merges project.json into the file it places.
func mergesOwn() []string {
	return []string{`"provides": ["entries"]`, `"provides": ["entries", "build"], "build": {"names": ["standin.conf"], "inputs": ["standin.conf"], "mark": false, "own": "project.json"}`}
}

// joins installs in root the plugin of the tool standin that builds as
// mergesOwn says: it answers the release's file with the project's after it.
func joins(w *porttest.World, root model.Root) *porttest.StandinPlugin {
	return joinsAs(w, root, "standin")
}

// joinsAs is joins for the plugin of tool.
func joinsAs(w *porttest.World, root model.Root, tool string) *porttest.StandinPlugin {
	p := servedBy(w, root, tool, "1.0.0", tool)
	own := "project.json"
	p.Facts.Build = &plugin.ManifestBuild{Names: []string{"standin.conf"}, Inputs: []string{"standin.conf"}, Own: &own}
	p.Facts.Provides = append(p.Facts.Provides, plugin.OpBuild)
	p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
		return builtConf(releaseAndOwn(in)), nil
	}
	return p
}

// releaseAndOwn is the release's file a build is handed, the project's own after it.
func releaseAndOwn(in plugin.BuildRequest) string {
	text := *in.Inputs[0].Data.Text
	for _, f := range in.Own {
		text += *f.Data.Text
	}
	return text
}

// builtConf answers a build with the one file standin.conf.
func builtConf(text string) plugin.BuildResponse {
	return plugin.BuildResponse{Files: []plugin.BuiltFile{{Path: "standin.conf", Text: text, Role: plugin.RoleBuilt}}}
}

// shippedIn is the files of each plugin the release tree ships, by the path in
// its folder.
func shippedIn(tree map[string]string) map[model.PluginRef][]model.File {
	out := map[model.PluginRef][]model.File{}
	for _, at := range slices.Sorted(maps.Keys(tree)) {
		if parts := strings.SplitN(at, "/", 4); len(parts) == 4 && parts[0] == "plugins" {
			ref := model.PluginRef{Name: parts[1], Version: parts[2]}
			out[ref] = append(out[ref], model.File{Path: parts[3], Data: []byte(tree[at])})
		}
	}
	return out
}

// approvesShipped approves on this machine each plugin the release tree ships.
func approvesShipped(w *porttest.World, tree map[string]string) {
	for ref, files := range shippedIn(tree) {
		w.SeedApproval(model.Approval{Digest: pluginbundle.BundleOf(files).Read, Ref: ref.Name + "@" + ref.Version})
	}
}

// placed is one run of a command that places files, as the tests of a
// project's own settings read it.
type placed struct {
	w      *porttest.World
	root   model.Root
	plan   model.Plan
	word   model.Word
	why    string
	hint   string
	plugin *porttest.StandinPlugin
	open   []coreapi.OpenLine // the lines the change asks about
	notes  []string           // the steps init names
}

// ended fills in the word a change that was made ended on.
func (r *placed) ended(out coreapi.Outcome) {
	r.plan, r.word = out.Plan, out.Word
	if out.Refusal != nil {
		r.why, r.hint = out.Refusal.Observed(), out.Refusal.Hint()
	}
}

// placers are the three commands that place the release's files, each run over
// a project that holds files, with the plugin install puts in it, nil for
// none.
func placers() map[string]func(t *testing.T, files map[string]string, install func(*porttest.World, model.Root) *porttest.StandinPlugin) placed {
	return placersUnder("", "")
}

// placersKeeping is placers where keep answers for the lines a change asks
// about before it is applied.
func placersKeeping(keep func(*coreapi.Change)) map[string]func(t *testing.T, files map[string]string, install func(*porttest.World, model.Root) *porttest.StandinPlugin) placed {
	return placersWith("", "", nil, keep)
}

// placersUnder is placers with the names list at names, which holds list; ""
// is a run with none.
func placersUnder(names, list string) map[string]func(t *testing.T, files map[string]string, install func(*porttest.World, model.Root) *porttest.StandinPlugin) placed {
	return placersWith(names, list, nil, func(*coreapi.Change) {})
}

// placersShipping is placers over releases that ships has changed.
func placersShipping(ships func(*testing.T, map[string]string)) map[string]func(t *testing.T, files map[string]string, install func(*porttest.World, model.Root) *porttest.StandinPlugin) placed {
	return placersWith("", "", ships, func(*coreapi.Change) {})
}

func placersWith(names, list string, ships func(*testing.T, map[string]string), keep func(*coreapi.Change), also ...func(*coreapi.ProjectAsk)) map[string]func(t *testing.T, files map[string]string, install func(*porttest.World, model.Root) *porttest.StandinPlugin) placed {
	under := func(a *coreapi.ProjectAsk) {
		a.NamesFile = names
		for _, ask := range also {
			ask(a)
		}
	}
	listed := func(w *porttest.World) {
		if names != "" {
			w.SeedOutside(names, list)
		}
	}
	type installer = func(*porttest.World, model.Root) *porttest.StandinPlugin
	return map[string]func(*testing.T, map[string]string, installer) placed{
		"init": func(t *testing.T, files map[string]string, install installer) placed {
			t.Helper()
			tree := placingRelease(t)
			shipsPlugin(t, tree, "standin", places, mergesOwn()...)
			if ships != nil {
				ships(t, tree)
			}
			w, _, f := projectInitWorldOf(t, tree, "")
			listed(w)
			f.NamesFile = names
			r := placed{w: w, root: w.Seed("own", files)}
			if install != nil {
				r.plugin = install(w, r.root)
				// a release that was changed has its own stand-in for other
				if ships == nil {
					servedBy(w, r.root, "other", "1.0.0", "other")
				}
				approvesShipped(w, tree)
			}
			ch := newProjectInit(t, w, r.root, f, true)
			r.open = asksAfterThePlan(t, ch)
			keep(ch)
			r.ended(ch.Apply(t.Context(), ""))
			r.notes = ch.Notes()
			return r
		},
		"preset": func(t *testing.T, files map[string]string, install installer) placed {
			t.Helper()
			u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}, spoil: mergesOwn(), ask: under, bare: install == nil}
			u.files = map[string]string{upLock: presetHolds(t, u, "")}
			maps.Copy(u.files, files)
			var r placed
			u.plant = func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) { listed(w) }
			w, root, _, change := presetIn(t, u)
			r.w, r.root = w, root
			// after presetIn, which joins a stand-in of its own
			if install != nil {
				r.plugin = install(w, root)
			}
			ch, err := change()
			if err != nil {
				r.stopped(t, err)
				return r
			}
			r.open = asksAfterThePlan(t, ch)
			keep(ch)
			r.ended(ch.Apply(t.Context(), ""))
			return r
		},
		"upgrade": func(t *testing.T, files map[string]string, install installer) placed {
			t.Helper()
			u := upProject{lists: []string{"1.0.0", "1.1.0"}, pin: "1.0.0", lock: "1.0.0", places: map[string]string{"1.1.0": placedText}, spoil: mergesOwn(), files: files, ask: under}
			if ships != nil {
				u.ships = func(release map[string]string) { ships(t, release) }
			}
			var r placed
			u.plant = func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
				listed(w)
				if install != nil {
					r.plugin = install(w, rootOf(t, w))
					approvesShipped(w, u.release(t, "1.1.0"))
				}
			}
			w := upWorld(t, u)
			r.w, r.root = w, rootOf(t, w)
			ch, refusal, err := upgradeIn(t, w, u)
			switch {
			case err != nil:
				next, byPlugin := coreapi.PluginNext(err)
				if !byPlugin {
					t.Fatal(err)
				}
				r.word, r.why, r.hint = model.NotReady, err.Error(), next
			case refusal != nil:
				r.word, r.why, r.hint = refusal.Word(), refusal.Observed(), refusal.Hint()
			default:
				r.open = asksAfterThePlan(t, ch)
				keep(ch)
				r.ended(ch.Apply(t.Context(), ""))
			}
			return r
		},
	}
}

// asksAfterThePlan is the lines ch asks about, read as the command reads them:
// after the plan is made, for a change that has none yet leaves no line open.
func asksAfterThePlan(t *testing.T, ch *coreapi.Change) []coreapi.OpenLine {
	t.Helper()
	ch.Preview(t.Context())
	return ch.OpenLines()
}

// rootOf is the project's folder upProject.world seeds.
func rootOf(t *testing.T, w *porttest.World) model.Root {
	t.Helper()
	root, err := w.Ports().Tree.Open(upRepo)
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// stopped is a preset that ended before there was a change.
func (r *placed) stopped(t *testing.T, err error) {
	t.Helper()
	stop, ok := errors.AsType[*model.PresetStop](err)
	if !ok {
		t.Fatalf("preset ends on %T: %v, want a stop in its own words", err, err)
	}
	r.word, r.why, r.hint = stop.Word, stop.Why, stop.Next
}

// allLines is every line of the plan's sections.
func allLines(p model.Plan) string {
	var out []string
	for _, s := range p.Sections {
		out = append(out, s.Lines...)
	}
	return strings.Join(out, "\n")
}

// TestAProjectsOwnSettingsAreMergedIntoTheFilePlaced: over a project that keeps
// project.json, init, preset and upgrade write what its plugin merged and hold
// that digest in the lock, and each names the project's file, says what the
// plugin said of it with its control characters escaped, holds the file as an
// input at its digest, leaves it as it is, and closes the plugin.
// Risk: settings a team wrote that its tool never reads, or a file changed
// between the plan and the write.
func TestAProjectsOwnSettingsAreMergedIntoTheFilePlaced(t *testing.T) {
	t.Parallel()
	noting := func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		p := joins(w, root)
		build := p.OnBuild
		p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
			out, err := build(in)
			out.NotDone = []plugin.NotDone{{Rule: "go.r1", What: "turn-on", Why: "mine is weaker\x1b[2J"}}
			return out, err
		}
		return p
	}
	for command, run := range placers() {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			r := run(t, map[string]string{ownAt: ownText}, noting)
			if r.word != model.Done {
				t.Fatalf("ends %q: %s", r.word, r.why)
			}
			says := allLines(r.plan)
			for _, want := range []string{placedAt + ": placed, for standin, with " + ownAt + " merged in", `standin can't do turn-on of go.r1: mine is weaker\x1b[2J`} {
				if !strings.Contains(says, want) {
					t.Errorf("the plan does not say %q:\n%s", want, says)
				}
			}
			if !slices.Contains(r.plan.Inputs, model.Input{Path: ownAt, Digest: model.Digest(digest.Prefixed([]byte(ownText)))}) {
				t.Errorf("the plan's inputs are %+v, want %s at its digest", r.plan.Inputs, ownAt)
			}
			if got, _ := r.w.File(r.root, ownAt); got != ownText {
				t.Errorf("%s holds %q, want it as the project wrote it", ownAt, got)
			}
			if opened, closed := r.plugin.Opened(); opened == 0 || opened != closed {
				t.Errorf("the plugin was opened %d times and closed %d", opened, closed)
			}
			if got, _ := r.w.File(r.root, placedAt); got != joined {
				t.Errorf("%s holds %q, want %q", placedAt, got, joined)
			}
			if held := lockTools(t, r.w, r.root); len(held) != 1 || held[placedAt] != digest.Prefixed([]byte(joined)) {
				t.Errorf("the lock holds %v, want %s alone at the merged file's digest", held, placedAt)
			}
		})
	}
}

// TestAProjectWithNoSettingsOfItsOwnStillBuildsItsToolsFile: with no
// project.json the tool's plugin builds the placed file, so it is opened and
// closed, and the plan holds the absent file as an input, so one written
// before the yes refuses the write. A plugin not approved is named with its
// line, is not opened, and nothing is written. Risk: an approval skipped
// because the file is new, or a project.json written meanwhile and left out in
// silence.
func TestAProjectWithNoSettingsOfItsOwnStillBuildsItsToolsFile(t *testing.T) {
	t.Parallel()
	unapproved := func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		p := joins(w, root)
		p.OpenErr = port.ErrNotApproved
		return p
	}
	for command, run := range placers() {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			r := run(t, map[string]string{}, joins)
			if r.word != model.Done {
				t.Fatalf("ends %q: %s", r.word, r.why)
			}
			if opened, closed := r.plugin.Opened(); opened == 0 || opened != closed {
				t.Errorf("the plugin was opened %d and closed %d times", opened, closed)
			}
			if says := allLines(r.plan); !strings.Contains(says, placedAt+": placed, for standin") || strings.Contains(says, "merged in") {
				t.Errorf("the plan says:\n%s", says)
			}
			if !slices.Contains(r.plan.Inputs, model.Input{Path: ownAt}) {
				t.Errorf("the plan's inputs are %+v, want %s as absent", r.plan.Inputs, ownAt)
			}
			if got, _ := r.w.File(r.root, placedAt); got != placedText {
				t.Errorf("%s holds %q, want the release's bytes", placedAt, got)
			}

			r = run(t, map[string]string{}, unapproved)
			hint := "gragas plugin approve standin@1.0.0"
			if command == "init" {
				hint = approveWords
			}
			if r.word != model.NotReady || !strings.HasPrefix(r.hint, hint) || !strings.Contains(r.why, "standin 1.0.0") {
				t.Fatalf("unapproved ends %q (%s), then %q; want then %q", r.word, r.why, r.hint, hint)
			}
			if opened, _ := r.plugin.Opened(); opened != 0 {
				t.Errorf("the unapproved plugin was opened %d times", opened)
			}
			if got, there := r.w.File(r.root, placedAt); there {
				t.Errorf("%s was written: %q", placedAt, got)
			}
		})
	}
}

// TestAProjectsOwnSettingsThatCannotBeMergedStopTheRun: with no plugin of the
// tool, one not approved, one that refuses a setting, and a project.json that
// is no plain file, each command ends on its word, names the project's file or the plugin,
// says what to do, writes nothing and leaves no plugin open. A preset asks for
// the project's own plugins, init and upgrade for the release's. Risk: the
// release's file placed without the team's settings and without a word, or a
// rule of the rulebook lost to them.
func TestAProjectsOwnSettingsThatCannotBeMergedStopTheRun(t *testing.T) {
	t.Parallel()
	own := map[string]string{ownAt: ownText}
	with := func(change func(p *porttest.StandinPlugin)) func(*porttest.World, model.Root) *porttest.StandinPlugin {
		return func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			p := joins(w, root)
			change(p)
			return p
		}
	}
	refuses := func(p *porttest.StandinPlugin) {
		p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) {
			return plugin.BuildResponse{}, &plugin.CallError{Code: plugin.CodeRefused, Message: "it turns errcheck off"}
		}
	}
	for name, c := range map[string]struct {
		files   map[string]string
		install func(*porttest.World, model.Root) *porttest.StandinPlugin
		word    model.Word
		why     []string
		hint    string
		// release is the hint of init and upgrade, "" where it is the same,
		// and lacks what they say where that is another thing too.
		release string
		lacks   []string
	}{
		"no plugin of the tool": {own, nil, model.NotReady, []string{"no plugin is installed for standin"}, "gragas upgrade",
			approveWords, []string{"not approved on this machine"}},
		"a plugin not approved": {own, with(func(p *porttest.StandinPlugin) { p.OpenErr = port.ErrNotApproved }), model.NotReady,
			[]string{"standin 1.0.0"}, "gragas plugin approve standin@1.0.0", approveWords, nil},
		"a setting that would lose a rule": {own, with(refuses), model.Refused,
			[]string{ownAt, "it turns errcheck off"}, "mend " + ownAt, "", nil},
		"a folder in its place": {map[string]string{ownAt + "/mine": "mine\n"}, joins, model.Refused, []string{ownAt, "is a folder"}, "mend " + ownAt, "", nil},
	} {
		for command, run := range placers() {
			t.Run(name+", "+command, func(t *testing.T) {
				t.Parallel()
				hint, why := c.hint, c.why
				// an upgrade reads the installed builds through the pinned
				// release's plugins first, and ends on those
				if command != "preset" && (command != "upgrade" || name != "a plugin not approved") {
					hint = cmp.Or(c.release, hint)
					if c.lacks != nil {
						why = c.lacks
					}
				}
				r := run(t, c.files, c.install)
				if r.word != c.word || !strings.HasPrefix(r.hint, hint) {
					t.Fatalf("ends %q (%s), then %q; want %q, then %q", r.word, r.why, r.hint, c.word, hint)
				}
				for _, want := range why {
					if !strings.Contains(r.why, want) {
						t.Errorf("it says %q, want %q in it", r.why, want)
					}
				}
				if _, there := r.w.File(r.root, placedAt); there {
					t.Errorf("%s was written", placedAt)
				}
				if r.plugin == nil {
					return
				}
				if opened, closed := r.plugin.Opened(); opened != closed {
					t.Errorf("the plugin was opened %d times and closed %d", opened, closed)
				}
			})
		}
	}
}

// TestAProjectsOwnSettingsThatAreNoPlainFileAreNotRead: a project.json that is
// a link, has a second name, or is over the bound is refused by name and no
// plugin sees it. Risk: a file from outside the project read into its tool's
// settings, or one that takes the memory of the run.
func TestAProjectsOwnSettingsThatAreNoPlainFileAreNotRead(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		plant func(w *porttest.World, root model.Root)
		why   string
	}{
		"a link":        {func(w *porttest.World, root model.Root) { w.Link(root, ownAt, "../../../mine.json") }, "is a link"},
		"a second name": {func(w *porttest.World, root model.Root) { w.Name(root, ownAt, "mine.json") }, "has a second name"},
		"over the bound": {func(w *porttest.World, root model.Root) {
			if err := w.Ports().Writer.Replace(root, ownAt, make([]byte, project.MaxToolFile+1)); err != nil {
				t.Error(err)
			}
		}, "is larger than"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"mine.json": ownText}
			if name == "a second name" {
				files = map[string]string{ownAt: ownText}
			}
			asked := false
			r := placers()["init"](t, files, func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
				c.plant(w, root)
				p := joins(w, root)
				p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) {
					asked = true
					return builtConf("x\n"), nil
				}
				return p
			})
			if r.word != model.Refused || !strings.Contains(r.why, ownAt+" "+c.why) {
				t.Fatalf("ends %q: %s; want %s refused as %q", r.word, r.why, ownAt, c.why)
			}
			// an approved plugin is opened to build, and is asked nothing
			if opened, closed := r.plugin.Opened(); asked || opened != closed {
				t.Errorf("the plugin was asked %v, opened %d and closed %d times", asked, opened, closed)
			}
			if got, there := r.w.File(r.root, placedAt); there {
				t.Errorf("%s was written: %q", placedAt, got)
			}

			r = placers()["init"](t, files, func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
				c.plant(w, root)
				p := joins(w, root)
				p.OpenErr = port.ErrNotApproved
				return p
			})
			if r.word != model.NotReady || !strings.HasPrefix(r.hint, approveWords) {
				t.Fatalf("unapproved ends %q: %s, then %q", r.word, r.why, r.hint)
			}
			if opened, _ := r.plugin.Opened(); opened != 0 {
				t.Errorf("the unapproved plugin was opened %d times", opened)
			}
		})
	}
}

// TestAFileTheLockHoldsAsPlacedIsNotTheProjectsOwn: a lock that holds
// project.json as a file gragas placed, under a release that merges the
// project's own at that path, is refused by name, for the run would take away
// what it had just merged. A lock that holds it in other letter case is refused
// the same, since a disk that folds names has one file at both. Risk: a setting
// that holds for one run alone, or gragas's own file read as the project's.
func TestAFileTheLockHoldsAsPlacedIsNotTheProjectsOwn(t *testing.T) {
	t.Parallel()
	for _, held := range []string{ownAt, ".gragas/presets/standin/Project.JSON"} {
		t.Run(held, func(t *testing.T) {
			t.Parallel()
			isHeldAsPlaced(t, held)
		})
	}
}

// isHeldAsPlaced fails t unless project.json is refused under a lock that holds
// the path held.
func isHeldAsPlaced(t *testing.T, held string) {
	t.Helper()
	u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}, spoil: mergesOwn()}
	lock := strings.Replace(presetHolds(t, u, ""), `"tools":[]`, `"tools":[{"digest":"`+digest.Prefixed([]byte(ownText))+`","path":"`+held+`"}]`, 1)
	u.files = map[string]string{upLock: lock, ownAt: ownText}
	u.plant = func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) { joins(w, rootOf(t, w)) }
	w, root, _, change := presetIn(t, u)
	_, err := change()
	var r placed
	r.stopped(t, err)
	if r.word != model.Refused || !strings.Contains(r.why, ownAt) || !strings.Contains(r.why, "the lock holds") {
		t.Fatalf("ends %q: %s", r.word, r.why)
	}
	if got, _ := w.File(root, ownAt); got != ownText {
		t.Errorf("%s holds %q", ownAt, got)
	}
}

// TestPresetFollowsTheProjectsOwnSettings: once merged, preset --check finds
// nothing; after project.json changes it names the merged file, and --apply
// writes the new merge over it, for the file is as it was placed; after
// project.json is gone the release's bytes come back. Risk: a changed setting
// that is never placed, or gragas's own file taken for one a person changed.
func TestPresetFollowsTheProjectsOwnSettings(t *testing.T) {
	t.Parallel()
	u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}, spoil: mergesOwn()}
	u.files = map[string]string{upLock: presetHolds(t, u, joined), placedAt: joined, ownAt: ownText}
	u.plant = func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) { joins(w, rootOf(t, w)) }
	w, root, check, change := presetIn(t, u)
	holds := func(when string, want coreapi.PresetState) {
		t.Helper()
		if rep, err := check(); err != nil || len(rep.Files) != 1 || rep.Files[0].State != want {
			t.Fatalf("%s the check answers %+v, %v; want %s", when, rep, err, want)
		}
	}
	holds("as placed", coreapi.PresetSame)
	const later = "{\"mine\": 2}\n"
	for _, step := range []struct{ when, own, want, line string }{
		{"changed", later, placedText + later, "replaced by the release's, for standin, with " + ownAt + " merged in"},
		{"gone", "", placedText, "replaced by the release's, for standin"},
	} {
		var err error
		if step.own == "" {
			err = w.Ports().Writer.Remove(root, ownAt)
		} else {
			err = w.Ports().Writer.Replace(root, ownAt, []byte(step.own))
		}
		if err != nil {
			t.Fatal(err)
		}
		holds(step.when, coreapi.PresetDiffers)
		ch, err := change()
		if err != nil {
			t.Fatal(err)
		}
		out := ch.Apply(t.Context(), "")
		if out.Word != model.Done || !slices.Contains(strings.Split(allLines(out.Plan), "\n"), placedAt+": "+step.line) {
			t.Fatalf("%s: outcome = %+v, want the line %q", step.when, out, step.line)
		}
		if got, _ := w.File(root, placedAt); got != step.want {
			t.Errorf("%s: %s holds %q, want %q", step.when, placedAt, got, step.want)
		}
		holds("after the apply,", coreapi.PresetSame)
	}
}

// TestAProjectsFileThatNoBuildReadsIsSaidToBeUnread: a plugin whose build
// names no file of the project's own leaves a project.json out of the file it
// places, and each command that places says so. Risk: a team's settings lost
// without a word.
func TestAProjectsFileThatNoBuildReadsIsSaidToBeUnread(t *testing.T) {
	t.Parallel()
	ownNone := func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		p := joins(w, root)
		p.Facts.Build.Own = nil
		return p
	}
	for command, run := range placers() {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			r := run(t, map[string]string{ownAt: "d on\n"}, ownNone)
			if r.word != model.Done {
				t.Fatalf("ends %q: %s", r.word, r.why)
			}
			want := ownAt + " is not read: the plugin of standin reads no file of the project's own here"
			if says := allLines(r.plan); !strings.Contains(says, want) {
				t.Errorf("the plan does not say %q:\n%s", want, says)
			}
		})
	}
}
