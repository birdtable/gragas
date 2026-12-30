package wire

import (
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestDecodeHoldsEachFileAnAnswerNamesToThePaths. Risk: a plugin's answer puts
// a path of no file, control characters and all, in what a person is told.
func TestDecodeHoldsEachFileAnAnswerNamesToThePaths(t *testing.T) {
	t.Parallel()
	c := codec(t)
	ops := map[string]struct {
		decode func(string) error
		at     string
	}{
		"compare a line": {func(p string) error {
			_, err := c.DecodeCompare([]byte(`{"ok":{"lines":[{"file":"` + p + `","line":1,"end_line":1,"rule":"r.a","folders":[""],"verdict":"weaker","ours":"error","theirs":"off","looser":true}],"missing":[],"unread":[]}}`))
			return err
		}, "/ok/lines/0/file"},
		"compare a file unread": {func(p string) error {
			_, err := c.DecodeCompare([]byte(`{"ok":{"lines":[],"missing":[],"unread":[{"file":"` + p + `","why":"w"}]}}`))
			return err
		}, "/ok/unread/0/file"},
		"compare a file unseen": {func(p string) error {
			_, err := c.DecodeCompare([]byte(`{"ok":{"lines":[],"missing":[],"unread":[],"unseen":[{"file":"` + p + `","why":"w"}]}}`))
			return err
		}, "/ok/unseen/0/file"},
		"report": {func(p string) error {
			_, err := c.DecodeReport([]byte(`{"ok":{"counts":[{"rule":"r.a","path":"` + p + `","count":1}],"unknown":[]}}`))
			return err
		}, "/ok/counts/0/path"},
		"comments": {func(p string) error {
			_, err := c.DecodeComments([]byte(`{"ok":{"comments":[{"path":"` + p + `","line":1,"end_line":1,"keys":["a"],"rules":["r.a"],"text":"t"}]}}`))
			return err
		}, "/ok/comments/0/path"},
	}
	for name, op := range ops {
		if err := op.decode("a/b.conf"); err != nil {
			t.Errorf("%s: a clean path: %v", name, err)
		}
		for _, p := range []string{"../up.conf", `a\u001b[2J.conf`} {
			var refused *plugin.AnswerError
			if err := op.decode(p); !errors.As(err, &refused) || refused.Path != op.at {
				t.Errorf("%s: %q: %v, want a refusal at %s", name, p, err, op.at)
			}
		}
	}
}
