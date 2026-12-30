package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

func shippedWorkflow(t *testing.T) string {
	t.Helper()
	text := ShippedWords().read.Workflow
	if text == "" {
		t.Fatal("no workflow is shipped")
	}
	return text
}

// TestEveryFilledPartStandsOnceInTheShippedWorkflow: init fills the shipped
// text by these parts. Risk: a line of the text changes, a part is no longer
// found, and init prints the text unfilled without saying so.
func TestEveryFilledPartStandsOnceInTheShippedWorkflow(t *testing.T) {
	t.Parallel()
	text := shippedWorkflow(t)
	for _, part := range []string{ciAfterCheckout, ciOwnInstall, ciNodeCopy, ciApproveFrom, ciDigestPlace} {
		if n := strings.Count(text, part); n != 1 {
			t.Errorf("%q stands %d times", part, n)
		}
	}
	// the approval is cut from its first line to the next line that applies
	if _, after, _ := strings.Cut(text, ciApproveFrom); strings.Count(after, ciApproveTo) != 1 {
		t.Errorf("after the approval's first line %q stands %d times", ciApproveTo, strings.Count(after, ciApproveTo))
	}
}

// TestTheWorkflowIsFilledFromTheProject: each thing known is in the file, each
// thing not known is a named place, and the job still runs check so that its
// failing counts.
func TestTheWorkflowIsFilledFromTheProject(t *testing.T) {
	t.Parallel()
	text := shippedWorkflow(t)
	digest := "sha256:" + strings.Repeat("c", 64)
	npm := packageManager{Name: managerNPM}
	for name, c := range map[string]struct {
		fill       ciFill
		has, hasNo []string
	}{
		"nothing to set up": {
			fill:  ciFill{Digest: digest},
			has:   []string{"--digest " + digest + " --apply"},
			hasNo: []string{"setup-node", "setup-go", "copy of node", "Install the project's own", "<the "},
		},
		"no plugin": {
			fill:  ciFill{NoPlugin: true},
			has:   []string{`echo "XDG_STATE_HOME=`, "gragas fetch --apply\n      # gragas check asks"},
			hasNo: []string{"plugin approve", "lock names no plugin"},
		},
		"a digest not known": {has: []string{ciDigestPlace}},
		"npm with its lock and a named node": {
			fill:  ciFill{Node: true, Manager: npm, Locked: true, Waived: true, NodeFile: ".nvmrc"},
			has:   []string{"node-version-file: .nvmrc", "          npm ci --legacy-peer-deps\n", "copy of node"},
			hasNo: []string{"<the version", "<the install"},
		},
		"npm with no lock and no named node": {
			fill: ciFill{Node: true, Manager: npm},
			has:  []string{"node-version: <the version of node>", projectInstallPlace},
		},
		"pnpm with no pinned version": {
			fill: ciFill{Manager: packageManager{Name: managerPNPM}, Locked: true},
			has:  []string{"pnpm/action-setup", "version: <the version of pnpm>", "pnpm install --frozen-lockfile"},
		},
		"go linters": {
			fill: ciFill{GoMod: true, Installs: []string{"go install example.com/a@v1.0.0"}, GoPath: goPathWrite(ShippedWords().read)},
			has: []string{"go-version-file: go.mod", "          go install example.com/a@v1.0.0\n",
				`>> "$GITHUB_PATH"`, "GOTOOLCHAIN: auto"},
		},
		"go linters with no go.mod": {
			fill: ciFill{Installs: []string{"go install example.com/a@v1.0.0"}},
			has:  []string{"go-version: <the version of Go>"},
		},
		"an install gragas cannot write": {
			fill: ciFill{Others: []string{"lint-b"}},
			has:  []string{"<the install of lint-b>"},
		},
	} {
		got := filledWorkflow(text, c.fill)
		for _, s := range c.has {
			if !strings.Contains(got, s) {
				t.Errorf("%s: no %q in\n%s", name, s, got)
			}
		}
		for _, s := range c.hasNo {
			if strings.Contains(got, s) {
				t.Errorf("%s: holds %q", name, s)
			}
		}
		words := ShippedWords().read
		if run := words.ReadCIRun(ownWorkflow, []byte(got), "gragas check --ci", "."); !run.Held {
			t.Errorf("%s: check does not take it: %+v\n%s", name, run, got)
		}
	}
}

