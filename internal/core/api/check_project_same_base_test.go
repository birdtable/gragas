package coreapi_test

import (
	"maps"
	"path"
	"slices"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// pairOf is a pair of the pin as its file writes it.
func pairOf(old, now string) string {
	return `{"old":"` + old + `","new":"` + now + `"}`
}

// pairedIn is pin with the pair.
func pairedIn(pin, old, now string) string {
	return strings.Replace(pin, `"tags":`, `"same":[`+pairOf(old, now)+`],"tags":`, 1)
}

// Risk: a pair taken out with its take line lets a must rule go with no word.
func TestAPairThatGoesWithItsTakeLineStillSaysTheRuleDropped(t *testing.T) {
	t.Parallel()
	got := scopeCase{
		was: map[string]string{scopePinFile: pairedIn(takePin(`{"rule":"go.errors.1"},{"rule":"acme.style.1"}`, ""), "acme.style.1", "ts.style.1")},
		now: map[string]string{scopePinFile: takePin(`{"rule":"go.errors.1"}`, "")},
	}.checked(t)
	if !slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool {
		return strings.Contains(f.Msg, "no longer takes") && strings.Contains(f.Msg, "ts.style.1")
	}) {
		t.Errorf("findings = %+v, want ts.style.1 said dropped", got.Findings)
	}
}

// Risk: a pair taken out with its row of checks takes a check away unsaid.
func TestAPairThatGoesWithItsCheckRowStillSaysTheCheckTakenOut(t *testing.T) {
	t.Parallel()
	const file = ".gragas/checks.json"
	base := map[string]string{
		file:         `{"checks":[{"command":"sh run.sh","rule":"acme.errors.1","wired":{"file":".husky/pre-push"}}],"format":1}` + "\n",
		scopePinFile: pairedIn(onePin(`"name":"example","source":"book"`, `"part:go"`), "acme.errors.1", "go.errors.1"),
	}
	files := map[string]string{"a.go": "package p\n", ".husky/pre-push": "sh other.sh\n"}
	w, l := projectOf(t, layoutRule(`[]`), files, "go")
	w.SeedRepo(l.Root, porttest.Repo{Index: files,
		Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
		Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: base}}})
	a := asked()
	a.BaseRef, a.Files.Checks = "origin/main", file
	a.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool { return strings.Contains(f.Msg, "at the merge base") }) {
		t.Errorf("findings = %+v, rows %+v, want the check said taken out", got.Findings, got.NotChecked)
	}
}

