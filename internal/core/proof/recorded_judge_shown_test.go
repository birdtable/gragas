package proof_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/digest"
)

const (
	hostileName = "a\x1b[31mzorb\r\nsecond line"
	safePrinted = "asked for a?[31mzorb\nsecond line\t1\n"
	safeLogged  = "name a zorb second line\n"
	surfaceText = "Open stable\nClose internal\nTry experimental\n\n"
)

func hostileLine(marker string) string {
	return fmt.Sprintf(`{"item":"hostile-name","case":"c","marker":%q,"input":"in","printed":"out","logged":"log"}`, marker)
}

func subsetBuild(linked string) string {
	return `{"item":"subset-build","part":"ledger","linked":[` + linked + `]}`
}

func wholeBuild(linked string) string { return `{"item":"whole-build","linked":[` + linked + `]}` }

func surfaceLine(path, of string) string {
	return fmt.Sprintf(`{"item":"surface","path":%q,"digest":%q}`, path, digest.Prefixed([]byte(of)))
}

func surfaceWritten(path, output string) string {
	return fmt.Sprintf(`{"item":"surface-written","path":%q,"output":%q}`, path, output)
}

func redeliveryPath(path string, key, back int) string {
	return fmt.Sprintf(`{"item":"redelivery-path","consumer":"c","path":%q,"key_seconds":%d,"return_seconds":%d}`,
		path, key, back)
}

func effects(reads, sockets, env, timers, children int) string {
	return fmt.Sprintf(`"reads":%d,"sockets":%d,"env":%d,"timers":%d,"children":%d`, reads, sockets, env, timers, children)
}

func entryImport(entry string, fresh, loaded bool, counted string) string {
	return fmt.Sprintf(`{"item":"entry-import","entry":%q,"fresh":%t,"loaded":%t,%s}`, entry, fresh, loaded, counted)
}

func plantedImport(counted string) string { return `{"item":"planted-import",` + counted + `}` }

func entryList(entries string) string { return toldList(entries, "by the url") }

func toldList(entries, told string) string {
	return fmt.Sprintf(`{"item":"entry-list","entries":[%s],"loader_told":%q}`, entries, told)
}

func moduleList(modules string) string { return `{"item":"module-list","modules":[` + modules + `]}` }

func siblingSuite(module, declared, blocked, result string) string {
	return fmt.Sprintf(`{"item":"sibling-suite","module":%q,"declared":[%s],"blocked":[%s],"result":%q}`,
		module, declared, blocked, result)
}

func siblingPlant(module string, failed bool) string {
	return fmt.Sprintf(`{"item":"sibling-plant","module":%q,"failed":%t}`, module, failed)
}

func probeKinds(kinds string) string { return `{"item":"probe-kinds","kinds":[` + kinds + `]}` }

func probeState(kind, before, after string) string {
	return fmt.Sprintf(`{"item":"probe-state","kind":%q,"before":%q,"after":%q}`, kind, before, after)
}

func plantedProbe(refused bool) string {
	return fmt.Sprintf(`{"item":"planted-probe","refused":%t}`, refused)
}

func wholeRun(items int, before, after string) string {
	return fmt.Sprintf(`{"item":"whole","items":%d,"before":@%s,"digest":@%s}`, items, before, after)
}

func stoppedRun(done int, at string) string {
	return fmt.Sprintf(`{"item":"stopped","done":%d,"digest":@%s}`, done, at)
}

func resumedRun(wrote int, at string) string {
	return fmt.Sprintf(`{"item":"resumed","wrote":%d,"digest":@%s}`, wrote, at)
}

func againRun(at string) string { return `{"item":"again","digest":@` + at + `}` }

func changedItem(at string) string { return `{"item":"changed-item","digest":@` + at + `}` }

func forbidden() *proof.ModuleList {
	list, err := proof.ReadModuleList("forbidden.txt", []byte("app/billing\n"))
	if err != nil {
		panic(err)
	}
	return list
}

