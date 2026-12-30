package proof_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

// The record the browser kit wrote of its made-up page with nothing wrong, and of the page beside it with a fault
// for each judge, byte for byte.
const browserGood = `{"form":1,"kind":"test","id":"local","items":12,"commit":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","began":"2026-12-23T23:03:49.793Z","ended":"2026-12-23T23:04:04.519Z","result":"pass","where":{"host":"local"}}
{"item":"page-state","page":"parcels","state":"default"}
{"item":"target-look","page":"parcels","state":"default","width":390,"theme":"light","pointer":"fine","targets":2,"under_24":0,"under_44":0}
{"item":"spacing-look","page":"parcels","state":"default","width":390,"theme":"light","pointer":"fine","boxes":7,"cut":0}
{"item":"viewport-meta","page":"parcels","scalable":true,"max_scale_percent":0}
{"item":"target-look","page":"parcels","state":"default","width":390,"theme":"dark","pointer":"fine","targets":2,"under_24":0,"under_44":0}
{"item":"spacing-look","page":"parcels","state":"default","width":390,"theme":"dark","pointer":"fine","boxes":7,"cut":0}
{"item":"target-look","page":"parcels","state":"default","width":390,"theme":"light","pointer":"coarse","targets":2,"under_24":0,"under_44":0}
{"item":"target-look","page":"parcels","state":"default","width":390,"theme":"dark","pointer":"coarse","targets":2,"under_24":0,"under_44":0}
{"item":"route-change","journey":"open-invoices","title_changed":true,"focus":"heading"}
{"item":"design-list","path":"design/parts.json","file":"sha256:a2ac38d4835df00795d38e8a73a12c79b853bb3cebc1ed74c58fe5f22a2b857c"}
{"item":"design-part","part":"topbar","width":390,"height":48}
{"item":"part-look","part":"topbar","found":1,"width":390,"height":48}
`

const browserBad = `{"form":1,"kind":"test","id":"local","items":12,"commit":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","began":"2026-12-23T23:03:49.793Z","ended":"2026-12-23T23:04:04.519Z","result":"pass","where":{"host":"local"}}
{"item":"page-state","page":"parcels","state":"default"}
{"item":"target-look","page":"parcels","state":"default","width":390,"theme":"light","pointer":"fine","targets":2,"under_24":1,"under_44":1}
{"item":"spacing-look","page":"parcels","state":"default","width":390,"theme":"light","pointer":"fine","boxes":7,"cut":2}
{"item":"viewport-meta","page":"parcels","scalable":true,"max_scale_percent":0}
{"item":"target-look","page":"parcels","state":"default","width":390,"theme":"dark","pointer":"fine","targets":2,"under_24":1,"under_44":1}
{"item":"spacing-look","page":"parcels","state":"default","width":390,"theme":"dark","pointer":"fine","boxes":7,"cut":2}
{"item":"target-look","page":"parcels","state":"default","width":390,"theme":"light","pointer":"coarse","targets":2,"under_24":1,"under_44":1}
{"item":"target-look","page":"parcels","state":"default","width":390,"theme":"dark","pointer":"coarse","targets":2,"under_24":1,"under_44":1}
{"item":"route-change","journey":"open-invoices","title_changed":false,"focus":"heading"}
{"item":"design-list","path":"design/parts.json","file":"sha256:a2ac38d4835df00795d38e8a73a12c79b853bb3cebc1ed74c58fe5f22a2b857c"}
{"item":"design-part","part":"topbar","width":390,"height":48}
{"item":"part-look","part":"topbar","found":1,"width":390,"height":56}
`

func designFacts() proof.RecordFacts {
	return proof.RecordFacts{Design: &proof.RecordedFile{
		Path: "design/parts.json", Digest: "sha256:a2ac38d4835df00795d38e8a73a12c79b853bb3cebc1ed74c58fe5f22a2b857c",
	}}
}

// itemLines is a record's lines after the first.
func itemLines(record string) []string {
	return strings.Split(strings.TrimSuffix(record, "\n"), "\n")[1:]
}