// Risk: a pair added alone moves an old rule's recorded findings onto a rule
// that was held, or two numbers of one rule in a record fail it unchanged, or a
// rule the merge base did not hold cannot be given back.
func TestAPairsRecordedFindingsAreHeldToTheMergeBase(t *testing.T) {
	t.Parallel()
	const raised, old, held = "where the merge base counted", "acme.errors.9", "go.errors.9"
	row := func(rule, count string) string {
		return `{"count":` + count + `,"file":"a.go","format":1,"kind":"findings","rule":"` + rule + `","tool":"standin"}` + "\n"
	}
	record := func(rows ...string) string {
		return `{"format":1,"kind":"findings-tool","tool":"standin"}` + "\n" + strings.Join(rows, "")
	}
	pin := onePin(`"name":"example","source":"`+bookFrom+`","version":"1.0.0"`, `"part:go"`)
	paired := pairedIn(pin, old, held)
	skipping := func(rule string) string {
		return strings.Replace(pin, `"tags":`, `"skip":[{"rule":"`+rule+`","reason":"r"}],"tags":`, 1)
	}
	skipped := skipping(held)
	taking := strings.Replace(pin, `"version":"1.0.0"`, `"version":"1.0.0","take":[{"rule":"go.errors.1"}]`, 1)
	both, few := record(row(old, "40"), row(held, "2")), record(row(old, "5"))
	web := func(member string) map[string]string {
		return map[string]string{"web/.gragas/pin.json": `{"format":1,` + member + `}` + "\n"}
	}
	// the merge base's own folder, whose rule old replaces held
	owning := strings.Replace(pin, `{"format":1,`, `{"format":1,"name":"acme","own":"own",`, 1)
	own := func(status string) map[string]string {
		files := ownRuleProject(t)
		delete(files, verifyPin)
		const at = "own/language/acme/rules/errors.jsonl"
		for _, r := range [][2]string{{"acme.errors.1", old}, {`"status":"active"`, `"status":"` + status + `","replaces":{"rule":"` + held + `","reason":"ours"}`}} {
			if !strings.Contains(files[at], r[0]) {
				t.Fatalf("the own rule has no %s", r[0])
			}
			files[at] = strings.ReplaceAll(files[at], r[0], r[1])
		}
		for _, side := range []string{"good.go", "bad.go"} {
			files["own/pairs/"+old+"/1/"+side] = files["own/pairs/acme.errors.1/1/"+side]
			delete(files, "own/pairs/acme.errors.1/1/"+side)
		}
		return files
	}
	// the part go gets a concern, whose tag implies the part
	concerned := func(book string) string {
		const none = `"concerns": []`
		out := boundStandin(t)(book)
		if !strings.Contains(out, none) {
			t.Fatal("the stand-in bundle has another shape now")
		}
		return strings.Replace(out, none, `"concerns": [{"slug": "errors", "name": "Errors"}]`, 1)
	}
	// an exemption names a kind, which the merge base's pin declares
	exempted := func(book string) string {
		const scope = `"scope": {"parts": ["go"]},`
		out := boundStandin(t)(book)
		if !strings.Contains(out, scope) {
			t.Fatal("the stand-in rule has another scope now")
		}
		return strings.Replace(out, scope, scope+` "exemptions": [{"kinds": ["service"], "reason": "r"}],`, 1)
	}
	for name, c := range map[string]struct {
		record, base, basePin string
		more                  map[string]string // the merge base's other files
		says                  bool
		bundle                func(string) string // concerned where nil
	}{
		"the pair added over a rule that was held": {record: both, base: both, basePin: pin, says: true},
		"both numbers, as at the merge base":       {record: both, base: both, basePin: paired},
		"one more than the larger":                 {record: record(row(old, "40"), row(held, "41")), base: both, basePin: paired, says: true},
		"a rule given back to the base":            {record: few, base: few, basePin: skipped},
		"the old number skipped, the new one held": {record: both, base: both, basePin: skipping(old), says: true},
		"held by a package's take alone":           {record: both, base: both, basePin: taking, more: web(`"take":[{"rule":"` + held + `"}]`), says: true},
		"held by a package's lift alone":           {record: both, base: both, basePin: skipped, more: web(`"skip":[{"rule":"` + held + `","lift":true,"reason":"r"}]`), says: true},
		"a package that lifts another rule": {record: few, base: few, basePin: skipped,
			more: web(`"skip":[{"rule":"go.errors.1","lift":true,"reason":"r"}]`)},
		"held by the part a tag implies": {record: both, base: both, basePin: strings.Replace(pin, `"part:go"`, `"part:ts","concern:go.errors"`, 1), says: true},
		// a package of it may hold the rule all the same
		"held though the whole project is exempt": {record: both, base: both, basePin: strings.Replace(pin, `"part:go"`, `"part:go","kind:service"`, 1), bundle: exempted, says: true},
		"an own rule had replaced it":             {record: few, base: few, basePin: owning, more: own("active")},
		"an own draft replaces nothing":           {record: few, base: few, basePin: owning, more: own("draft"), says: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			base := map[string]string{weakerFile: c.base, ".gragas/pin.json": c.basePin}
			maps.Copy(base, c.more)
			bundle := c.bundle
			if bundle == nil {
				bundle = concerned
			}
			got := weakerCheckedPaired(t, pairOf(old, held), map[string]string{weakerFile: c.record}, base, bundle)
			if says := slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool { return strings.Contains(f.Msg, raised) }); says != c.says {
				t.Errorf("a raised count said: %v, want %v: %+v rows %+v", says, c.says, got.Findings, got.NotChecked)
			}
		})
	}
}

