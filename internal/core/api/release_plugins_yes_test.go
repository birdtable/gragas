package coreapi_test

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/apply"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// toApprove heads a plan's words on the plugins it wants approved.
const toApprove = "plugins of the release to approve"

// bringing is a change that takes a release into a project, and the release.
type bringing struct {
	w      *porttest.World
	root   model.Root
	tree   map[string]string
	source string
	hash   string
	ver    string
	change func(t *testing.T) *coreapi.Change
}

// bringers are init and upgrade over a project that holds files, each to a
// release that ships the plugin that merges the project's settings. names is
// where the names list lies, "" for none, and list what it holds.
func bringers(names, list string) map[string]func(t *testing.T, files map[string]string) bringing {
	return bringersOf(names, list, false)
}

// extendsStandin is a wiring of standin that extends and whose plugin has no
// build, so a release of it places no file and nothing waits for a plugin.
const extendsStandin = `"delivery": "place", "extends": true, "place": ["standin.conf"], "setting": {"file": "standin.conf", "argv": ["--config", "{file}"]}`

// bringersOf is bringers, with byTag of a release that a tag alone names: no
// content hash is given with it.
func bringersOf(names, list string, byTag bool, unbuilt ...bool) map[string]func(t *testing.T, files map[string]string) bringing {
	listed := func(w *porttest.World) {
		if names != "" {
			w.SeedOutside(names, list)
		}
	}
	plain := len(unbuilt) > 0 && unbuilt[0]
	var builds []string
	if !plain {
		builds = mergesOwn()
	}
	installs := func(w *porttest.World, root model.Root) {
		if plain {
			servedBy(w, root, "standin", "1.0.0", "standin")
			return
		}
		joins(w, root)
	}
	return map[string]func(*testing.T, map[string]string) bringing{
		"init": func(t *testing.T, files map[string]string) bringing {
			t.Helper()
			tree := placingRelease(t)
			wiring := places
			if plain {
				wiring = extendsStandin
			}
			shipsPlugin(t, tree, "standin", wiring, builds...)
			w, _, f := projectInitWorldOf(t, tree, "")
			listed(w)
			f.NamesFile = names
			f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
			root := w.Seed("own", files)
			installs(w, root)
			servedBy(w, root, "other", "1.0.0", "other")
			hash, runs := f.ContentHash, 0
			if byTag {
				f.ContentHash = ""
			}
			return bringing{w: w, root: root, tree: tree, source: f.Source, hash: hash, ver: f.Version, change: func(t *testing.T) *coreapi.Change {
				t.Helper()
				runs++
				l := coreapi.Lines{Command: "gragas init --kind project", Applies: "gragas init --kind project --apply", Who: "gragas init", Line: spaced}
				ch, err := coreapi.InitProject(w.Ports(), root, f, l, "run-"+strconv.Itoa(runs), "v0.0.0-test")
				if err != nil {
					t.Fatal(err)
				}
				return ch
			}}
		},
		"upgrade": func(t *testing.T, files map[string]string) bringing {
			t.Helper()
			u := upProject{lists: []string{"1.0.0", "1.1.0"}, pin: "1.0.0", lock: "1.0.0", places: map[string]string{"1.1.0": placedText}, spoil: builds, files: files, git: byTag,
				ask: func(a *coreapi.ProjectAsk) { a.NamesFile, a.Line = names, spaced }}
			if plain {
				u.spoil = []string{places, extendsStandin}
			}
			u.plant = func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
				t.Helper()
				listed(w)
				installs(w, rootOf(t, w))
			}
			w, tree := upWorld(t, u), u.release(t, "1.1.0")
			return bringing{w: w, root: rootOf(t, w), tree: tree, source: upFrom, hash: porttest.TreeSum(tree), ver: "1.1.0", change: func(t *testing.T) *coreapi.Change {
				t.Helper()
				ch, refusal, err := upgradeIn(t, w, u)
				if err != nil || refusal != nil {
					t.Fatalf("Upgrade: %+v, %v", refusal, err)
				}
				return ch
			}}
		},
	}
}

// line is the line that shows the release's plugins for approval.
func (b bringing) line(t *testing.T) string {
	t.Helper()
	var rows []model.LockPlugin
	for ref, files := range shippedIn(b.tree) {
		rows = append(rows, model.LockPlugin{Name: ref.Name, Version: ref.Version, Digest: string(pluginbundle.BundleOf(files).Read)})
	}
	sum, err := pluginbundle.RowsDigest(rows)
	if err != nil {
		t.Fatal(err)
	}
	return "gragas plugin approve --from " + b.source + " --version " + b.ver + " --content-hash " + b.hash + " --digest " + string(sum)
}

