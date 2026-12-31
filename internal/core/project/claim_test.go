package project_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// claimLine is a line that claims go.size.1 for a tool, with more after it.
func claimLine(more string) string {
	return `{"rule":"go.size.1","by":{"tool":"other","rule":"long-file"},"reason":"r"` + more + `}`
}

// TestThePinReadsAClaim reads a claim and writes it back.
func TestThePinReadsAClaim(t *testing.T) {
	t.Parallel()
	p, err := project.ParsePin(pinNames(t), "pin.json", changingPin(`[`+claimLine(`,"files":["a/.other.yml"],"try":["other","--file={file}"],"in":["cmd"]`)+`]`))
	if err != nil {
		t.Fatal(err)
	}
	k := p.Changes[0]
	if k.Value != nil || k.By == nil || *k.By != (model.ClaimBy{Tool: "other", Rule: "long-file"}) || !reflect.DeepEqual(k.Files, []string{"a/.other.yml"}) || !reflect.DeepEqual(k.Try, []string{"other", "--file={file}"}) {
		t.Fatalf("read %+v", k)
	}
	data, err := project.RenderPin(p)
	if err != nil {
		t.Fatal(err)
	}
	again, err := project.ParsePin(pinNames(t), "pin.json", data)
	if err != nil {
		t.Fatal(err)
	}
	again.Changes[0].Line = k.Line
	if !reflect.DeepEqual(again.Changes, p.Changes) {
		t.Errorf("written and read again: %+v, was %+v", again.Changes, p.Changes)
	}
}

// TestThePinRefusesAClaimsForm holds what a claim holds to its form.
func TestThePinRefusesAClaimsForm(t *testing.T) {
	t.Parallel()
	by := func(by string) string { return `{"rule":"go.size.1","by":` + by + `,"reason":"r"}` }
	for name, c := range map[string]struct{ line, says string }{
		"a value beside by":            {claimLine(`,"value":1`), "value or by, not both"},
		"a null value beside by":       {claimLine(`,"value":null`), "value or by, not both"},
		"neither value nor by":         {`{"rule":"go.size.1","reason":"r"}`, "no value member, nor by"},
		"files without by":             {`{"rule":"go.size.1","value":1,"files":["a"],"reason":"r"}`, "files only beside by"},
		"try without by":               {`{"rule":"go.size.1","value":1,"try":["a","{file}"],"reason":"r"}`, "try only beside by"},
		"a tool and key beside by":     {claimLine(`,"tool":"t","key":"k"`), "no tool or key of its own"},
		"by that is no object":         {by(`"other"`), "must be an object"},
		"by with another member":       {by(`{"tool":"o","rule":"r","key":"k"}`), "no other member"},
		"by with no rule":              {by(`{"tool":"o"}`), "both tool and rule"},
		"by with no tool":              {by(`{"rule":"r"}`), "both tool and rule"},
		"by with an empty rule":        {by(`{"tool":"o","rule":" "}`), "by.rule must be a string"},
		"files that is no list":        {claimLine(`,"files":"a"`), "files must be a list"},
		"an absolute file":             {claimLine(`,"files":["/outside/passwd"]`), "is not a file of the project"},
		"a file that climbs":           {claimLine(`,"files":["a/../../x"]`), "is not a file of the project"},
		"a file under .gragas":         {claimLine(`,"files":["a/.Gragas/pin.json"]`), "is under .gragas"},
		"a file named twice":           {claimLine(`,"files":["a","a"]`), "twice"},
		"try that is no list":          {claimLine(`,"try":"other {file}"`), "try must be a list"},
		"try with an empty word":       {claimLine(`,"try":["other","","{file}"]`), "word 2"},
		"try with no {file}":           {claimLine(`,"try":["other"]`), "exactly once"},
		"try with {file} twice":        {claimLine(`,"try":["other","{file}{file}"]`), "exactly once"},
		"a program with a path":        {claimLine(`,"try":["./other","{file}"]`), "a program's name"},
		"a program with a windows dir": {claimLine(`,"try":["a\\other","{file}"]`), "a program's name"},
		"the example as the program":   {claimLine(`,"try":["{file}"]`), "a program's name"},
	} {
		_, err := project.ParsePin(pinNames(t), "pin.json", changingPin(`[`+c.line+`]`))
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: want a refusal saying %q, got %v", name, c.says, err)
		}
	}
}

