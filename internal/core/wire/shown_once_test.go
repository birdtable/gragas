package wire

import (
	"strings"
	"testing"
)

// A refusal holds its words as they were sent: AnswerError and RequestError each
// escape once, as they are shown. An AnswerError is masked before that, so a
// listed name in it is found; a RequestError is not masked.
func TestARefusalHoldsThePluginsWordsUnescaped(t *testing.T) {
	t.Parallel()
	c := codec(t)
	const part = "x\n\u200bname\\"
	const colon = "x\n\u200bname:"
	for what, row := range map[string]struct{ why, sent string }{
		"a path's part":          {c.rules.pathFault("a/" + part), part},
		"a glob's part":          {c.rules.globFault("a/" + colon), colon},
		"a glob that is not one": {c.rules.globFault(part + "["), part},
	} {
		if !strings.Contains(row.why, row.sent) {
			t.Errorf("%s: %q does not hold %q as sent", what, row.why, row.sent)
		}
	}
	_, err := c.DecodeRank([]byte(`{"a\nname":1,"a\nname":2}`), 0)
	if err == nil || !strings.Contains(err.Error(), "duplicate key at byte") || strings.Contains(err.Error(), "name") {
		t.Errorf("a doubled key: %v, want its kind and place and not the key", err)
	}
	shown := (&RequestError{Path: "/p", Msg: "is\n" + "\x1b"}).Error()
	if want := `plugin request: /p is\n\x1b`; shown != want {
		t.Errorf("a request refusal reads %q, want %q", shown, want)
	}
}
