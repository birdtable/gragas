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
	for _, c := range []struct{ name, folder, form, at string }{
		{"the top folder", "", "string", ""},
		{"a folder below", "web/app", "module", ""},
		{"a form of no kind", "", "xml", "/ok/lines/0/form"},
		{"a folder above the project", "../up", "string", "/ok/lines/0/folder"},
		{"a folder from the root", "/abs", "string", "/ok/lines/0/folder"},
	} {
		data := `{"ok":{"files":[{"path":"a","text":"x\n","role":"built","folder":""}],"requires":[],"lines":[{"folder":"` + c.folder + `","file":"a.cfg","at":"","form":"` + c.form + `","target":"a"}],"not_done":[]}}`
		_, err := codec(t).DecodeBuild([]byte(data), "")
		var refused *plugin.AnswerError
		switch {
		case c.at == "" && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.at != "" && (!errors.As(err, &refused) || refused.Path != c.at):
			t.Errorf("%s: %v, want a refusal at %s", c.name, err, c.at)
		}
	}
}
