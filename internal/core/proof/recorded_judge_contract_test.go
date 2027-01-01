package proof_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/digest"
)

func settingLine(setting, emitted, repeat, changed string) string {
	return fmt.Sprintf(`{"item":"setting-probe","setting":%q,"emitted":@%s,"repeat":@%s,"changed":@%s}`,
		setting, emitted, repeat, changed)
}

// committed is the catalogue a project has in git.
const committed = "GET /notes\n"

// catalogueLine names committed; routes and public are each the inside of a JSON list.
func catalogueLine(of, routes, public string) string {
	return fmt.Sprintf(`{"item":"catalogue","path":"api/routes.txt","digest":%q,"routes":[%s],"public":[%s]}`,
		digest.Prefixed([]byte(of)), routes, public)
}

const goodRoutes = `"GET /notes","POST /notes","GET /up"`

func regeneratedLine(output string) string {
	return fmt.Sprintf(`{"item":"regenerated","output":%q}`, output)
}

func refusalsLine(statuses string) string {
	return fmt.Sprintf(`{"item":"refusals","statuses":[%s]}`, statuses)
}

func shownLine(action string, status int) string {
	return fmt.Sprintf(`{"item":"shown-action","action":%q,"status":%d}`, action, status)
}

func hiddenLine(action, method, route string, status int) string {
	return fmt.Sprintf(`{"item":"hidden-action","action":%q,"method":%q,"route":%q,"status":%d}`,
		action, method, route, status)
}

func tried(item, method, route string, status int) string {
	return fmt.Sprintf(`{"item":%q,"method":%q,"route":%q,"status":%d}`, item, method, route, status)
}

func listenerLine(method, route, listener string, identities, status int) string {
	return fmt.Sprintf(`{"item":"listener-request","method":%q,"route":%q,"listener":%q,"identities":%d,"status":%d}`,
		method, route, listener, identities, status)
}

// served is what a caller counts of the catalogue of goodRoutes.
func served() proof.RecordFacts {
	return proof.RecordFacts{Files: []proof.RecordedFile{{Path: "api/routes.txt", Digest: digest.Prefixed([]byte(committed))}}}
}

func listLine(route string, status int, allowed, hidden, returned string) string {
	return fmt.Sprintf(`{"item":"list","method":"GET","route":%q,"status":%d,"allowed":[%s],"hidden":[%s],"returned":[%s]}`,
		route, status, allowed, hidden, returned)
}

func readLine(id string, status int) string {
	return fmt.Sprintf(`{"item":"single-read","id":%q,"status":%d}`, id, status)
}

func refusalLine(state string, status int, body string) string {
	return fmt.Sprintf(`{"item":"refusal","method":"GET","route":"/notes/{id}","state":%q,"status":%d,"body":@%s}`,
		state, status, body)
}

func identityLine(keys string) string { return fmt.Sprintf(`{"item":"identity","keys":[%s]}`, keys) }

func outboundLine(headers string) string {
	return fmt.Sprintf(`{"item":"outbound","headers":[%s]}`, headers)
}

func sourceLine(headers string) string {
	return fmt.Sprintf(`{"item":"identity-source","identity_headers":[%s]}`, headers)
}

const described = "openapi: 3.1.0\n"

func contractLine(of string) string {
	return fmt.Sprintf(`{"item":"contract","path":"api/openapi.yaml","digest":%q}`, digest.Prefixed([]byte(of)))
}

func declaredLine(operation, statuses string) string {
	return fmt.Sprintf(`{"item":"declared","operation":%q,"statuses":[%s]}`, operation, statuses)
}

func answeredLine(operation string, status int) string {
	return fmt.Sprintf(`{"item":"answered","operation":%q,"status":%d}`, operation, status)
}

func upLine(liveness, readiness int) string {
	return fmt.Sprintf(`{"item":"up","liveness":%d,"readiness":%d}`, liveness, readiness)
}

func brokenLine(dependency string, liveness, readiness int) string {
	return fmt.Sprintf(`{"item":"broken","dependency":%q,"liveness":%d,"readiness":%d}`, dependency, liveness, readiness)
}

