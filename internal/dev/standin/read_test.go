package main

import (
	"testing"
)

// report counts by rule and file and names a key no entry has; comments names
// the keys a line switches off.
func TestReportAndComments(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, op, body, want string }{
		{
			"report", "report",
			`{"tool_version":"1.0.0","root":"/r","report":{"path":"out.txt","data":{"text":"b.go:1:k:m\na.go:2:k:m\na.go:3:k:m\na.go:4:z:m\n"}},"packages":[{"folder":"","tags":[],"entries":[{"key":"k","target":"source","trial":false,"rules":["r.k"],"files":[],"exempt":[]}]}]}`,
			`{"ok":{"counts":[{"count":2,"path":"a.go","rule":"r.k"},{"count":1,"path":"b.go","rule":"r.k"}],"unknown":["z"]}}` + "\n",
		},
		{
			"comments", "comments",
			`{"tool_version":"1.0.0","files":[{"path":"a.go","data":{"text":"x\n// standin-disable k\ny\n"}}]}`,
			`{"ok":{"comments":[{"end_line":2,"keys":["k"],"line":2,"path":"a.go","rules":[],"text":"// standin-disable k"}]}}` + "\n",
		},
	} {
		if got := string(Answer(c.op, []byte(c.body))); got != c.want {
			t.Errorf("%s: %s", c.name, got)
		}
	}
}
