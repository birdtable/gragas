package root

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// mergingTool is the files of a release that ships a plugin of tool, which
// merges the project's project.json into the standin.conf it places.
func mergingTool(tool string) map[string]string {
	at, mod := "plugins/"+tool+"/1.0.0/", "\x00asm\x01\x00\x00\x00"+tool
	manifest := `{"contract":4,"needs":[],"kind":"tool","name":"TOOL","version":"1.0.0","tool":"TOOL","tool_versions":">=1.0.0 <2.0.0",` +
		`"targets":["source"],"provides":["entries","build"],"build":{"names":["standin.conf"],"inputs":["standin.conf"],"mark":false,"own":"project.json"},"delivery":"place","extends":false,"warning":false,"place":["standin.conf"],` +
		`"setting":{"file":"standin.conf","argv":["--config","{file}"]},"programs":[{"id":"TOOL","path":"bin/standin","version_argv":["--version"],"versions":">=1.0.0 <2.0.0"}],"wasm":"` +
		digest.Prefixed([]byte(mod)) + `"}` + "\n"
	return map[string]string{
		"presets/" + tool + "/standin.conf": "lines\n",
		at + "plugin.wasm":                  mod,
		at + "plugin.json":                  strings.ReplaceAll(manifest, "TOOL", tool),
	}
}

// TestAPlansDocumentNamesTheFileItCannotShow: the document init --json ends on,
// over a file only a plugin with no approval can merge, names the tool and the
// file that is not shown, and its next is the line that approves the release's
// plugins. A name the names list holds stands in none of its words.
//
// Risk: a program that reads the plan takes it for whole. Planted: the tool and
// the file left out of the plan's answer.
func TestAPlansDocumentNamesTheFileItCannotShow(t *testing.T) {
	t.Parallel()
	const tool = "zorbquux"
	for name, listed := range map[string]bool{"no names list": false, "a listed name": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j, hash := releasedInit(t, mergingTool(tool), "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base", "--json")
			j.sc.out.Seed(".", map[string]string{".gragas/presets/" + tool + "/project.json": "{}\n"})
			p := porttest.NewStandinPlugin()
			p.Facts.Name, p.Facts.Tool, p.OpenErr = tool, tool, port.ErrNotApproved
			j.sc.out.PluginsOf().Install(string(j.root), model.PluginRef{Name: tool, Version: "1.0.0"}, p)
			file := ".gragas/presets/" + tool + "/standin.conf of the tool " + tool
			if listed {
				names := filepath.Join(testenv.TempDir(t), "names")
				j.sc.out.SeedOutside(names, "^"+tool+"$\n")
				j.p.Config.NamesFile = names
				file = strings.ReplaceAll(file, tool, "<name>")
			}
			var out strings.Builder
			j.p.Stdout = &out
			if code := j.run(); code != exit.Declined {
				t.Fatalf("exit %d, want %d:\n%s", code, exit.Declined, out.String())
			}
			var doc coreapi.Result
			if err := json.Unmarshal([]byte(out.String()), &doc); err != nil {
				t.Fatalf("the document does not read: %v\n%s", err, out.String())
			}
			if want := "not shown and not written: " + file; doc.Ended != string(model.Declined) || !strings.Contains(doc.Msg, want) {
				t.Errorf("the document ends %q on %q, want declined and %q", doc.Ended, doc.Msg, want)
			}
			if next := "gragas plugin approve --from " + lineFrom + " --version 1.0.0 --content-hash " + hash + " --digest sha256:"; !strings.HasPrefix(doc.Next, next) {
				t.Errorf("the document's next is %q, want it to begin %q", doc.Next, next)
			}
			if listed && strings.Contains(out.String(), tool) {
				t.Errorf("the document holds the listed name:\n%s", out.String())
			}
		})
	}
}
