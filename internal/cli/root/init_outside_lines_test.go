package root

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/exit"
)

// TestInitSaysTheTwoOutsideLinesInItsTextAndItsDocument. Risk: a person or a
// program learns how to put a node tool in the project, and not the two lines
// that put it outside, where a pinned find takes it.
func TestInitSaysTheTwoOutsideLinesInItsTextAndItsDocument(t *testing.T) {
	t.Parallel()
	const mod = "\x00asm\x01\x00\x00\x00standin"
	ship := map[string]string{
		"plugins/standin/1.0.0/plugin.json": `{"contract": 4, "needs": [], "kind": "tool", "name": "standin", "version": "1.0.0", "tool": "standin", "tool_versions": ">=1.0.0 <2.0.0", ` +
			`"targets": ["source"], "provides": ["entries"], "delivery": "extend", "extends": true, "warning": false, "resolve_from": "node_modules", "locate": {"manifest": "package.json", "name": "/name", "version": "/version"}, ` +
			`"wiring": {"install": ["npm", "install", "--save-dev", "standin@1.0.0"]}, ` +
			`"programs": [{"id": "standin", "manifest": "node_modules/standin/package.json", "script_at": "/cli/standin", "interpreter": "node", "version_argv": ["--version"], "versions": ">=1.0.0 <2.0.0"}], ` +
			`"wasm": "` + digest.Prefixed([]byte(mod)) + "\"}\n",
		"plugins/standin/1.0.0/plugin.wasm": mod,
	}
	args := []string{"--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base", "--tools", "standin"}
	const install = "npm install --prefix <folder-outside-the-project>/standin standin@1.0.0"
	const entry = "standin@1.0.0: <folder-outside-the-project>/standin/node_modules/.bin/standin"

	text, _ := releasedInit(t, ship, args...)
	if code := text.run(); code != exit.Declined {
		t.Fatalf("the text's plan: exit %d\n%s", code, text.told())
	}
	said := text.sc.output() + sayOf(text)
	for _, want := range []string{install, entry} {
		if !strings.Contains(said, want) {
			t.Errorf("the text does not say %q:\n%s", want, said)
		}
	}

	asked, _ := releasedInit(t, ship, append(args, "--json")...)
	var out bytes.Buffer
	asked.p.Stdout = &out
	if code := asked.run(); code != exit.Declined {
		t.Fatalf("the document's plan: exit %d\n%s", code, asked.told())
	}
	var doc struct {
		Data struct {
			Lines []struct{ Text string }
		}
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("the document: %v\n%s", err, out.String())
	}
	var held []string
	for _, l := range doc.Data.Lines {
		held = append(held, l.Text)
	}
	for _, want := range []string{install, entry} {
		if !slices.Contains(held, want) {
			t.Errorf("data.lines does not hold %q: %q", want, held)
		}
	}
}
