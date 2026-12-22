package contracttest

import (
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// TrialMaker makes the trial for one case: a fresh opened trial that is the
// standin or answers as it does.
type TrialMaker func(t *testing.T) port.Trial

// trialCase is a request no typed call can build, and the plugin's own error
// it is answered with.
type trialCase struct {
	name string
	op   plugin.Op
	body string
	code plugin.Code
	path string
}

// trialCases are the requests a caller can send only as bytes: a value that is
// none of the contract's, and a body that is no request of its operation. What
// the plugin does not serve is said before what is malformed.
func trialCases() []trialCase {
	const v = `"tool_version":"1.0.0"`
	return []trialCase{
		{"a plan for an unknown for is unsupported", plugin.OpPlan, `{` + v + `,"config":[],"have":[],"for":"nothing","target":"source","round":0}`, plugin.CodeUnsupported, "/for"},
		{"a plan for an unknown target is unsupported", plugin.OpPlan, `{` + v + `,"config":[],"have":[],"for":"config","target":"nowhere","round":0}`, plugin.CodeUnsupported, "/target"},
		{"an entries for an unknown target is unsupported", plugin.OpEntries, `{` + v + `,"config":[],"have":[],"target":"nowhere"}`, plugin.CodeUnsupported, "/target"},
		{"an operation of no name is unsupported", "nothing", `{}`, plugin.CodeUnsupported, ""},
		{"a version outside the range is unsupported, though members are missing", plugin.OpEntries, `{"tool_version":"2.0.0"}`, plugin.CodeUnsupported, "/tool_version"},
		{"a version of two parts is judged by its major, as unsupported", plugin.OpEntries, `{"tool_version":"2.0","config":[],"have":[],"target":"source"}`, plugin.CodeUnsupported, "/tool_version"},
		{"a plan with no member is a bug", plugin.OpPlan, `{}`, plugin.CodeBug, ""},
		{"an entries with no member is a bug", plugin.OpEntries, `{}`, plugin.CodeBug, ""},
		{"a findings with no member is a bug", plugin.OpFindings, `{}`, plugin.CodeBug, ""},
		{"a rank with no member is a bug", plugin.OpRank, `{}`, plugin.CodeBug, ""},
		{"a preset with no member is a bug", plugin.OpPreset, `{}`, plugin.CodeBug, ""},
		{"a member of another type is a bug", plugin.OpPlan, `{` + v + `,"config":"standin.conf","have":[],"for":"config","target":"source","round":0}`, plugin.CodeBug, ""},
		{"a body that is no object is a bug", plugin.OpRank, `[]`, plugin.CodeBug, ""},
	}
}

// Trial runs the Trial suite against the trial build answers: each request
// that only Raw can send is answered with the plugin's own error, held to the
// case's code and path. A message is display only and is not compared.
func Trial(t *testing.T, build TrialMaker) {
	t.Helper()
	for _, c := range trialCases() {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			trialAnswer(t, build(t), c)
		})
	}
}

// trialAnswer runs one case against p.
func trialAnswer(t *testing.T, p port.Trial, c trialCase) {
	t.Helper()
	out, err := p.Raw(t.Context(), trialRequest(t, c))
	if err != nil {
		t.Fatalf("%s = %v, want an answer that is the plugin's error", c.op, err)
	}
	v, err := canon.Decode(out)
	if err != nil {
		t.Fatalf("%s answered %q, which is no JSON document: %v", c.op, out, err)
	}
	var r plugin.Response
	if err := r.FromCanon(v); err != nil {
		t.Fatalf("%s answered %s, which is no response: %v", c.op, out, err)
	}
	if r.Error == nil {
		t.Fatalf("%s answered %s, want the plugin's error %s", c.op, out, c.code)
	}
	at := ""
	if r.Error.Path != nil {
		at = *r.Error.Path
	}
	if r.Error.Code != c.code || at != c.path {
		t.Errorf("%s answered %s at %q, want %s at %q", c.op, r.Error.Code, at, c.code, c.path)
	}
}

// trialRequest is the request document of c, its body as the case has it.
func trialRequest(t *testing.T, c trialCase) []byte {
	t.Helper()
	body, err := canon.Decode([]byte(c.body))
	if err != nil {
		t.Fatalf("the body of the case: %v", err)
	}
	doc, ok := plugin.Request{Op: c.op}.ToCanon().(canon.Object)
	if !ok {
		t.Fatal("a request is no object")
	}
	doc["body"] = body
	b, err := canon.Encode(doc, canon.Canonical)
	if err != nil {
		t.Fatalf("the request of the case cannot be written: %v", err)
	}
	return b
}