// approving is the plan's section of the plugins to approve, as it is shown.
func approving(p model.Plan) (lines []string, found bool) {
	for _, s := range p.Sections {
		if s.Title == toApprove {
			return s.Shown.Lines, true
		}
	}
	return nil, false
}

// untouched says that the run wrote no placed file, and no approval beside those
// there were.
func (b bringing) untouched(t *testing.T, approvals int) {
	t.Helper()
	if _, there := b.w.File(b.root, placedAt); there {
		t.Errorf("%s was written", placedAt)
	}
	if got := len(b.w.Approvals()); got != approvals {
		t.Errorf("the machine holds %d approvals, want the %d it held", got, approvals)
	}
}

// TestAPlanSaysWhichPluginsOfItsReleaseWantAnApproval: init and upgrade to a
// release whose plugins this machine has not approved name each of them, the file
// they can't show for it and the line that shows the plugins for approval, open
// none, and can't be applied. An apply ends not ready on the same line, with
// nothing written and nothing approved.
//
// Risk: a plan that shows a file without the project's settings and is agreed to
// so, or a yes to the plan taken for a yes to the plugins. Planted: a plugin
// opened before its approval is asked for.
func TestAPlanSaysWhichPluginsOfItsReleaseWantAnApproval(t *testing.T) {
	t.Parallel()
	for command, bring := range bringers("", "") {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			b := bring(t, map[string]string{ownAt: ownText})
			line := b.line(t)
			ch := b.change(t)
			out, _ := ch.Preview(t.Context())
			lines, found := approving(out.Plan)
			if !found {
				t.Fatalf("the plan has no section %q: %+v", toApprove, out.Plan.Sections)
			}
			if !slices.Contains(lines, "standin 1.0.0 is not approved on this machine") {
				t.Errorf("the plan does not name the plugin:\n%s", strings.Join(lines, "\n"))
			}
			if !slices.ContainsFunc(lines, func(l string) bool {
				return strings.HasPrefix(l, placedAt+" is not shown: ") && strings.Contains(l, "the plugin of standin builds it")
			}) {
				t.Errorf("the plan does not say which file it can't show:\n%s", strings.Join(lines, "\n"))
			}
			if last := lines[len(lines)-1]; !strings.HasSuffix(last, ": "+line) {
				t.Errorf("the plan ends on %q, want the line %q", last, line)
			}
			if says := allLines(out.Plan); strings.Contains(says, placedAt+": ") {
				t.Errorf("the plan says what becomes of a file it can't show:\n%s", says)
			}
			if why, next, advice := ch.Unanswered(); !strings.Contains(why, placedAt) || next != line || advice {
				t.Errorf("the plan is unanswered for %q, then %q (advice %v); want the line %q", why, next, advice, line)
			}
			done := b.change(t).Apply(t.Context(), "")
			if done.Word != model.NotReady || done.Refusal == nil || done.Refusal.Hint() != line {
				t.Errorf("the apply ends %q, %+v; want not ready on %q", done.Word, done.Refusal, line)
			}
			b.untouched(t, 0)
		})
	}
}

// TestAPlanWantsEachPluginOfItsReleaseApprovedAsItIsNow: an approval of another
// digest of the plugin, as for a release read before it moved, is none: the plan
// can't be applied and gives the line of the release as it is.
//
// Risk: a plugin nobody saw merges a project's settings. Planted: the approval
// looked for by name and version.
func TestAPlanWantsEachPluginOfItsReleaseApprovedAsItIsNow(t *testing.T) {
	t.Parallel()
	for command, bring := range bringers("", "") {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			b := bring(t, map[string]string{ownAt: ownText})
			for ref := range shippedIn(b.tree) {
				b.w.SeedApproval(model.Approval{Digest: model.Digest(digest.Prefixed([]byte("before " + ref.Name))), Ref: ref.Name + "@" + ref.Version})
			}
			held := len(b.w.Approvals())
			out := b.change(t).Apply(t.Context(), "")
			if out.Word != model.NotReady || out.Refusal == nil || out.Refusal.Hint() != b.line(t) {
				t.Errorf("ends %q, %+v; want not ready on the line of the release as it is", out.Word, out.Refusal)
			}
			b.untouched(t, held)
		})
	}
}

