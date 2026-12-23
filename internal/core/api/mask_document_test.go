package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
)

// hiding is a list of one plain name and one hashed stand-in.
func hiding(t *testing.T) *format.Names {
	t.Helper()
	names, err := format.ParseNames([]byte("blivet\ndone\ncafe0000\nabababababababababababababababababababab\n686869264faf15f92223468b7ace456406cc169c0c12362bc20410dd8c7bbd87\n"))
	if err != nil {
		t.Fatal(err)
	}
	return names
}

// TestAnAnswerHidesAListedNameInEveryStringAndNothingElseMoves.
//
// Risk: --json says a listed name from a member nobody masked, or a document a
// program reads changes where no name is. Planted: each string of in.
func TestAnAnswerHidesAListedNameInEveryStringAndNothingElseMoves(t *testing.T) {
	t.Parallel()
	names := hiding(t)
	const digest = "sha256:cafe0000cafe0000cafe0000cafe0000cafe0000cafe0000cafe0000cafe0000"
	for _, c := range []struct {
		name      string
		kind, ran string
		in, want  string
		unchanged bool
	}{
		{name: "no name: byte for byte", kind: "Result", unchanged: true,
			in: "{\n  \"msg\" :\"a \\u003c b\",\"n\": 1.50e+3, \"t\":true,\"z\":null,\"e\":{},\"l\":[]}\n"},
		{name: "values, keys, depth", kind: "Result",
			in:   `{"msg":"at blivet","options":{"a":{"blivet":[1,"x/blivet"]}},"n":2}`,
			want: `{"msg":"at \u003cname\u003e","options":{"a":{"\u003cname\u003e":[1,"x/\u003cname\u003e"]}},"n":2}`},
		{name: "beside a JSON escape", kind: "Result",
			in:   `{"a":"\u003cblivet\u003e","b":"said \"zorbquux\"","c":"line\nzorbquux"}`,
			want: `{"a":"\u003c\u003cname\u003e\u003e","b":"\u003cname\u003e","c":"\u003cname\u003e"}`},
		{name: "two keys that read the same", kind: "Result",
			in:   `{"o":{"blivet":1,"zorbquux":2,"done":3}}`,
			want: `{"o":{"\u003cname\u003e":1,"\u003cname\u003e 2":2,"\u003cname\u003e 3":3}}`},
		{name: "the closed words and ids stay", kind: "Result", ran: "blivet", unchanged: true,
			in: `{"command":"blivet","ended":"done","run":"cafe0000"}`},
		{name: "a value not of its form", kind: "Result", ran: "check",
			in:   `{"command":"blivet","ended":"blivet","run":"blivet"}`,
			want: `{"command":"\u003cname\u003e","ended":"\u003cname\u003e","run":"\u003cname\u003e"}`},
		{name: "a member not in the table", kind: "Result",
			in:   `{"data":{"ended":"done"},"word":"done"}`,
			want: `{"data":{"ended":"\u003cname\u003e"},"word":"\u003cname\u003e"}`},
		{name: "a digest in its member, in a list", kind: "PluginApproval", unchanged: true,
			in: `[{"digest":"` + digest + `"}]`},
		{name: "several documents", kind: Encoded,
			in:   "{\"word\":\"done\"}\n{\"x\":\"done\"}\n",
			want: "{\"word\":\"done\"}\n{\"x\":\"\\u003cname\\u003e\"}\n"},
	} {
		if c.unchanged {
			c.want = c.in
		}
		m := documentMask{mask: names.Mask, kind: c.kind, command: c.ran}
		got, changed, err := m.hide([]byte(c.in))
		if err != nil || string(got) != c.want || changed == c.unchanged {
			t.Errorf("%s: %s, changed %v, %v; want %s", c.name, got, changed, err, c.want)
		}
	}
	m := documentMask{mask: names.Mask}
	if _, _, err := m.hide([]byte(`{"a":` + `blivet}`)); err == nil {
		t.Error("bytes that are no JSON were passed on")
	}
}