// goodContract is one good side of each judge of a contract that reads a record alone.
func goodContract() []side {
	public := catalogueLine(committed, goodRoutes, `"GET /up"`)
	return []side{
		{judge: "setting-observed", good: []string{
			settingLine("limit", "a", "a", "b"), settingLine("color", "c", "c", "d"),
		}},
		{judge: "hidden-refused", facts: served(), good: []string{
			public, refusalsLine(`"401","403"`),
			shownLine("add", 201), shownLine("list", 200),
			hiddenLine("add", "POST", "/notes", 403), hiddenLine("list", "GET", "/notes", 401),
		}},
		{judge: "unvouched-refused", facts: served(), good: []string{
			public, refusalsLine(`"401","403"`),
			tried("unvouched", "GET", "/notes", 401), tried("unvouched", "POST", "/notes", 403),
			tried("uncatalogued", "GET", "/none", 401), listenerLine("GET", "/notes", "own", 1, 200),
		}},
		{judge: "hidden-stays-hidden", good: []string{
			listLine("/notes", 200, `"n1"`, `"n2"`, `"n1"`), readLine("n1", 200), readLine("n2", 404),
			refusalLine("there", 404, "a"), refusalLine("gone", 404, "a"),
		}},
		{judge: "identity-at-the-edge", good: []string{
			listenerLine("GET", "/notes", "own", 0, 401), listenerLine("GET", "/notes", "own", 1, 200),
			listenerLine("GET", "/notes", "other", 1, 403), listenerLine("GET", "/notes", "own", 2, 400),
			identityLine(`"person","roles"`), outboundLine(`"accept"`), sourceLine(`"x-user"`),
		}},
		{judge: "declared-status", facts: proof.RecordFacts{Files: []proof.RecordedFile{
			{Path: "api/openapi.yaml", Digest: digest.Prefixed([]byte(described))},
		}}, good: []string{
			contractLine(described), declaredLine("add", `"201","4XX"`), declaredLine("list", `"200"`),
			answeredLine("add", 201), answeredLine("add", 422), answeredLine("list", 200),
		}},
		{judge: "liveness-apart", good: []string{upLine(200, 200), brokenLine("store", 200, 503)}},
	}
}

// goodRegenerated is the good side of the judge that reads the generator's file beside its record.
func goodRegenerated() []side {
	return []side{{judge: "catalogue-regenerated", good: []string{
		catalogueLine(committed, goodRoutes, `"GET /up"`), regeneratedLine("routes.out"),
	}}}
}

// goodFresh is the good side of the judge that holds a list of generated files.
func goodFresh() []side {
	return []side{{judge: "generated-fresh", good: []string{generatedLine("gen/a.txt", "routes.out")}}}
}

// openWritten opens a run that holds the items and the generator's file.
func openWritten(t *testing.T, items []string, written string) proof.OpenedRun {
	t.Helper()
	runs, err := opened(t, joined(runFolder(t, "first", map[string]string{
		"record.jsonl": recordText(side{good: items}), "routes.out": written,
	})), nil)
	if err != nil || len(runs) != 1 {
		t.Fatalf("got %d runs and %v", len(runs), err)
	}
	return runs[0]
}

// judgeWritten judges that run, the committed catalogue being committed.
func judgeWritten(t *testing.T, items []string, written string) (proof.RecordVerdict, error) {
	t.Helper()
	run := openWritten(t, items, written)
	if run.Err != nil {
		return proof.RecordVerdict{}, run.Err
	}
	v, _ := proof.JudgeRecorded("catalogue-regenerated", run.Record, served())
	return v, nil
}

