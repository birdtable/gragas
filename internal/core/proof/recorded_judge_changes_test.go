package proof_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

// edit is one change of one line of a judge's good side, and what the judge then has to say.
type edit struct {
	judge    string
	old, new string
	answer   proof.RecordAnswer
	why      string
}

const (
	refusal = proof.RecordRefused
	finding = proof.RecordFinding
	green   = proof.RecordNothingFound
	open    = proof.RecordNotChecked
)

func storeEdits() []edit {
	return []edit{
		{"atomic-write", `"new":@b`, `"new":@a`, refusal, "the same"},
		{"atomic-write", `"renamed","target":@b`, `"renamed","target":@c`, finding, "neither"},
		{"atomic-write", `"renamed","target":@b`, `"renamed","target":@a`, green, ""},
		{"atomic-write", `"temp-created","target":@a`, `"temp-created","target":@b`, finding, "before the rename"},
		{"atomic-write", `"folder-flushed","target":@b`, `"folder-flushed","target":@a`, finding, "after the folder"},
		{"atomic-write", `{"item":"crash","after":"renamed","target":@b}`, filler, open, "after renamed"},
		{"atomic-write", `"made":1`, `"made":0`, refusal, "no temp file"},
		{"atomic-write", `"target":@a,"temps"`, `"target":@b,"temps"`, finding, "changed the target"},
		{"atomic-write", `"temps":0`, `"temps":1`, finding, "left temp files"},
		{"atomic-write", `"writers":8,"names":8`, `"writers":1,"names":1`, refusal, "two writers"},
		{"atomic-write", `"names":8`, `"names":9`, refusal, "more temp names"},
		{"atomic-write", `"names":8`, `"names":7`, finding, "one temp name"},
		{"open-place", `"local","plain":true,"outcome":"opened"`, `"local","plain":true,"outcome":"refused"`, refusal, "local"},
		{"open-place", `"fuse","plain":true`, `"fuse","plain":false`, refusal, "ordinary file"},
		{"open-place", `"outcome":"refused"`, `"outcome":"failed"`, refusal, "another error"},
		{"open-place", `"outcome":"refused"`, `"outcome":"opened"`, finding, "does not hold"},
		{"open-place", `"needs":"log","on":"local"`, `"needs":"lock","on":"local"`, open, "log on local"},
		{"compare-write", `"applied"`, `"conflict"`, refusal, "did not apply"},
		{"compare-write", `"state":@a`, `"state":@b`, refusal, "changed nothing"},
		{"compare-write", `"would":@c`, `"would":@b`, refusal, "told from"},
		{"compare-write", `"conflict"`, `"not-found"`, finding, "not a conflict"},
		{"compare-write", `"would":@c,"state":@b`, `"would":@c,"state":@c`, finding, "changed what is stored"},
		{"compare-write", `"not-found"`, `"applied"`, finding, "not not-found"},
		{"compare-write", `"seeded","mutation":"rename"`, `"seeded","mutation":"move"`, open, "missing"},
		{"crash-restart", `"file":@4`, `"file":@3`, refusal, "workload file"},
		{"crash-restart", `"at":9`, `"at":3`, refusal, "one operation"},
		{"crash-restart", `"at":9`, `"at":13`, refusal, "outside"},
		{"crash-restart", `"at":3`, `"at":0`, refusal, "outside"},
		{"crash-restart", `"asserted":4`, `"asserted":0`, refusal, "nothing was asserted"},
		{"crash-restart", `"planted-fault","broken":1`, `"planted-fault","broken":0`, refusal, "planted fault"},
		{"crash-restart", `"restarted":true`, `"restarted":false`, finding, "did not restart"},
		{"crash-restart", `"restarted":true,"asserted":4`, `"restarted":false,"asserted":0`, finding, "did not restart"},
		{"crash-restart", `"broken":0`, `"broken":1`, finding, "did not hold"},
		{"restore", `"ok"`, `"not-run"`, refusal, "did not run"},
		{"restore", `"ok"`, `"faults"`, finding, "has faults"},
		{"restore", `"rows":120`, `"rows":99`, finding, "least"},
		{"restore", `"rows":120`, `"rows":118`, finding, "count of the source"},
		{"restore", `"source","store":"parcels"`, `"source","store":"depots"`, open, "missing"},
	}
}

