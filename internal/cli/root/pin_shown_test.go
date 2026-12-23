package root

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestARefusedPinsValueMovesNoTerminalText: a value of the pin that is quoted
// back in its refusal leaves gragas's own text and the document with DEL, a C1
// control and a bidi control escaped.
func TestARefusedPinsValueMovesNoTerminalText(t *testing.T) {
	t.Parallel()
	for kind, doc := range map[string]struct{ pin, says, name string }{
		"a value":              {"{\"format\":\"A\u007fB\u009b31mC\u202eD\",\"rulebook\":\"x\",\"source\":\"rulebook\"}\n", "format must be a whole number", ""},
		"a member named twice": {"{\"a\u007f\u009b\u202eb\":1,\"a\u007f\u009b\u202eb\":2}\n", "names a member twice", "u202eb"},
	} {
		for name, args := range map[string][]string{"words": {"check"}, "the document": {"check", "--json"}} {
			t.Run(kind+", "+name, func(t *testing.T) {
				t.Parallel()
				j, _ := releasedInit(t, nil)
				j.sc.out.Seed(".", map[string]string{".git": "gitdir: x\n", pinPath: doc.pin})
				j.p.Args = args
				var out strings.Builder
				if len(args) > 1 {
					j.p.Stdout = &out
				}
				j.run()
				said := j.told() + sayOf(j) + out.String()
				if !strings.Contains(said, doc.says) || !strings.Contains(said, doc.name) {
					t.Fatalf("the pin was not refused:\n%q", said)
				}
				if i := strings.IndexFunc(said, func(r rune) bool { return r != '\n' && r != '\t' && model.Unshowable(r) }); i >= 0 {
					t.Errorf("a character the screen does not show is printed raw: %q", said[max(i-40, 0):min(i+10, len(said))])
				}
			})
		}
	}
}