// Risk: a level reaches a rule by a pair and no line names the rule.
func TestALevelByAPairNamesTheRulesNumberNow(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "gate")), map[string]string{"Taskfile.yml": taskfileWith}, "go")
	l.Pin.Levels = []model.PinLevel{{For: "rule:acme.errors.1", Is: "report"}}
	l.Pin.Same = []model.PinPair{{Old: "acme.errors.1", New: "go.errors.1"}}
	got, err := checkIn(t, w, l, asked())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(got.Exempt, func(s string) bool { return strings.HasPrefix(s, "level of rule:go.errors.1 (written acme.errors.1)") }) {
		t.Errorf("exempt = %q, want the rule's number now", got.Exempt)
	}
}

// Risk: a waiver written under the old number leaves the new rule's finding.
func TestAWaiverOfAPairsOldNumberClearsTheNewRule(t *testing.T) {
	t.Parallel()
	files := maps.Clone(cleanTiers(t))
	files["lefthook.yml"] = "pre-commit:\n  commands: {}\n"
	files["gate/exemptions.json"] = `{"exemptions":[{"rule":"gates.hooks.9","path":"lefthook.yml","expires":"2099-01-01"}]}` + "\n"
	history := hooksFolder{entries: []model.Entry{{Path: "go.mod"}, {Path: "lefthook.yml"}}}
	got := heldUnderLoaded(t, []string{"gates", "go", "supply"}, files, nil, func(l *project.Loaded, a *coreapi.ProjectAsk) {
		l.Pin.Same = []model.PinPair{{Old: "gates.hooks.9", New: "gates.hooks.2"}}
		a.OpenHistory = func() (port.History, error) { return history, nil }
	})
	if found := ofKind(got, model.GateHooksNotRun); len(found) != 0 {
		t.Errorf("findings = %+v, want the waiver to clear it", found)
	}
	if !slices.ContainsFunc(got.Exempt, func(s string) bool { return strings.Contains(s, "gates.hooks.2") }) {
		t.Errorf("exempt = %q, want the rule's number now", got.Exempt)
	}
}

// Risk: init builds without the pairs the pin it writes keeps.
func TestAReplacedPinsPairsAreTheNewPins(t *testing.T) {
	t.Parallel()
	held := string(followedBook(t).Rules[0].ID)
	for name, now := range map[string]string{"a rule of the release": held, "a rule that goes": "zz.gone.1"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pin := pairedIn(strings.Replace(handPin(), `"tags":`, `"skip":[{"rule":"acme.errors.1","reason":"r"}],"tags":`, 1), "acme.errors.1", now)
			w, root, f := pinnedByHand(t, sourceTree(), map[string]string{".gragas/pin.json": pin})
			out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
			after, _ := w.File(root, ".gragas/pin.json")
			if now == held {
				if out.Word != model.Done || !strings.Contains(after, "acme.errors.1") || !strings.Contains(after, `"same"`) {
					t.Fatalf("ends %s: %+v, %v; pin %s", out.Word, out.Refusal, out.Cause, after)
				}
				return
			}
			said := out.Cause != nil && strings.Contains(out.Cause.Error(), now) || out.Refusal != nil && strings.Contains(out.Refusal.Observed(), now)
			if out.Word == model.Done || !said || after != pin {
				t.Errorf("ends %s: %+v, %v; pin %s; want %s named and nothing written", out.Word, out.Refusal, out.Cause, after, now)
			}
		})
	}
}