func otherEdits() []edit {
	return []edit{
		{"schema", `"tables":0`, `"tables":1`, refusal, "not empty"},
		{"schema", `"tables":2`, `"tables":0`, refusal, "no table"},
		{"schema", `"file":@2`, `"file":@1`, refusal, "another digest"},
		{"schema", `"db/0002.sql"`, `"db/0009.sql"`, refusal, "did not run"},
		{"schema", `"file":@3`, `"file":@4`, refusal, "not the project's file"},
		{"schema", `"planted":1`, `"planted":0`, refusal, "no planted fault"},
		{"schema", `"rows":0`, `"rows":1`, finding, "faults found"},
		{"migration-lock", `"held":true`, `"held":false`, refusal, "no lock"},
		{"migration-lock", `"lock-timeout"`, `"other"`, refusal, "another reason"},
		{"migration-lock", `"applied"`, `"lock-timeout"`, refusal, "did not apply"},
		{"migration-lock", `"lock_timeout":4000`, `"lock_timeout":0`, finding, "no lock timeout"},
		{"migration-lock", `"statement_timeout":60000`, `"statement_timeout":0`, finding, "statement timeout"},
		{"migration-lock", `"lock-timeout"`, `"waiting"`, finding, "did not give up"},
		{"migration-lock", `"lock-timeout"`, `"applied"`, finding, "did not give up"},
		{"migration-lock", `"lock-timeout"`, `"statement-timeout"`, green, ""},
		{"store-port", `"sessions":8`, `"sessions":1`, refusal, "two sessions"},
		{"store-port", `"wrote":400,"found":400`, `"wrote":0,"found":0`, refusal, "nothing was written"},
		{"store-port", `"conflicts":1`, `"conflicts":0`, refusal, "no conflict"},
		{"store-port", `"version":40200`, `"version":40199`, finding, "under the floor"},
		{"store-port", `"found":400`, `"found":399`, finding, "not what was found"},
		{"store-port", `"landed":true`, `"landed":false`, finding, "did not land"},
		{"store-port", `"got":@b`, `"got":@c`, finding, "port promises"},
		{"origin-writes", `"status":204`, `"status":403`, refusal, "own origin"},
		{"origin-writes", `"status":403`, `"status":200`, finding, "not refused"},
		{"origin-writes", `"status":403`, `"status":500`, finding, "not refused"},
		{"origin-writes", `"same-site","method":"POST"`, `"same-site","method":"PUT"`, open, "from same-site"},
		{"twice-delivered", `"taken":1`, `"taken":0`, refusal, "once"},
		{"twice-delivered", `"taken":2`, `"taken":1`, refusal, "twice"},
		{"twice-delivered", `"state":@a`, `"state":@b`, refusal, "changed nothing"},
		{"twice-delivered", `"message":"m","taken":2`, `"message":"n","taken":2`, refusal, "another message"},
		{"twice-delivered", `"state":@b,"message":"m","taken":2`, `"state":@c,"message":"m","taken":2`, finding, "changed the state"},
		{"selection", `"changed":["a.go"],`, `"changed":[],`, refusal, "git counts"},
		{"selection", `"changed":["a.go","zz"]`, `"changed":["a.go"]`, refusal, "one unplaced path more"},
		{"selection", `"all":["t1","t2"],"reasons":[]`, `"all":[],"reasons":[]`, refusal, "no test"},
		{"selection", `"chosen":["t2","t1"]`, `"chosen":["t2"]`, finding, "not everything"},
		{"selection", `"reasons":["zz"]`, `"reasons":[]`, finding, "reasons"},
		{"selection", `"unplaced":[]`, `"unplaced":["b.go"]`, refusal, "did not change"},
	}
}

func TestARecordedJudgeEachChange(t *testing.T) {
	t.Parallel()
	sides := everyGood()
	for _, e := range append(storeEdits(), otherEdits()...) {
		j := sides[slices.IndexFunc(sides, func(j side) bool { return j.judge == e.judge })]
		items := slices.Clone(j.good)
		at := slices.IndexFunc(items, func(l string) bool { return strings.Contains(l, e.old) })
		if at < 0 {
			t.Fatalf("%s: no line holds %s", e.judge, e.old)
		}
		items[at] = strings.Replace(items[at], e.old, e.new, 1)
		v := judge(t, j, "test", "pass", items)
		if e.answer == green && v.Answer != green || e.answer != green && !said(v, e.answer, e.why) {
			t.Errorf("%s, %s: %+v", e.judge, e.new, v)
		}
	}
}

// A group that is not whole is not checked by its name, the others are still judged, and a refusal is over a finding.
func TestARecordedJudgeGroupsAndOrder(t *testing.T) {
	t.Parallel()
	compare := everyGood()[2]
	moved := append(slices.Clone(compare.good), `{"item":"seeded","mutation":"drop","state":@a}`)
	v := judge(t, compare, "test", "pass", moved)
	if !said(v, open, "missing") || v.Parts[0].Labels[0] != (proof.RecordLabel{Key: "mutation", Text: "drop"}) {
		t.Errorf("a group that is not whole: %+v", v)
	}
	both := slices.Clone(compare.good)
	both[1] = strings.Replace(both[1], "applied", "conflict", 1)
	both[3] = strings.Replace(both[3], "not-found", "applied", 1)
	if v := judge(t, compare, "test", "pass", both); v.Answer != refusal || len(v.Parts) != 2 {
		t.Errorf("refused and a finding: %+v", v)
	}
}