// TestAJudgeOfACatalogueReadsWhatItsGeneratorWrote holds the committed catalogue to the generator's file of the run.
//
// Risk: a catalogue that lags its code passes, or one that nothing generated.
func TestAJudgeOfACatalogueReadsWhatItsGeneratorWrote(t *testing.T) {
	t.Parallel()
	good := goodRegenerated()[0].good
	if v, err := judgeWritten(t, good, committed); err != nil || v.Answer != proof.RecordNothingFound || len(v.Parts) > 0 {
		t.Errorf("the good side: %+v, %v", v, err)
	}
	for name, c := range map[string]struct {
		items   []string
		written string
		answer  proof.RecordAnswer
		why     string
	}{
		"another catalogue written": {good, committed + "PUT /notes\n", proof.RecordFinding, "writes another file than the committed one"},
		"nothing written":           {good, "", proof.RecordNotChecked, "output is empty"},
		"a digest not the file's": {[]string{catalogueLine("old\n", goodRoutes, ""), good[1]}, "old\n",
			proof.RecordRefused, "not the file's"},
		"a public route not a route": {[]string{catalogueLine(committed, goodRoutes, `"GET /other"`), good[1]}, committed,
			proof.RecordRefused, "not among the routes"},
		"no catalogue":   {good[1:], committed, proof.RecordNotChecked, "a needed item is missing"},
		"no regenerated": {good[:1], committed, proof.RecordNotChecked, "a needed item is missing"},
	} {
		if v, err := judgeWritten(t, c.items, c.written); err != nil || !said(v, c.answer, c.why) {
			t.Errorf("%s: got %+v, %v, want %d: %s", name, v, err, c.answer, c.why)
		}
	}
	empty := openWritten(t, []string{catalogueLine("", goodRoutes, ""), good[1]}, "")
	if empty.Err != nil {
		t.Fatal(empty.Err)
	}
	facts := proof.RecordFacts{Files: []proof.RecordedFile{{Path: "api/routes.txt", Digest: digest.Prefixed(nil)}}}
	if v, _ := proof.JudgeRecorded("catalogue-regenerated", empty.Record, facts); v.Answer != proof.RecordNotChecked ||
		!said(v, proof.RecordNotChecked, "output is empty") {
		t.Errorf("both empty: got %+v, want it not checked", v)
	}
	for _, output := range []string{"gone.out", "record.jsonl"} {
		_, err := judgeWritten(t, []string{good[0], regeneratedLine(output)}, committed)
		if err == nil || !strings.Contains(err.Error(), "no output of that name") {
			t.Errorf("an output named %s: got %v, want it refused", output, err)
		}
	}
}

// TestACatalogueIsNotHeldToAFailedGenerator holds a run of two commands, the second having left the committed bytes.
//
// Risk: a generator that fails and leaves the old file reads as one that writes the committed catalogue.
func TestACatalogueIsNotHeldToAFailedGenerator(t *testing.T) {
	t.Parallel()
	words := []string{"npm", "run", "prove"}
	for exit, want := range map[int64]proof.RecordAnswer{0: proof.RecordNothingFound, 1: proof.RecordRefused} {
		run := openWritten(t, goodRegenerated()[0].good, committed)
		if run.Err != nil {
			t.Fatal(run.Err)
		}
		run.Run.Tree = madeOf()
		run.Run.Commands = []proof.RecordedCommand{
			wrote(0, words[0], words[1:], "record.jsonl"), wrote(exit, "routes", nil, "routes.out"),
		}
		v := proof.HoldRecorded(run, proof.RecordedAsk{
			Judge: "catalogue-regenerated", Words: words, Commit: madeAt(), Tree: madeOf(), Beside: new(int), Facts: served(),
		})
		if v.Answer != want || want == proof.RecordRefused && !said(v, want, "regenerated names did not exit 0") {
			t.Errorf("the generator exits %d: got %+v, want %d", exit, v, want)
		}
	}
}

// TestAJudgeOfAContractSaysEachNumberBesideItsAnswer changes a good side so that one number is not none.
//
// Risk: what a judge left uncompared goes unsaid, and the answer reads as if it had covered all of it.
func TestAJudgeOfAContractSaysEachNumberBesideItsAnswer(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		judge string
		with  func([]string) []string
		why   string
		item  string
		count int64
	}{
		"any status": {"declared-status", func(l []string) []string {
			l[2] = declaredLine("list", `"default"`)
			return append(l, declaredLine("drop", `"default"`))
		}, "operations that declare any status", "declared", 2},
		"nothing answered": {"declared-status", func(l []string) []string {
			return append(l, declaredLine("drop", `"204"`), declaredLine("wipe", `"204"`))
		}, "declared operations that nothing answered", "declared", 2},
		"never returned": {"hidden-stays-hidden", func(l []string) []string {
			l[0] = listLine("/notes", 200, `"n1","n3","n4"`, `"n2"`, `"n1"`)
			return l
		}, "allowed labels that no list returned", "list", 2},
		"no identity read": {"identity-at-the-edge", func(l []string) []string {
			return append(l, listenerLine("GET", "/up", "own", 0, 200))
		}, "routes that show no identity read", "listener-request", 1},
		"one state alone": {"hidden-stays-hidden", func(l []string) []string {
			return append(l, `{"item":"refusal","method":"GET","route":"/other","state":"there","status":404,"body":@a}`)
		}, "routes refused in one state alone", "refusal", 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			all := goodContract()
			j := all[slices.IndexFunc(all, func(s side) bool { return s.judge == c.judge })]
			j.good = c.with(j.good)
			v := judge(t, j, "test", "pass", j.good)
			if !slices.ContainsFunc(v.Uncompared, func(p proof.RecordPart) bool {
				return p.Why == c.why && p.Item == c.item && p.Count == c.count
			}) {
				t.Errorf("got %+v, want %d %s", v, c.count, c.why)
			}
		})
	}
}