// goodShown is one good side of each judge of a rule no scan of files holds.
func goodShown() []side {
	quiet := effects(0, 0, 0, 0, 0)
	return []side{
		{judge: "safe-text", good: []string{hostileLine("zorb")},
			written: map[string]string{"in": hostileName, "out": safePrinted, "log": safeLogged}},
		{judge: "separable-link", facts: proof.RecordFacts{Forbidden: forbidden()},
			good: []string{subsetBuild(`"app/ledger","app/billingdesk"`), wholeBuild(`"app/billing/pay","app/ledger"`)}},
		{judge: "surface-marks",
			facts:   proof.RecordFacts{Files: []proof.RecordedFile{{Path: "api.txt", Digest: digest.Prefixed([]byte(surfaceText))}}},
			good:    []string{surfaceLine("api.txt", surfaceText), surfaceWritten("api.txt", "made")},
			written: map[string]string{"made": surfaceText}},
		{judge: "key-lifetime", good: []string{redeliveryPath("retry", 100, 100)}},
		{judge: "quiet-import", good: []string{
			entryList(`"."`), entryImport(".", true, true, quiet), plantedImport(effects(1, 1, 1, 1, 1)),
		}},
		{judge: "modules-alone", good: []string{
			moduleList(`"a","b"`), siblingSuite("a", "", `"b"`, "pass"), siblingSuite("b", `"a"`, "", "pass"),
			siblingPlant("a", true),
		}},
		{judge: "observes-only", good: []string{
			probeKinds(`"http"`), probeState("http", "x", "x"), plantedProbe(true),
		}},
		{judge: "backfill-resumed", good: []string{
			wholeRun(10, "a", "b"), stoppedRun(4, "c"), resumedRun(6, "b"), againRun("b"), changedItem("d"),
		}},
	}
}