func TestARecordedJudgeOwnWordAndMovedSource(t *testing.T) {
	t.Parallel()
	for _, j := range everyGood() {
		if j.judge != "restore" && j.judge != "store-port" {
			continue
		}
		j.facts = proof.RecordFacts{}
		v := judge(t, j, "test", "pass", j.good)
		if v.Answer != green || len(v.Own) != 1 || v.Own[0].Line == 0 {
			t.Errorf("%s on the run's own word: %+v", j.judge, v)
		}
		if j.judge != "restore" {
			continue
		}
		moved := []string{strings.Replace(j.good[0], `"after":120`, `"after":130`, 1), j.good[1]}
		if v := judge(t, j, "test", "pass", moved); v.Answer != green || len(v.Uncompared) != 1 {
			t.Errorf("a source that moved: %+v", v)
		}
	}
}

// A finding seen is a finding, whatever else is missing, and the missing item is named beside it.
func TestARecordedJudgeFindingWithAnItemMissing(t *testing.T) {
	t.Parallel()
	lock := everyGood()[slices.IndexFunc(everyGood(), func(s side) bool { return s.judge == "migration-lock" })]
	v := judge(t, lock, "test", "pass", []string{strings.Replace(lock.good[0], "4000", "0", 1), lock.good[1]})
	if !said(v, finding, "no lock timeout") || !slices.ContainsFunc(v.Parts, func(p proof.RecordPart) bool {
		return p.Answer == open && p.Item == "retried"
	}) {
		t.Errorf("a finding beside a missing item: %+v", v)
	}
}

// A store the project names is held whether the record has all of it, half of it or none.
func TestARecordedJudgeStoresLeftOut(t *testing.T) {
	t.Parallel()
	restore := everyGood()[slices.IndexFunc(everyGood(), func(s side) bool { return s.judge == "restore" })]
	other := []string{
		strings.Replace(restore.good[0], "parcels", "depots", 1), strings.Replace(restore.good[1], "parcels", "depots", 1),
	}
	v := judge(t, restore, "test", "pass", other)
	if !said(v, open, "missing") || v.Parts[0].Labels[0] != (proof.RecordLabel{Key: "store", Text: "parcels"}) {
		t.Errorf("a store left out: %+v", v)
	}
	few := []string{strings.Replace(restore.good[1], "120", "99", 1)}
	if v := judge(t, restore, "test", "pass", few); !said(v, finding, "least") || len(v.Parts) != 2 {
		t.Errorf("too few rows and no source: %+v", v)
	}
}

func TestARecordedJudgeFindingBesideAGroupNotWhole(t *testing.T) {
	t.Parallel()
	compare := everyGood()[slices.IndexFunc(everyGood(), func(s side) bool { return s.judge == "compare-write" })]
	applied := strings.Replace(compare.good[2], "conflict", "applied", 1)
	for name, items := range map[string][]string{
		"the same group": {compare.good[0], compare.good[1], applied},
		"another group": {
			compare.good[0], compare.good[1], applied, compare.good[3], `{"item":"seeded","mutation":"drop","state":@a}`,
		},
	} {
		v := judge(t, compare, "test", "pass", items)
		if !said(v, finding, "not a conflict") || !slices.ContainsFunc(v.Parts, func(p proof.RecordPart) bool {
			return p.Answer == open && p.Item == "missing"
		}) {
			t.Errorf("%s: %+v", name, v)
		}
	}
}

func TestARecordedJudgeAnEngineTheProjectDoesNotName(t *testing.T) {
	t.Parallel()
	port := everyGood()[slices.IndexFunc(everyGood(), func(s side) bool { return s.judge == "store-port" })]
	items := slices.Clone(port.good)
	items[0] = `{"item":"engine","engine":"engine-b","version":1,"floor":0}`
	items[2] = strings.Replace(items[2], "true", "false", 1)
	v := judge(t, port, "test", "pass", items)
	if !said(v, finding, "did not land") || len(v.Own) != 0 || len(v.Parts) != 2 || v.Parts[0].Answer != open ||
		v.Parts[0].Labels[0] != (proof.RecordLabel{Key: "engine", Text: "engine-b"}) {
		t.Errorf("an engine the project does not name: %+v", v)
	}
}
