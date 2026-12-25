package wire

import (
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestDecodeBuildHoldsTheFormAndTheFolderOfALine: the form is one of three, and
// the folder stays in the project.
func TestDecodeBuildHoldsTheFormAndTheFolderOfALine(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ folder, form, at string }{
		{"", "string", ""},
		{"web/app", "module", ""},
		{"", "xml", "/ok/lines/0/form"},
		{"../up", "string", "/ok/lines/0/folder"},
		{"/abs", "string", "/ok/lines/0/folder"},
	} {
		data := `{"ok":{"files":[{"path":"a","text":"x\n","role":"built","folder":""}],"requires":[],"lines":[{"folder":"` + c.folder + `","file":"a.cfg","at":"","form":"` + c.form + `","target":"a"}],"not_done":[]}}`
		_, err := codec(t).DecodeBuild([]byte(data), "")
		var refused *plugin.AnswerError
		switch {
		case c.at == "" && err != nil:
			t.Errorf("%q %q: %v", c.folder, c.form, err)
		case c.at != "" && (!errors.As(err, &refused) || refused.Path != c.at):
			t.Errorf("%q %q: %v, want a refusal at %s", c.folder, c.form, err, c.at)
		}
	}
}