// Risk: explain answers from an index made with other pairs.
func TestExplainsKeptIndexFollowsThePairs(t *testing.T) {
	t.Parallel()
	const old = "acme.errors.3"
	e := explainWorldOfBook(t, func(*model.Book) {}, func(map[string]string) {})
	e.ask.Kept = coreapi.Kept{Parent: "/kept", Name: "cache", Version: "1.0.0", Rel: func(kind, d string) string { return kind + "/" + d },
		Abs: func(rel string) string { return path.Join("/kept/cache", rel) }}
	e.Seed("/kept", nil)
	file := "cache/explain/" + digest.Hex([]byte(e.root))
	plain := e.files[".gragas/pin.json"]
	for i, c := range []struct {
		pin   string
		known bool
	}{{plain, false}, {pairedIn(plain, old, untooled), true}, {plain, false}} {
		e.files[".gragas/pin.json"] = c.pin
		e.Seed("/proj", e.files)
		e.Instant(time.Unix(1_800_000_000+int64(100*i), 0))
		// an index is made by asking a rule the release has
		if _, err := e.explain(t, "", untooled); err != nil {
			t.Fatal(err)
		}
		got, err := e.explain(t, "", old)
		if known := err == nil && got.Rule == untooled; known != c.known {
			t.Errorf("turn %d: %s known %v, want %v: %v", i, old, known, c.known, err)
		}
		if text, ok := e.File("/kept", file); ok {
			e.SeedOutside(path.Join("/kept", file), text)
		} else {
			t.Errorf("turn %d: no index was kept", i)
		}
	}
}

// Risk: a rule the merge base's release did not have is said to have been held
// there, or one it had is not, where the release moved since.
func TestAPairAsksTheMergeBasesReleaseForTheRule(t *testing.T) {
	t.Parallel()
	const raised, old, added = "where the merge base counted", "acme.errors.9", "std.errors.50"
	row := func(rule, count string) string {
		return `{"count":` + count + `,"file":"a.go","format":1,"kind":"findings","rule":"` + rule + `","tool":"standin"}` + "\n"
	}
	record := `{"format":1,"kind":"findings-tool","tool":"standin"}` + "\n" + row(old, "40") + row("second:"+added, "2")
	for name, had := range map[string]bool{"the release there lacks it": false, "the release there has it": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := setUpSeveral(t)
			book := secondBook(t)
			book.Rules = append(slices.Clone(book.Rules), book.Rules[1])
			book.Rules[len(book.Rules)-1].ID = added
			release := func(version string) {
				s.releases(t, secondFrom, version, book)
				s.moved(t, "second")
			}
			if had {
				release("1.1.0")
			}
			was := s.files(t)
			if had {
				book.Rules[0].Statement += " New."
				release("1.2.0")
			} else {
				release("1.1.0")
			}
			s.holds(t, "same", []map[string]string{{"old": old, "new": "second:" + added}}, map[string]string{weakerFile: record})
			now := s.files(t)
			s.w.SeedRepo(s.root, porttest.Repo{Index: map[string]string{".gragas/pin.json": now[0], ".gragas/lock.json": now[1], weakerFile: record},
				Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
				Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: map[string]string{".gragas/pin.json": was[0], ".gragas/lock.json": was[1], weakerFile: record}}}})
			a := severalAsk(s.w)
			a.Files.Manifest = ".gragas/manifest.json"
			a.Plugins = coreapi.AuditPlugins{Plugins: s.w.Ports().Plugins, Root: s.root}
			a.BaseRef = "origin/main"
			got, err := coreapi.CheckProjectAt(t.Context(), s.w.Ports(), string(s.root), ".gragas/pin.json", a)
			if err != nil {
				t.Fatal(err)
			}
			if says := slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool { return strings.Contains(f.Msg, raised) }); says != had {
				t.Errorf("a raised count said: %v, want %v: %+v rows %+v", says, had, got.Findings, got.NotChecked)
			}
		})
	}
}