// TestAJudgeOfAContractSaysWhatItTookOnTheRunsWord holds each judge to say the value the project names nowhere.
//
// Risk: a list the run made up reads as one that was checked.
func TestAJudgeOfAContractSaysWhatItTookOnTheRunsWord(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ judge, item, what string }{
		"refusals, hidden":    {"hidden-refused", "refusals", "statuses"},
		"refusals, unvouched": {"unvouched-refused", "refusals", "statuses"},
		"public, hidden":      {"hidden-refused", "catalogue", "public"},
		"public, unvouched":   {"unvouched-refused", "catalogue", "public"},
		"declared statuses":   {"declared-status", "declared", "statuses"},
		"identity headers":    {"identity-at-the-edge", "identity-source", "identity_headers"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			all := goodContract()
			j := all[slices.IndexFunc(all, func(s side) bool { return s.judge == c.judge })]
			v := judge(t, j, "test", "pass", j.good)
			if !slices.ContainsFunc(v.Own, func(p proof.RecordPart) bool { return p.Item == c.item && p.Why == c.what }) {
				t.Errorf("got %+v, want %s of %s said", v.Own, c.what, c.item)
			}
		})
	}
}

// TestAJudgeOfAContractIsHeldToEachRow changes a good side at one place each.
//
// Risk: a setting no check sees reads as one that is observed.
func TestAJudgeOfAContractIsHeldToEachRow(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		judge  string
		items  []string
		answer proof.RecordAnswer
		why    string
	}{
		"changed, nothing moved": {"setting-observed", []string{settingLine("limit", "a", "a", "a")},
			proof.RecordFinding, "changed nothing"},
		"two answers": {"setting-observed", []string{settingLine("limit", "a", "b", "c")},
			proof.RecordNotChecked, "the same twice"},
		"a finding beside one not shown": {"setting-observed",
			[]string{settingLine("limit", "a", "b", "c"), settingLine("color", "a", "a", "a")},
			proof.RecordFinding, "changed nothing"},
	} {
		j := side{judge: c.judge, good: c.items}
		if v := judge(t, j, "test", "pass", j.good); !said(v, c.answer, c.why) || v.Answer != c.answer {
			t.Errorf("%s: got %+v, want %d: %s", name, v, c.answer, c.why)
		}
	}
	all := goodContract()
	at := slices.IndexFunc(all, func(s side) bool { return s.judge == "setting-observed" })
	v := judge(t, all[at], "test", "pass", all[at].good)
	if len(v.Uncompared) != 1 || v.Uncompared[0].Count != 2 || v.Uncompared[0].Why != "items judged" {
		t.Errorf("got %+v, want 2 items said", v.Uncompared)
	}
	open := all[slices.IndexFunc(all, func(s side) bool { return s.judge == "declared-status" })]
	open.good[2] = declaredLine("list", `"default"`)
	v = judge(t, open, "test", "pass", open.good)
	if !slices.ContainsFunc(v.Uncompared, func(p proof.RecordPart) bool { return p.Why == "items judged" && p.Count == 2 }) {
		t.Errorf("got %+v, want the 2 answers of the strict operation said", v.Uncompared)
	}
}