// TestAJudgeOfARuleNoScanHoldsIsHeldToEachRow changes a good side of each judge at one place each.
//
// Risk: a fault reads as a run that shows none.
func TestAJudgeOfARuleNoScanHoldsIsHeldToEachRow(t *testing.T) {
	t.Parallel()
	const fine, finding, unchecked, refused = proof.RecordNothingFound, proof.RecordFinding, proof.RecordNotChecked,
		proof.RecordRefused
	set := func(at int, with string) func(*side) { return func(s *side) { s.good[at] = with } }
	drop := func(at int) func(*side) { return func(s *side) { s.good = slices.Delete(s.good, at, at+1) } }
	only := func(with ...string) func(*side) { return func(s *side) { s.good = with } }
	add := func(with ...string) func(*side) { return func(s *side) { s.good = append(s.good, with...) } }
	file := func(name, text string) func(*side) { return func(s *side) { s.written[name] = text } }
	both := func(a, b func(*side)) func(*side) { return func(s *side) { a(s); b(s) } }
	// written gives another surface, committed and generated alike.
	surface := func(text string) func(*side) {
		return func(s *side) {
			s.written["made"] = text
			s.good[0] = surfaceLine("api.txt", text)
			s.facts.Files[0].Digest = digest.Prefixed([]byte(text))
		}
	}
	quiet := effects(0, 0, 0, 0, 0)
	gone := "a needed item is missing"
	for name, c := range map[string]struct {
		judge  string
		with   func(*side)
		answer proof.RecordAnswer
		why    string
	}{
		"no marker":        {"safe-text", set(0, hostileLine("")), refused, "lacks the marker"},
		"marker not given": {"safe-text", set(0, hostileLine("quux")), refused, "lacks the marker"},
		"no escape":        {"safe-text", file("in", "zorb\r\n"), refused, "lacks the marker"},
		"no cr":            {"safe-text", file("in", "\x1bzorb\n"), refused, "lacks the marker"},
		"no lf":            {"safe-text", file("in", "\x1bzorb\r"), refused, "lacks the marker"},
		"not printed":      {"safe-text", file("out", "nothing\n"), refused, "printed does not hold"},
		"not logged":       {"safe-text", file("log", "nothing\n"), refused, "log line does not hold"},
		"one file for both": {"safe-text", set(0, strings.Replace(hostileLine("zorb"), `"logged":"log"`, `"logged":"out"`, 1)), refused,
			"one output stands for"},
		"escape printed": {"safe-text", file("out", "a\x1b[31mzorb\n"), finding, "reaches the terminal"},
		"cr printed":     {"safe-text", file("out", "zorb\r\n"), finding, "reaches the terminal"},
		"cr logged":      {"safe-text", file("log", "zorb\rx\n"), finding, "reaches the log"},
		"two log lines":  {"safe-text", file("log", "zorb\nx\n"), finding, "reaches the log"},

		"forbidden linked": {"separable-link", set(0, subsetBuild(`"app/billing/pay"`)), finding, "links a forbidden"},
		"links nothing":    {"separable-link", set(0, subsetBuild("")), refused, "links nothing"},
		"another form":     {"separable-link", set(1, wholeBuild(`"example.com/m/app/billing"`)), unchecked, "stands under"},
		"a package gone":   {"separable-link", set(1, wholeBuild(`"app/ledger","app/billingdesk"`)), unchecked, "stands under"},
		"no whole build":   {"separable-link", drop(1), unchecked, gone},
		"no list": {"separable-link", func(s *side) { s.facts.Forbidden = nil }, unchecked,
			"names no list"},

		"another digest": {"surface-marks", set(0, surfaceLine("api.txt", "old")), refused, "not the file's"},
		"surface lags":   {"surface-marks", file("made", surfaceText+"New stable\n"), finding, "another surface"},
		"unmarked":       {"surface-marks", surface("Open stable\nShut\n"), finding, "holds no mark"},
		"mark in a word": {"surface-marks", surface("Unstable\n"), finding, "holds no mark"},
		"empty output":   {"surface-marks", file("made", ""), unchecked, "output is empty"},
		"not listed":     {"surface-marks", add(surfaceWritten("other.txt", "made")), refused, "does not list"},
		"not generated": {"surface-marks", both(add(surfaceLine("b.txt", "x")), func(s *side) {
			s.facts.Files = append(s.facts.Files, proof.RecordedFile{Path: "b.txt", Digest: digest.Prefixed([]byte("x"))})
		}), unchecked, gone},

		"key too short": {"key-lifetime", set(0, redeliveryPath("retry", 99, 100)), finding, "gone before"},
		"nothing back":  {"key-lifetime", set(0, redeliveryPath("retry", 99, 0)), refused, "brings no message back"},

		"not fresh":       {"quiet-import", set(1, entryImport(".", false, true, quiet)), refused, "fresh process"},
		"not loaded":      {"quiet-import", set(1, entryImport(".", true, false, quiet)), refused, "did not load"},
		"a read":          {"quiet-import", set(1, entryImport(".", true, true, effects(1, 0, 0, 0, 0))), finding, "reads or starts"},
		"a child":         {"quiet-import", set(1, entryImport(".", true, true, effects(0, 0, 0, 0, 1))), finding, "reads or starts"},
		"blind hook":      {"quiet-import", set(2, plantedImport(effects(1, 1, 1, 1, 0))), unchecked, "did not see"},
		"a socket":        {"quiet-import", set(1, entryImport(".", true, true, effects(0, 1, 0, 0, 0))), finding, "reads or starts"},
		"the environment": {"quiet-import", set(1, entryImport(".", true, true, effects(0, 0, 1, 0, 0))), finding, "reads or starts"},
		"a timer":         {"quiet-import", set(1, entryImport(".", true, true, effects(0, 0, 0, 1, 0))), finding, "reads or starts"},
		"no import plant": {"quiet-import", drop(2), unchecked, gone},
		"loader untold":   {"quiet-import", set(0, toldList(`"."`, "")), refused, "does not say how"},
		"loader blank":    {"quiet-import", set(0, toldList(`"."`, " ")), refused, "does not say how"},
		"not listed in":   {"quiet-import", add(entryImport("./x", true, true, quiet)), refused, "does not hold"},
		"entry unasked":   {"quiet-import", set(0, entryList(`".","./x"`)), unchecked, gone},
		"no entry":        {"quiet-import", only(entryList(""), plantedImport(effects(1, 1, 1, 1, 1))), unchecked, "the list is empty"},

		"suite fails":   {"modules-alone", set(1, siblingSuite("a", "", `"b"`, "fail")), finding, "suite fails"},
		"it resolves":   {"modules-alone", set(3, siblingPlant("a", false)), finding, "resolves"},
		"left in":       {"modules-alone", set(1, siblingSuite("a", "", "", "pass")), refused, "left resolvable"},
		"module no one": {"modules-alone", add(siblingSuite("z", `"a","b"`, "", "pass")), refused, "does not hold"},
		"plant no one":  {"modules-alone", add(siblingPlant("z", true)), refused, "does not hold"},
		"no plant":      {"modules-alone", drop(3), unchecked, gone},
		"no suite":      {"modules-alone", set(0, moduleList(`"a","b","c"`)), refused, "left resolvable"},
		"a module unrun": {"modules-alone", only(moduleList(`"a","b"`), siblingSuite("b", `"a"`, "", "pass")),
			unchecked, gone},
		"no module": {"modules-alone", only(moduleList(""), filler), unchecked, "the list is empty"},

		"it changes":      {"observes-only", set(1, probeState("http", "x", "y")), finding, "changes its target"},
		"plant runs":      {"observes-only", set(2, plantedProbe(false)), finding, "not refused"},
		"kind unlisted":   {"observes-only", add(probeState("tcp", "x", "x")), refused, "does not hold"},
		"kind unprobed":   {"observes-only", set(0, probeKinds(`"http","tcp"`)), unchecked, gone},
		"no probe listed": {"observes-only", only(probeKinds(""), plantedProbe(true)), unchecked, "the list is empty"},

		"no items":        {"backfill-resumed", set(0, wholeRun(0, "a", "b")), refused, "holds no item"},
		"nothing done":    {"backfill-resumed", set(0, wholeRun(10, "b", "b")), refused, "changes no item"},
		"stopped early":   {"backfill-resumed", set(1, stoppedRun(0, "c")), refused, "not stopped between"},
		"stopped late":    {"backfill-resumed", set(1, stoppedRun(10, "c")), refused, "not stopped between"},
		"already whole":   {"backfill-resumed", set(1, stoppedRun(4, "b")), refused, "already as after"},
		"plant unseen":    {"backfill-resumed", set(4, changedItem("b")), refused, "does not change the digest"},
		"another end":     {"backfill-resumed", both(set(2, resumedRun(6, "c")), set(3, againRun("c"))), finding, "otherwise than a whole"},
		"began anew":      {"backfill-resumed", set(2, resumedRun(10, "b")), finding, "began anew"},
		"a second moves":  {"backfill-resumed", set(3, againRun("c")), finding, "second run changes"},
		"no whole":        {"backfill-resumed", drop(0), unchecked, gone},
		"no stopped":      {"backfill-resumed", drop(1), unchecked, gone},
		"no resumed":      {"backfill-resumed", drop(2), unchecked, gone},
		"no again":        {"backfill-resumed", drop(3), unchecked, gone},
		"no changed item": {"backfill-resumed", drop(4), unchecked, gone},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			all := goodShown()
			j := all[slices.IndexFunc(all, func(s side) bool { return s.judge == c.judge })]
			j.good, j.written = slices.Clone(j.good), maps.Clone(j.written)
			c.with(&j)
			v := judge(t, j, "test", "pass", j.good)
			if v.Answer != c.answer || c.answer != fine && !said(v, c.answer, c.why) {
				t.Errorf("%s: got %+v", name, v)
			}
		})
	}
}