// TestTheWorkflowIsGivenWhereACIStarts: init gives the file to a project with
// no CI, adds each tool's line as check asks it, and gives none where the
// project's CI is its own or the plan's lock was not read.
func TestTheWorkflowIsGivenWhereACIStarts(t *testing.T) {
	t.Parallel()
	lines := []model.WiringLine{
		{Kind: model.WiringCI, Text: "gragas check --ci"},
		{Kind: model.WiringRun, Tool: "a", Text: "a ."},
		{Kind: model.WiringCI, Tool: "a", Text: "a --config held ."},
		{Kind: model.WiringRun, Tool: "b", Text: "b ."},
		{Kind: model.WiringCI, Tool: "o", Text: "o --if-asked .", Optional: true},
		{Kind: model.WiringInstall, Tool: "c", Text: "go install example.com/c@${{ secrets.X }}"},
	}
	whole := func(files map[string]string, read bool, lines []model.WiringLine) model.ProjectWiring {
		w := porttest.NewWorld(t)
		f := &ciFacts{tree: w.Ports().Tree, root: w.Seed("proj", files), workflow: shippedWorkflow(t), read: read}
		return f.whole(model.ProjectWiring{Lines: lines})
	}
	got := whole(map[string]string{".git": ""}, true, lines)
	if len(got.Files) != 1 || got.Files[0].File != ownWorkflow || got.Lines[0].Place.File != ownWorkflow {
		t.Fatalf("no CI: %+v", got)
	}
	for line, want := range map[string]int{" a --config held .\n": 1, " a .\n": 0, " b .\n": 0, "--if-asked": 0, "${{ secrets": 0, "<the install of c>": 1} {
		if n := strings.Count(got.Files[0].Text, line); n != want {
			t.Errorf("%q is %d times, want %d, in\n%s", line, n, want, got.Files[0].Text)
		}
	}
	// check reads each tool's step in the file as printed
	words := ShippedWords().read
	for _, line := range []string{"gragas check --ci", "a --config held ."} {
		if run := words.ReadCIRun(ownWorkflow, []byte(got.Files[0].Text), line, "."); !run.Held {
			t.Errorf("check does not find %q: %+v\n%s", line, run, got.Files[0].Text)
		}
	}
	w := porttest.NewWorld(t)
	w.Seed("top", map[string]string{".git": ""})
	below := &ciFacts{tree: w.Ports().Tree, root: w.Seed("top/proj", nil), workflow: shippedWorkflow(t), read: true}
	if got := below.whole(model.ProjectWiring{Lines: lines}); len(got.Files) != 1 || got.Files[0].Text != "" ||
		!strings.Contains(got.Files[0].Unknown, "below the repository's root") {
		t.Errorf("below the root: %+v", got.Files)
	}
	unknown := model.WiringFile{File: ownWorkflow, Unknown: "said before"}
	held := &ciFacts{tree: w.Ports().Tree, root: "top", workflow: shippedWorkflow(t), read: true}
	if got := held.whole(model.ProjectWiring{Lines: lines, Files: []model.WiringFile{unknown}}); len(got.Files) != 1 || got.Files[0] != unknown {
		t.Errorf("a file with no text: %+v", got.Files)
	}
	for name, got := range map[string]model.ProjectWiring{
		"a workflow of its own": whole(map[string]string{".git": "", ".github/workflows/ci.yml": "on: push\n"}, true, lines),
		"GitLab CI":             whole(map[string]string{".git": "", ".gitlab-ci.yml": "a: {}\n"}, true, lines),
		"the lock not read":     whole(map[string]string{".git": ""}, false, lines),
	} {
		if len(got.Files) != 0 {
			t.Errorf("%s: %+v", name, got.Files)
		}
	}
	for name, text := range map[string]string{
		"a table line":            "a --table sha256:" + strings.Repeat("d", 64),
		"a line YAML would break": "a \u2028 b",
		"a line GitHub fills":     "a ${{ secrets.X }}",
	} {
		got := whole(map[string]string{".git": ""}, true, []model.WiringLine{{Kind: model.WiringCI, Tool: "a", Text: text}})
		if len(got.Files) != 1 || got.Files[0].Text != "" || got.Files[0].Unknown == "" {
			t.Errorf("%s: %+v", name, got.Files)
		}
	}
}