// TestInitWantsEveryPluginOfItsReleaseApproved: with one of two plugins approved
// the plan names the other alone and still can't be applied.
//
// Risk: one approval covers part of a release. Planted: the plan held to the
// plugin that merges alone.
func TestInitWantsEveryPluginOfItsReleaseApproved(t *testing.T) {
	t.Parallel()
	b := bringers("", "")["init"](t, map[string]string{ownAt: ownText})
	standin := model.PluginRef{Name: "standin", Version: "1.0.0"}
	b.w.SeedApproval(model.Approval{Digest: pluginbundle.BundleOf(shippedIn(b.tree)[standin]).Read, Ref: "standin@1.0.0"})
	ch := b.change(t)
	out, _ := ch.Preview(t.Context())
	lines, _ := approving(out.Plan)
	if said := strings.Join(lines, "\n"); !strings.Contains(said, "other 1.0.0 is not approved") || strings.Contains(said, "standin 1.0.0 is not approved") {
		t.Errorf("the plan says:\n%s\nwant other alone to approve", said)
	}
	if why, _, _ := ch.Unanswered(); why == "" {
		t.Error("the plan can be applied with a plugin of the release not approved")
	}
}

// TestAPlanThatNeedsNoPluginIsAppliedBeforeTheApproval: for a release whose
// plugins build no file the plan says what is to be
// approved, and is applied: nothing to build opens no plugin. With every plugin approved the plan says nothing of it.
//
// Risk: a project that can't start before an approval it does not need yet, or a
// person asked twice. Planted: the plan stopped for any plugin not approved.
func TestAPlanThatNeedsNoPluginIsAppliedBeforeTheApproval(t *testing.T) {
	t.Parallel()
	for command, bring := range bringersOf("", "", false, true) {
		for _, approved := range []bool{false, true} {
			name := command + ", none approved"
			if approved {
				name = command + ", each approved"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				b := bring(t, map[string]string{})
				if approved {
					approvesShipped(b.w, b.tree)
				}
				ch := b.change(t)
				out, _ := ch.Preview(t.Context())
				if _, found := approving(out.Plan); found == approved {
					t.Errorf("the plan has a section %q: %v", toApprove, found)
				}
				if why, _, _ := ch.Unanswered(); why != "" {
					t.Errorf("the plan can't be applied: %s", why)
				}
				if done := b.change(t).Apply(t.Context(), ""); done.Word != model.Done {
					t.Errorf("the apply ends %q: %+v", done.Word, done.Refusal)
				}
				if _, there := b.w.File(b.root, placedAt); there {
					t.Errorf("%s was written", placedAt)
				}
			})
		}
	}
}

// TestAPlanBeforeTheApprovalSaysAFileWithNoRule: the first plan already says
// that a tool's file would hold none of the release's rules, which needs no
// plugin to know.
func TestAPlanBeforeTheApprovalSaysAFileWithNoRule(t *testing.T) {
	t.Parallel()
	// a rule bound to the tool, of a part the project doesn't declare
	book := followedBook(t)
	rule := book.Rules[0]
	rule.ID, rule.Status, rule.Scope = "std.a.1", model.Active, nil
	rule.Bindings = []model.Binding{{Tool: "standin", Target: model.TargetType(plugin.TargetSource), Key: "k"}}
	book.Rules = append(book.Rules, rule)
	tree := placingRelease(t)
	tree[format.RulebookFile] = releaseJSON(bookText(t, book))
	w, root, f := projectInitWorldOf(t, tree, "")
	out, _ := newProjectInit(t, w, root, f, true).Preview(t.Context())
	var said []string
	for _, section := range out.Plan.Sections {
		said = append(said, section.Lines...)
	}
	if all := strings.Join(said, "\n"); !strings.Contains(all, "the file placed for standin holds none of the release's rules for it") {
		t.Errorf("the plan says:\n%s\nwant the line on a file with no rule", all)
	}
}

// TestAnInitBeforeTheApprovalWritesNothingAndAfterItWritesAll: where a release
// places a file that a plugin builds, init --apply before the approval is not
// ready, writes nothing and gives the line that approves; approved by that
// line, the same init --apply writes all.
//
// Risk: a project left half set up, or a line that approves something else.
func TestAnInitBeforeTheApprovalWritesNothingAndAfterItWritesAll(t *testing.T) {
	t.Parallel()
	b := bringers("", "")["init"](t, map[string]string{})
	line := b.line(t)
	out := b.change(t).Apply(t.Context(), "")
	if out.Word != model.NotReady || out.Refusal == nil || out.Refusal.Hint() != line {
		t.Fatalf("before the approval init ends %q, %+v; want not ready on %q", out.Word, out.Refusal, line)
	}
	for _, at := range []string{pinFile, upLock, placedAt} {
		if _, there := b.w.File(b.root, at); there {
			t.Errorf("before the approval %s was written", at)
		}
	}

	_, rows, found := strings.Cut(line, " --digest ")
	if !found {
		t.Fatalf("the line %q names no digest", line)
	}
	from := model.NamedRelease{Source: b.source, Version: b.ver, ContentHash: b.hash}
	rs := coreapi.Releases{Cache: releasesCache, Contracts: b.w.Ports().Schema, Fetch: true}
	if _, err := coreapi.PluginReleaseApprove(t.Context(), b.w.Ports(), b.root, from, rs, model.Digest(rows)); err != nil {
		t.Fatalf("the approval by the line: %v", err)
	}

	if done := b.change(t).Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("after the approval init ends %q, %+v", done.Word, done.Refusal)
	}
	for _, at := range []string{pinFile, upLock, placedAt} {
		if _, there := b.w.File(b.root, at); !there {
			t.Errorf("after the approval %s is not there", at)
		}
	}
}