// TestAJudgeOfARefusalIsHeldToEachRow changes the good side of each judge of a refusal at one place each.
//
// Risk: a server that lets a request through, or refuses everything, reads as one that holds its gate.
func TestAJudgeOfARefusalIsHeldToEachRow(t *testing.T) {
	t.Parallel()
	const fine, finding, unchecked, refused = proof.RecordNothingFound, proof.RecordFinding, proof.RecordNotChecked, proof.RecordRefused
	set := func(at int, with string) func([]string) []string {
		return func(l []string) []string { l[at] = with; return l }
	}
	drop := func(at int) func([]string) []string {
		return func(l []string) []string { return slices.Delete(l, at, at+1) }
	}
	add := func(with string) func([]string) []string {
		return func(l []string) []string { return append(l, with) }
	}
	// admin is requests of a second route, beside the good one.
	admin := func(listener string, identities, status int) func([]string) []string {
		return add(listenerLine("GET", "/admin", listener, identities, status))
	}
	reading := func(then func([]string) []string) func([]string) []string {
		return func(l []string) []string { return then(admin("own", 1, 200)(admin("own", 0, 401)(l))) }
	}
	writing := catalogueLine(committed, goodRoutes, `"GET /up","POST /notes"`)
	for name, c := range map[string]struct {
		judge  string
		with   func([]string) []string
		answer proof.RecordAnswer
		why    string
		count  int64
	}{
		"hidden, answered":         {"hidden-refused", set(4, hiddenLine("add", "POST", "/notes", 201)), finding, "was not refused", 201},
		"hidden, another refusal":  {"hidden-refused", set(4, hiddenLine("add", "POST", "/notes", 404)), finding, "was not refused", 404},
		"hidden, the server erred": {"hidden-refused", set(4, hiddenLine("add", "POST", "/notes", 500)), unchecked, "the server erred", 0},
		"not shown":                {"hidden-refused", drop(2), unchecked, "not tried where it is shown", 0},
		"shown, refused":           {"hidden-refused", set(2, shownLine("add", 403)), unchecked, "not answered where it is shown", 0},
		"shown, not found":         {"hidden-refused", set(2, shownLine("add", 404)), unchecked, "not answered where it is shown", 0},
		"a gated route not hidden": {"hidden-refused", drop(5), unchecked, "not tried", 1},
		"a success as a refusal":   {"hidden-refused", set(1, refusalsLine(`"200","401","403"`)), finding, "refuses nothing", 0},
		"an error as a refusal":    {"hidden-refused", set(1, refusalsLine(`"401","403","503"`)), finding, "refuses nothing", 0},
		"hidden, not catalogued":   {"hidden-refused", add(hiddenLine("x", "PUT", "/notes", 403)), refused, "not in the catalogue", 0},

		"unvouched, answered":       {"unvouched-refused", set(2, tried("unvouched", "GET", "/notes", 200)), finding, "was not refused", 200},
		"uncatalogued, answered":    {"unvouched-refused", set(4, tried("uncatalogued", "GET", "/none", 404)), finding, "was not refused", 404},
		"a public route that moves": {"unvouched-refused", set(0, writing), finding, "writes is public", 0},
		"a gated route left out":    {"unvouched-refused", drop(3), unchecked, "not tried", 1},
		"nothing vouched answered":  {"unvouched-refused", set(5, listenerLine("GET", "/notes", "own", 1, 401)), unchecked, "no vouched request", 0},
		"vouched on another":        {"unvouched-refused", set(5, listenerLine("GET", "/notes", "other", 1, 200)), unchecked, "no vouched request", 0},
		"vouched on a public route": {"unvouched-refused", set(5, listenerLine("GET", "/up", "own", 1, 200)), unchecked, "no vouched request", 0},
		"a public route, answered":  {"unvouched-refused", add(tried("unvouched", "GET", "/up", 200)), fine, "", 0},
		"unvouched, not catalogued": {"unvouched-refused", add(tried("unvouched", "PUT", "/notes", 401)), refused, "not in the catalogue", 0},

		"a list not answered":      {"hidden-stays-hidden", set(0, listLine("/notes", 204, `"n1"`, `"n2"`, `"n1"`)), finding, "was not answered", 204},
		"a hidden one listed":      {"hidden-stays-hidden", set(0, listLine("/notes", 200, `"n1"`, `"n2"`, `"n1","n2"`)), finding, "not allowed", 0},
		"nothing listed":           {"hidden-stays-hidden", set(0, listLine("/notes", 200, `"n1"`, `"n2"`, "")), unchecked, "returns anything", 0},
		"both allowed and hidden":  {"hidden-stays-hidden", set(0, listLine("/notes", 200, `"n1","n2"`, `"n2"`, `"n1"`)), refused, "both allowed and hidden", 0},
		"a hidden one found":       {"hidden-stays-hidden", set(2, readLine("n2", 403)), finding, "not there", 403},
		"no allowed one read":      {"hidden-stays-hidden", set(1, readLine("n1", 500)), unchecked, "no allowed item", 0},
		"no hidden one read":       {"hidden-stays-hidden", drop(2), unchecked, "no hidden item", 0},
		"an id in no list":         {"hidden-stays-hidden", add(readLine("n9", 404)), refused, "in no list", 0},
		"a refusal that serves":    {"hidden-stays-hidden", set(4, refusalLine("gone", 200, "a")), finding, "no client's error", 200},
		"refusals of another body": {"hidden-stays-hidden", set(4, refusalLine("gone", 404, "b")), finding, "differ", 0},
		"one state alone":          {"hidden-stays-hidden", drop(4), unchecked, "two states", 0},

		"taken elsewhere, not tried with two": {"identity-at-the-edge", reading(admin("other", 1, 200)), finding, "must not be taken", 200},
		"two taken, not tried elsewhere":      {"identity-at-the-edge", reading(admin("own", 2, 200)), finding, "must not be taken", 200},
		"a route tried in part":               {"identity-at-the-edge", reading(func(l []string) []string { return l }), unchecked, "was not tried on another", 1},
		"no identity, on another listener":    {"identity-at-the-edge", add(listenerLine("GET", "/notes", "other", 0, 200)), fine, "", 0},

		"taken on another listener": {"identity-at-the-edge", set(2, listenerLine("GET", "/notes", "other", 1, 200)), finding, "must not be taken", 200},
		"two identities taken":      {"identity-at-the-edge", set(3, listenerLine("GET", "/notes", "own", 2, 500)), finding, "must not be taken", 500},
		"none answered":             {"identity-at-the-edge", set(0, listenerLine("GET", "/notes", "own", 0, 200)), unchecked, "in each way", 0},
		"no other listener":         {"identity-at-the-edge", drop(2), unchecked, "in each way", 0},
		"another key":               {"identity-at-the-edge", set(4, identityLine(`"person","email"`)), finding, "another key", 0},
		"a header sent on":          {"identity-at-the-edge", set(5, outboundLine(`"accept","X-User"`)), finding, "is sent on", 0},

		"a catalogued route called uncatalogued": {"unvouched-refused", add(tried("uncatalogued", "GET", "/notes", 401)), refused, "is in the catalogue", 0},
		"another listener with no identity":      {"identity-at-the-edge", set(2, listenerLine("GET", "/notes", "other", 0, 401)), unchecked, "in each way", 0},
		"two identities elsewhere alone":         {"identity-at-the-edge", set(3, listenerLine("GET", "/notes", "other", 2, 401)), unchecked, "in each way", 0},
		"no header sent on at all":               {"identity-at-the-edge", set(5, outboundLine("")), unchecked, "held a header", 0},
		"only the open one answered": {"declared-status", func(l []string) []string {
			l[1] = declaredLine("add", `"default"`)
			return l[:5]
		}, unchecked, "declares its statuses", 0},

		"a status not declared": {"declared-status", set(5, answeredLine("list", 404)), finding, "does not declare", 404},
		"a class not declared":  {"declared-status", set(4, answeredLine("add", 500)), finding, "does not declare", 500},
		"any status declared":   {"declared-status", set(2, declaredLine("list", `"200","default"`)), fine, "", 0},
		"every operation open": {"declared-status", func(l []string) []string {
			l[1], l[2] = declaredLine("add", `"default"`), declaredLine("list", `"default"`)
			return l
		}, unchecked, "declares any status", 0},
		"an undeclared one":     {"declared-status", add(answeredLine("drop", 200)), refused, "no operation of that name", 0},
		"another contract":      {"declared-status", set(0, contractLine("old")), refused, "not the file's", 0},
		"no contract":           {"declared-status", drop(0), refused, "no contract declares it", 0},
		"not up before":         {"liveness-apart", set(0, upLine(200, 503)), unchecked, "did not answer as up", 0},
		"not alive once broken": {"liveness-apart", set(1, brokenLine("store", 500, 503)), finding, "being alive", 500},
		"ready once broken":     {"liveness-apart", set(1, brokenLine("store", 200, 204)), finding, "service ready", 204},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			all := goodContract()
			j := all[slices.IndexFunc(all, func(s side) bool { return s.judge == c.judge })]
			j.good = c.with(j.good)
			v := judge(t, j, "test", "pass", j.good)
			if c.answer == fine {
				if v.Answer != fine || len(v.Parts) > 0 {
					t.Errorf("got %+v, want nothing found", v)
				}
				return
			}
			if !slices.ContainsFunc(v.Parts, func(p proof.RecordPart) bool {
				return p.Answer == c.answer && strings.Contains(p.Why, c.why) && p.Count == c.count
			}) || v.Answer != c.answer {
				t.Errorf("got %+v, want %d: %s, %d", v, c.answer, c.why, c.count)
			}
		})
	}
}