func goodBrowser() []side {
	var out []side
	for _, name := range []string{"route-change", "spacing", "target-size", "design-parts"} {
		out = append(out, side{name, designFacts(), itemLines(browserGood), nil})
	}
	return out
}

// written judges a record as it was written.
func written(t *testing.T, judgeName, record string) proof.RecordVerdict {
	t.Helper()
	r, err := proof.ReadRecord("record.jsonl", []byte(record))
	if err != nil {
		t.Fatal(err)
	}
	v, ok := proof.JudgeRecorded(judgeName, r, designFacts())
	if !ok {
		t.Fatalf("no judge %s", judgeName)
	}
	return v
}

// TestARecordedBrowserSides holds the judges to the kit's own bytes. Risk: writer and judge drift apart.
func TestARecordedBrowserSides(t *testing.T) {
	t.Parallel()
	for name, why := range map[string]string{
		"route-change": "the title did not change",
		"spacing":      "cut off",
		"target-size":  "smaller than 44 px",
		"design-parts": "not as high",
	} {
		if v := written(t, name, browserGood); v.Answer != proof.RecordNothingFound || len(v.Parts) > 0 {
			t.Errorf("%s of the good page: %+v", name, v)
		}
		if v := written(t, name, browserBad); !said(v, finding, why) || v.Answer != finding {
			t.Errorf("%s of the bad page: %+v", name, v)
		}
	}
}

// changed is the good side with old made new in every line that holds it.
func changed(t *testing.T, old, text string) []string {
	t.Helper()
	lines := itemLines(browserGood)
	if !slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, old) }) {
		t.Fatalf("no line holds %s", old)
	}
	for i := range lines {
		lines[i] = strings.ReplaceAll(lines[i], old, text)
	}
	return lines
}

func TestARecordedBrowserAnswers(t *testing.T) {
	t.Parallel()
	for name, row := range map[string]struct {
		judge, old, text string
		answer           proof.RecordAnswer
		why              string
	}{
		"focus elsewhere":   {"route-change", `"focus":"heading"`, `"focus":"other"`, finding, "focus is neither"},
		"focus on the main": {"route-change", `"focus":"heading"`, `"focus":"main"`, proof.RecordNothingFound, ""},
		"no box":            {"spacing", `"boxes":7`, `"boxes":0`, open, "no box"},
		"zoom off":          {"spacing", `"scalable":true`, `"scalable":false`, finding, "switched off"},
		"zoom short":        {"spacing", `"max_scale_percent":0`, `"max_scale_percent":199`, finding, "twice"},
		"zoom to twice":     {"spacing", `"max_scale_percent":0`, `"max_scale_percent":200`, proof.RecordNothingFound, ""},
		"under 24":          {"target-size", `"under_24":0`, `"under_24":1`, finding, "24 px"},
		"no control":        {"target-size", `"targets":2`, `"targets":0`, open, "no control was seen"},
		"no coarse look":    {"target-size", `"pointer":"coarse"`, `"pointer":"fine"`, open, "missing"},
		"another list":      {"design-parts", "design/parts.json", "design/other.json", refusal, "not the project's list"},
		"a part not there":  {"design-parts", `"found":1`, `"found":0`, finding, "not on the page"},
		"a part too wide":   {"design-parts", `"found":1,"width":390`, `"found":1,"width":391`, finding, "not as wide"},
	} {
		v := judge(t, side{judge: row.judge, facts: designFacts()}, "test", "pass", changed(t, row.old, row.text))
		if v.Answer != row.answer || row.why != "" && !said(v, row.answer, row.why) {
			t.Errorf("%s: %+v", name, v)
		}
	}
}

// TestARecordedBrowserNoListNamed holds that a project that names no list of parts is refused, not passed.
func TestARecordedBrowserNoListNamed(t *testing.T) {
	t.Parallel()
	v := judge(t, side{judge: "design-parts"}, "test", "pass", itemLines(browserGood))
	if !said(v, refusal, "not the project's list") {
		t.Errorf("%+v", v)
	}
}
