package coreapi

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAToolsCILineWithALoginGivesNoWorkflow: the CI line of a tool whose plugin's
// run line holds a login is held back, and so is the whole workflow it is a step
// of, with a names list and with none. A line with no login is given in both.
// Risk: a password a plugin ships is saved into a workflow, or printed into a log.
func TestAToolsCILineWithALoginGivesNoWorkflow(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("proj", map[string]string{".git": "", "a.lint": "x"})
	files := wiredAt(w.Ports().Tree, root)
	files.judged = filesToJudge("a.lint")
	for name, c := range map[string]struct {
		line string
		held bool
	}{
		"a login":                   {"lint --from " + lineLogin, true},
		"a login and a hidden name": {"lint quux --from " + lineLogin, true},
		"no login":                  {"lint --from https://host.example/x", false},
	} {
		lines, err := toolLines("lint", plugin.Tool{Wiring: &plugin.Wiring{RunLine: &c.line, Judges: []string{"*.lint"}}}, ProjectWiringAsk{Words: ShippedWords()}, files)
		if err != nil {
			t.Fatal(err)
		}
		f := &ciFacts{tree: w.Ports().Tree, root: root, workflow: shippedWorkflow(t), read: true, noPlugin: true}
		filled := f.whole(model.ProjectWiring{Lines: lines})
		if len(filled.Files) != 1 || !strings.Contains(filled.Files[0].Text, "          "+c.line+"\n") {
			t.Fatalf("%s: before it is said the workflow lacks the line: %+v", name, filled.Files)
		}
		for list, mask := range map[string]func(string) string{"no list": asIs, "a list": listsQuux} {
			got := SaidWiring(mask, filled)
			doc, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(doc), lineSecret) {
				t.Errorf("%s, %s: the password stands in %s", name, list, doc)
			}
			wantLine, wantText, wantWhy := c.line, filled.Files[0].Text, ""
			if c.held {
				wantLine, wantText, wantWhy = heldLogin, "", heldLogin
			}
			steps := 0
			for _, l := range got.Lines {
				if l.Kind != model.WiringCI {
					continue
				}
				steps++
				if l.Text != wantLine {
					t.Errorf("%s, %s: the CI line says %q, want %q", name, list, l.Text, wantLine)
				}
			}
			if steps != 1 {
				t.Errorf("%s, %s: %d CI lines in %+v, want one", name, list, steps, got.Lines)
			}
			if file := got.Files[0]; file.Text != wantText || file.Unknown != wantWhy {
				t.Errorf("%s, %s: the file says %q, want %q, with the text\n%s", name, list, file.Unknown, wantWhy, file.Text)
			}
		}
	}
}

// TestAnUpgradeComparesNoToolsCIStep: what an upgrade compares holds a tool's run
// line and not its CI step, which is the same command. Risk: an upgrade says one
// changed command twice.
func TestAnUpgradeComparesNoToolsCIStep(t *testing.T) {
	t.Parallel()
	line := "lint run"
	m := plugin.Tool{Wiring: &plugin.Wiring{RunLine: &line, Judges: []string{"*.lint"}}}
	w := porttest.NewWorld(t)
	files := wiredAt(w.Ports().Tree, w.Seed("proj", map[string]string{".git": "", "a.lint": "x"}))
	files.judged = filesToJudge("a.lint")
	side, err := sideOf(ProjectWiringAsk{Tools: []string{"lint"}, Released: map[string]plugin.Tool{"lint": m}, Line: plainWords}, files, nil)
	if err != nil {
		t.Fatal(err)
	}
	runs := 0
	for _, l := range side.lines {
		if l.Kind == model.WiringCI {
			t.Errorf("a CI step is compared: %+v", l)
		}
		if l.Kind == model.WiringRun && l.Text == line {
			runs++
		}
	}
	if runs != 1 {
		t.Errorf("%d run lines in %+v, want one", runs, side.lines)
	}
}