// TestAValueOfAContractThatIsNotOfTheFormIsRefused reads an item with one value outside what the form takes.
//
// Risk: a name, an address or a text nobody bounded passes into a record.
func TestAValueOfAContractThatIsNotOfTheFormIsRefused(t *testing.T) {
	t.Parallel()
	probe := func(route, method string) string {
		return fmt.Sprintf(`{"item":"probe","from":"own","method":%q,"route":%q,"status":200}`, method, route)
	}
	long := strings.Repeat("a", 129)
	for name, c := range map[string]struct{ item, why string }{
		"a label with a space":  {settingLine("a b", "a", "a", "b"), "not a label"},
		"a label too long":      {settingLine(long, "a", "a", "b"), "not a label"},
		"an empty label":        {settingLine("", "a", "a", "b"), "not a label"},
		"a route with a query":  {probe("/a?b", "GET"), "holds a query"},
		"a route with no slash": {probe("a", "GET"), "begins with /"},
		"a route too long":      {probe("/"+strings.Repeat("a", 512), "GET"), "at most 512"},
		"a route with a space":  {probe("/a b", "GET"), "printable ASCII"},
		"a route with a part":   {probe("/a#b", "GET"), "more than a path"},
		"a route with a host":   {probe("/ab://c", "GET"), "more than a path"},
		"a route with a name":   {probe("/a@x", "GET"), "more than a path"},
		"a method nobody has":   {probe("/a", "get"), "not one of"},
		"no route":              {catalogueLine(committed, "", ""), "holds fewer than 1"},
		"a route twice":         {catalogueLine(committed, `"GET /a","GET /a"`, ""), "there already"},
		"a route of no method":  {catalogueLine(committed, `"/a"`, ""), "one space and a route"},
		"a route of two spaces": {catalogueLine(committed, `"GET  /a"`, ""), "one space and a route"},
		"a public of no method": {catalogueLine(committed, goodRoutes, `"FETCH /a"`), "one space and a route"},
		"no status refuses":     {refusalsLine(""), "holds fewer than 1"},
		"a status of words":     {refusalsLine(`"4XX"`), "three digits"},
		"a status with a sign":  {refusalsLine(`"+401"`), "three digits"},
		"a status too low":      {shownLine("a", 99), "not from 100 to 599"},
		"too many identities":   {listenerLine("GET", "/a", "own", 17, 200), "not from 0 to 16"},
		"a third listener":      {listenerLine("GET", "/a", "else", 1, 200), "not one of"},
		"a header with a colon": {outboundLine(`"x-user:"`), "not a header's name"},
		"no identity header":    {sourceLine(""), "holds fewer than 1"},
		"a class that is none":  {declaredLine("a", `"6XX"`), "digit and XX"},
		"a dependency with dot": {brokenLine("a.b", 200, 503), "not a label"},
		"a list of another method": {
			strings.Replace(listLine("/a", 200, "", "", ""), `"GET"`, `"POST"`, 1), "not one of",
		},
	} {
		text := recordText(side{good: []string{c.item}})
		if _, err := proof.ReadRecord("acme", []byte(text)); err == nil || !strings.Contains(err.Error(), c.why) {
			t.Errorf("%s: got %v, want %q", name, err, c.why)
		}
	}
	twice := side{good: []string{settingLine("limit", "a", "a", "b"), settingLine("limit", "a", "a", "b")}}
	if _, err := proof.ReadRecord("acme", []byte(recordText(twice))); err == nil || !strings.Contains(err.Error(), "a second item") {
		t.Errorf("one setting twice: got %v", err)
	}
}