// TestASecondInitWithNoApprovalIsNotReady: over a project that is set up, with
// settings of its own and no plugin of its release approved on this machine,
// init has nothing it can say it would write, and ends not ready on the line
// that shows the plugins for approval, shown and applied alike. It ends so with
// the settings as they were and with them changed. With the plugins approved and
// the settings as they were, there is nothing to do.
//
// Risk: "nothing to do" said of a file nobody could compare. Planted: the plan
// with nothing to write stopped only where it is applied.
func TestASecondInitWithNoApprovalIsNotReady(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		own      string
		approved bool
	}{
		"its settings as they were":           {own: ownText},
		"its settings changed":                {own: ownText + ownText},
		"its settings as they were, approved": {own: ownText, approved: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := bringers("", "")["init"](t, map[string]string{ownAt: ownText})
			approvesShipped(b.w, b.tree)
			if out := b.change(t).Apply(t.Context(), ""); out.Word != model.Done || out.Nothing {
				t.Fatalf("the first init = %+v", out)
			}
			was, _ := b.w.File(b.root, placedAt)
			if !c.approved {
				for _, a := range b.w.Approvals() {
					if err := b.w.Ports().Trust.Revoke(t.Context(), a.Digest); err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := b.w.Ports().Writer.Replace(b.root, ownAt, []byte(c.own)); err != nil {
				t.Fatal(err)
			}
			shown, ok := b.change(t).Preview(t.Context())
			if ok {
				t.Errorf("the plan waits for a yes: %+v", shown.Plan)
			}
			for how, out := range map[string]apply.Outcome{"shown": shown, "applied": b.change(t).Apply(t.Context(), "")} {
				if c.approved {
					if out.Word != model.Done || !out.Nothing {
						t.Errorf("%s: ends %q, %+v; want nothing to do", how, out.Word, out.Refusal)
					}
					continue
				}
				if out.Word != model.NotReady || out.Refusal == nil || out.Refusal.Hint() != b.line(t) || !strings.Contains(out.Refusal.Observed(), placedAt) {
					t.Errorf("%s: ends %q, %+v; want not ready for %s, on the line %q", how, out.Word, out.Refusal, placedAt, b.line(t))
				}
			}
			if got, _ := b.w.File(b.root, placedAt); got != was {
				t.Errorf("%s holds %q, want it as it was, %q", placedAt, got, was)
			}
		})
	}
}

// TestAPlansApprovalHidesAListedName: under a list that holds the plugin's name
// the plan and its end say it masked; under one that holds a word of the line
// that approves, the line is not given.
//
// Risk: a listed name said, or a line typed with a word missing. Planted: the
// line given as it is made.
func TestAPlansApprovalHidesAListedName(t *testing.T) {
	t.Parallel()
	names := filepath.Join(testenv.TempDir(t), "names")
	for list, given := range map[string]bool{"^standin$\n": true, "^approve$\n": false} {
		for command, bring := range bringers(names, list) {
			t.Run(command+" under "+strings.TrimSpace(list), func(t *testing.T) {
				t.Parallel()
				b := bring(t, map[string]string{ownAt: ownText})
				ch := b.change(t)
				out, _ := ch.Preview(t.Context())
				lines, found := approving(out.Plan)
				why, next, advice := ch.Unanswered()
				if !found || why == "" {
					t.Fatalf("the plan says nothing of the approval: %q", why)
				}
				if said := strings.Join(lines, "\n") + why; given && strings.Contains(said, "standin") {
					t.Errorf("the plan says the listed name:\n%s", said)
				}
				if advice == given || given && next != b.line(t) {
					t.Errorf("the way on is %q (advice %v), want the line given: %v", next, advice, given)
				}
			})
		}
	}
}