// TestARunThatNamesAFileItLacksIsRefused: each key of these items that names a file of the run is read.
func TestARunThatNamesAFileItLacksIsRefused(t *testing.T) {
	t.Parallel()
	for _, j := range goodShown() {
		for name := range j.written {
			files := maps.Clone(j.written)
			delete(files, name)
			files["record.jsonl"] = recordText(side{good: j.good})
			runs, err := opened(t, joined(runFolder(t, "first", files)), nil)
			if err != nil || len(runs) != 1 || runs[0].Err == nil || !strings.Contains(runs[0].Err.Error(), "no output of that name") {
				t.Errorf("%s without %s: %+v, %v", j.judge, name, runs, err)
			}
		}
	}
}

// TestASurfaceFromAGeneratorThatFailedIsRefused: the old file a generator leaves reads as the committed one.
func TestASurfaceFromAGeneratorThatFailedIsRefused(t *testing.T) {
	t.Parallel()
	run, ask := heldRun(t, goodOf("surface-marks"))
	run.Run.Commands = []proof.RecordedCommand{
		wrote(0, "npm", []string{"run", "prove"}, "record.jsonl"), wrote(1, "npm", []string{"run", "soft"}, "made"),
	}
	if v := proof.HoldRecorded(run, ask); !said(v, proof.RecordRefused, "surface-written names did not exit 0") {
		t.Errorf("got %+v", v)
	}
}

// TestAHostileNameIsReadFromTheCommandThatWroteTheRecord: a file another command left is not what the test saw.
func TestAHostileNameIsReadFromTheCommandThatWroteTheRecord(t *testing.T) {
	t.Parallel()
	j := goodOf("safe-text")
	for _, other := range []string{"in", "out", "log"} {
		files := maps.Clone(j.written)
		files["record.jsonl"] = recordText(side{good: j.good})
		of := func(names []string) string {
			var out []string
			for _, n := range names {
				out = append(out, fmt.Sprintf(`{"name":%q,"size":%d,"sha256":%q}`, n, len(files[n]), digest.Hex([]byte(files[n]))))
			}
			return `{"tool":"shelf","version":"1.0.0","args":["list"],"exit":0,"env":{},"outputs":[` + strings.Join(out, ",") + `]}`
		}
		own := slices.DeleteFunc(slices.Sorted(maps.Keys(files)), func(n string) bool { return n == other })
		folder := map[string]string{proof.RunsDir + "/first/run.json": runOf(of(own), of([]string{other}))}
		for name, text := range files {
			folder[proof.RunsDir+"/first/"+name] = text
		}
		runs, err := opened(t, joined(folder), nil)
		if err != nil || len(runs) != 1 || runs[0].Err == nil ||
			!strings.Contains(runs[0].Err.Error(), "not an output of the command that wrote record.jsonl") {
			t.Errorf("%s from another command: %+v, %v", other, runs, err)
		}
	}
}