// TestAClaimIsRefusedByName holds each claim to the release, and a claim is no
// line that gives a value.
func TestAClaimIsRefusedByName(t *testing.T) {
	t.Parallel()
	claim := func(rule string, in ...string) model.PinChange {
		return model.PinChange{Rule: rule, By: &model.ClaimBy{Tool: "other", Rule: "x"}, In: in, Reason: "r", Line: 7}
	}
	value := model.PinChange{Rule: "go.size.1", Value: int64(1), Reason: "r", Line: 3}
	// a rule with no value of its own can be claimed, and beside a value
	lines := []model.PinChange{value, claim("go.size.1"), claim("go.size.3", "a"), claim("go.size.5", "b"), claim("go.size.9")}
	got, err := project.Claims("pin.json", lines, sized(), nil, nil, "2026-12-31")
	if err != nil || len(got) != 3 || got[0].Rule != "go.size.1" {
		t.Errorf("claims: %+v, %v", got, err)
	}
	changes, err := project.Changes("pin.json", lines, sized(), nil, nil, "2026-12-31")
	if err != nil || len(changes) != 1 {
		t.Errorf("the lines with a value: %+v, %v", changes, err)
	}
	for name, c := range map[string]struct {
		lines []model.PinChange
		skips []model.Skip
		says  string
	}{
		"a rule skipped there":      {lines: []model.PinChange{claim("go.size.1", "a/x")}, skips: []model.Skip{{Rule: "go.size.1", In: []string{"a"}, Reason: "r"}}, says: "left out of a/x"},
		"two claims of one rule":    {lines: []model.PinChange{claim("go.size.1", "a"), claim("go.old.1", "a/b")}, says: "claim go.old.1 in the same folder"},
		"the whole project and one": {lines: []model.PinChange{claim("go.size.1"), claim("go.size.1", "a")}, says: "in the same folder"},
	} {
		_, err := project.Claims("pin.json", c.lines, sized(), nil, c.skips, "2026-12-31")
		if err == nil || !strings.HasPrefix(err.Error(), "pin.json:7: ") || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: want a refusal at line 7 saying %q, got %v", name, c.says, err)
		}
	}
}

// TestAClaimIsHeldToTheProject refuses a claim for a tool gragas has a plugin
// for, and a file that is not a plain file of the project.
func TestAClaimIsHeldToTheProject(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("/claims", map[string]string{"p/conf.yml": "a", "p/dir/x": "a", "p/real/y": "a"})
	w.Link(root, "p/linked.yml", "conf.yml")
	w.Link(root, "p/behind", "real")
	lock := &model.LockRecord{Rulebooks: []model.LockRulebook{{Plugins: []model.LockPlugin{{Name: "eslint"}}}}}
	held := func(tool, file string) error {
		l := project.Loaded{Root: root, Folder: "p", PinPath: "p/pin.json", Pin: model.Pin{Changes: []model.PinChange{
			{Rule: "go.size.1", By: &model.ClaimBy{Tool: tool, Rule: "x"}, Files: []string{file}, Reason: "r", Line: 7},
		}}}
		return project.ClaimsHeld(w.Ports().Tree, l, lock)
	}
	if err := held("other", "conf.yml"); err != nil {
		t.Errorf("a plain file: %v", err)
	}
	for name, c := range map[string]struct{ tool, file, says string }{
		"a tool with a plugin": {"eslint", "conf.yml", "has a plugin for eslint"},
		"a missing file":       {"other", "none.yml", "is not there"},
		"a folder":             {"other", "dir", "no plain file"},
		"a link":               {"other", "linked.yml", "no plain file"},
		"a file behind a link": {"other", "behind/y", "no plain file"},
	} {
		err := held(c.tool, c.file)
		if err == nil || !strings.HasPrefix(err.Error(), "p/pin.json:7: ") || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: want a refusal at line 7 saying %q, got %v", name, c.says, err)
		}
	}
}

// TestAClaimsFileIsHeldToItsSize: a claim may name a file of 1 MiB and none
// larger.
//
// boundary: maxClaimFile
func TestAClaimsFileIsHeldToItsSize(t *testing.T) {
	t.Parallel()
	const mebibyte = 1 << 20
	w := porttest.NewWorld(t)
	root := w.Seed("/claims", map[string]string{"most.yml": strings.Repeat("a", mebibyte), "more.yml": strings.Repeat("a", mebibyte+1)})
	held := func(file string) error {
		l := project.Loaded{Root: root, PinPath: "pin.json", Pin: model.Pin{Changes: []model.PinChange{
			{Rule: "go.size.1", By: &model.ClaimBy{Tool: "other", Rule: "x"}, Files: []string{file}, Reason: "r", Line: 7},
		}}}
		return project.ClaimsHeld(w.Ports().Tree, l, nil)
	}
	if err := held("most.yml"); err != nil {
		t.Errorf("a file of the most bytes: %v", err)
	}
	if err := held("more.yml"); err == nil || !strings.Contains(err.Error(), "at most 1 MiB") {
		t.Errorf("a file of one byte more: %v", err)
	}
}

// TestARecordReadRefusesAClaimNotHeld: every reader of a project's records
// holds its claims to the project.
func TestARecordReadRefusesAClaimNotHeld(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("/claims", map[string]string{"pin.json": "{}"})
	l := project.Loaded{Root: root, PinPath: "pin.json", Pin: model.Pin{Changes: []model.PinChange{
		{Rule: "go.size.1", By: &model.ClaimBy{Tool: "other", Rule: "x"}, Files: []string{"none"}, Reason: "r"},
	}}}
	if _, err := project.ReadRecords(w.Ports().Tree, l, project.Names{}); err == nil || !strings.Contains(err.Error(), "is not there") {
		t.Errorf("want the claim's refusal, got %v", err)
	}
}