func generatedLine(path, output string) string {
	return fmt.Sprintf(`{"item":"generated","path":%q,"output":%q}`, path, output)
}

// TestAListOfGeneratedFilesIsHeldEachToItsGenerator holds each committed file of a list to what its generator wrote.
//
// Risk: one file of several lags, is not committed, or stands as a failed generator left it, and the run passes.
func TestAListOfGeneratedFilesIsHeldEachToItsGenerator(t *testing.T) {
	t.Parallel()
	facts := proof.RecordFacts{Files: []proof.RecordedFile{
		{Path: "gen/a.txt", Digest: digest.Prefixed([]byte("a\n"))}, {Path: "gen/b.txt", Digest: digest.Prefixed([]byte("b\n"))},
	}}
	both := []string{generatedLine("gen/a.txt", "a.out"), generatedLine("gen/b.txt", "b.out")}
	words := []string{"task", "generate"}
	for name, c := range map[string]struct {
		items  []string
		b      string
		exit   int64
		answer proof.RecordAnswer
		why    string
	}{
		"as committed":        {items: both, b: "b\n", answer: proof.RecordNothingFound},
		"a file that differs": {items: both, b: "other\n", answer: proof.RecordFinding, why: "writes another file than the committed one"},
		"a file that is gone": {items: both, b: "b\n", answer: proof.RecordFinding, why: "is no committed file"},
		"a new file git does not track": {
			items: []string{both[0], generatedLine("gen/new.txt", "b.out")}, b: "b\n", answer: proof.RecordFinding, why: "is no committed file",
		},
		"a generator that failed": {items: both, b: "b\n", exit: 1, answer: proof.RecordRefused, why: "did not exit 0"},
		"nothing written":         {items: both, answer: proof.RecordNotChecked, why: "output is empty"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			runs, err := opened(t, joined(runFolder(t, "first", map[string]string{
				"record.jsonl": recordText(side{good: c.items}), "a.out": "a\n", "b.out": c.b,
			})), nil)
			if err != nil || len(runs) != 1 || runs[0].Err != nil {
				t.Fatalf("got %+v and %v", runs, err)
			}
			run := runs[0]
			run.Run.Tree = madeOf()
			run.Run.Commands = []proof.RecordedCommand{
				wrote(0, words[0], words[1:], "record.jsonl"), wrote(0, "gen", nil, "a.out"), wrote(c.exit, "gen", nil, "b.out"),
			}
			held := facts
			if name == "a file that is gone" {
				held.Files = held.Files[:1]
			}
			v := proof.HoldRecorded(run, proof.RecordedAsk{
				Judge: "generated-fresh", Words: words, Commit: madeAt(), Tree: madeOf(), Beside: new(int), Facts: held,
			})
			if v.Answer != c.answer || c.why != "" && !said(v, c.answer, c.why) {
				t.Errorf("got %+v, want %d: %s", v, c.answer, c.why)
			}
		})
	}
}

// TestNeitherJudgeOfGeneratedFilesTakesTheOthersRecord holds the two judges apart.
//
// Risk: a list that names any file stands in for the catalogue of routes, which is then never compared.
func TestNeitherJudgeOfGeneratedFilesTakesTheOthersRecord(t *testing.T) {
	t.Parallel()
	for judgeName, items := range map[string][]string{
		"catalogue-regenerated": {generatedLine("gen/a.txt", "routes.out")},
		"generated-fresh":       goodRegenerated()[0].good,
	} {
		run := openWritten(t, items, committed)
		if run.Err != nil {
			t.Fatal(run.Err)
		}
		v, ok := proof.JudgeRecorded(judgeName, run.Record, served())
		if !ok || v.Answer != proof.RecordNotChecked || !said(v, proof.RecordNotChecked, "a needed item is missing") {
			t.Errorf("%s: got %+v and %v", judgeName, v, ok)
		}
	}
}
