package coreapi

// What the whole workflow takes from the plan of init and from the project.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// ciFacts is what the whole workflow takes from the plan of init and the project.
type ciFacts struct {
	tree port.Tree
	root model.Root
	// workflow is the shipped text, and goPath the line of it that puts the
	// folder of Go's programs on PATH
	workflow, goPath string
	// goBin and fileStep are the words' GoBin and ToolsFile
	goBin, fileStep []string
	// digest is the one over the plugins of the plan's lock, "" where the plan
	// does not say it; read says that lock was read: until then neither it nor
	// noPlugin is known
	digest         string
	read, noPlugin bool
	// released are the manifests of the release the plan is of, whose grants say
	// where a program lies
	released map[string]modelplugin.Tool
	// packages makes the lines of each package's own config
	packages packageLines
}

// start forgets the plan before.
func (f *ciFacts) start() { f.digest, f.read, f.noPlugin = "", false, false }

// then reads the plan's lock and answers refused, or why the lock could not be read.
func (f *ciFacts) then(targets []model.Target, say func(string) string, refused error) error {
	f.start()
	at := slices.IndexFunc(targets, func(t model.Target) bool { return t.Path == lockPath() })
	if at < 0 {
		return refused
	}
	lock, err := project.ReadLockRecord(lockPath(), targets[at].Data)
	if err != nil {
		return fmt.Errorf("init: the lock of the plan: %w", err)
	}
	step, sum, err := ciApproval(lockPlugins(lock), say)
	if err != nil {
		return err
	}
	// a digest the plan does not say is not written either
	if sum != "" && strings.Contains(step, string(sum)) {
		f.digest = string(sum)
	}
	f.read, f.noPlugin = true, sum == ""
	return refused
}

// whole is w with the shipped workflow filled, or with why it is not given.
func (f *ciFacts) whole(w model.ProjectWiring) model.ProjectWiring {
	if f == nil || !f.read {
		return w
	}
	files := wiredAt(f.tree, f.root)
	w, at := f.started(w, files)
	if at < 0 {
		return w
	}
	w.Files = slices.Clone(w.Files)
	fill, why := f.fill(w.Lines, files)
	if why != "" {
		w.Files[at] = model.WiringFile{File: ownWorkflow, Unknown: why}
		return w
	}
	w.Files[at].Text = filledWorkflow(w.Files[at].Text, fill)
	w.Files[at].Approves = fill.Digest != "" && !fill.NoPlugin
	return w
}

// started is w with the workflow among its files, and where it is there, -1
// where there is none to fill. A project with no CI gragas knows gets it too:
// the file is where its CI starts.
func (f *ciFacts) started(w model.ProjectWiring, files wired) (model.ProjectWiring, int) {
	at := slices.IndexFunc(w.Files, func(file model.WiringFile) bool { return file.File == ownWorkflow })
	switch {
	case at >= 0 && w.Files[at].Text == "":
		return w, -1
	case at >= 0:
		return w, at
	case !files.hasNoCI():
		return w, -1
	case files.above != nil:
		// GitHub reads workflows at the repository's root alone, where each step runs in the root's folder
		w.Files = append(slices.Clone(w.Files), model.WiringFile{File: ownWorkflow,
			Unknown: "no whole workflow: the project is in a folder below the repository's root, and GitHub reads workflows at the root alone"})
		return w, -1
	case f.workflow == "":
		return w, -1
	}
	place := files.in(model.WiringAsEntry, ownWorkflow, "/jobs/gragas/steps")
	w.Lines = slices.Clone(w.Lines)
	for i, l := range w.Lines {
		if l.Kind == model.WiringCI {
			w.Lines[i] = atPlace(l, place, "the whole file holds it")
		}
	}
	w.Files = append(slices.Clone(w.Files), model.WiringFile{File: ownWorkflow, Text: f.workflow})
	return w, len(w.Files) - 1
}

// hasNoCI says whether the project has no workflow and no GitLab CI, so that
// the shipped workflow is where its CI starts.
func (w wired) hasNoCI() bool {
	return w.repo != nil && !w.hasWorkflow() && !w.holds(".gitlab-ci.yml") && !w.holds(ownWorkflow)
}

// fill is what the workflow takes from the printed lines and the project's
// files, or why one of the lines cannot be a step of it.
func (f *ciFacts) fill(lines []model.WiringLine, files wired) (ciFill, string) {
	out := ciFill{GoPath: f.goPath, GoBin: f.goBin, FileStep: f.fileStep, Digest: f.digest, NoPlugin: f.noPlugin, Manager: packageManagerBelow(files.repo, files.above), GoMod: files.holds("go.mod")}
	npmLock := files.holds("package-lock.json") || files.holds("npm-shrinkwrap.json")
	out.Locked = out.Manager.Name == managerNPM && npmLock || out.Manager.Name == managerPNPM && files.holds("pnpm-lock.yaml")
	for _, name := range []string{".nvmrc", ".node-version"} {
		if out.NodeFile == "" && files.holds(name) {
			out.NodeFile = name
		}
	}
	f.takePrograms(&out, lines)
	for _, l := range lines {
		switch {
		case l.Optional:
		case l.Kind == model.WiringCI && l.Text == nodeStep()[0]:
			out.Node = true
		case l.Kind == model.WiringCI && l.Tool != "":
			if strings.Contains(l.Text, "sha256:") {
				return out, "no whole workflow: the line of " + l.Tool + " holds the digest of a table, and check asks for such a step first and alone"
			}
			if unwritable(l.Text) {
				return out, "no whole workflow: the line of " + l.Tool + " cannot be written into one"
			}
			out.Tools = append(out.Tools, l.Text)
		case l.Kind == model.WiringInstall:
			out.takeInstall(l)
		}
	}
	return out, ""
}

// readReleased is the tools of a release a plan was already made of: initPlan
// refuses one whose manifests cannot be read.
func readReleased(tree port.Tree, held release.Fetched) map[string]modelplugin.Tool {
	tools, err := releasedTools(tree, held)
	if err != nil {
		return nil
	}
	return tools
}

// takePrograms takes, once for each tool with an install line, what check
// starts of it from the release's manifest.
func (f *ciFacts) takePrograms(c *ciFill, lines []model.WiringLine) {
	taken := map[string]bool{}
	for _, l := range lines {
		if m, ok := f.released[l.Tool]; ok && l.Kind == model.WiringInstall && !l.Optional && !taken[l.Tool] {
			taken[l.Tool] = true
			c.takeProgram(l.Tool, m)
		}
	}
}

// takeInstall puts an install line where the workflow has it.
func (c *ciFill) takeInstall(l model.WiringLine) {
	switch words := strings.Fields(l.Text); {
	case l.Place.How == model.WiringAsEntry:
		// the entry that names a program kept outside the project, for a person's own settings
	case unwritable(l.Text):
		c.Others = append(c.Others, l.Tool)
	case strings.HasPrefix(l.Text, "go install "):
		c.Installs = append(c.Installs, l.Text)
	case strings.HasPrefix(l.Text, "mkdir ") || strings.HasPrefix(l.Text, "go mod init "):
		// the module they make is committed with the project
	case len(words) > 0 && (words[0] == managerNPM || words[0] == managerPNPM) &&
		(slices.Contains(words, "-g") || slices.Contains(words, "--global")):
		// no lock file holds what is installed for the whole runner
		c.Global = append(c.Global, l.Text)
	case len(words) > 0 && (words[0] == managerNPM || words[0] == managerPNPM):
		// the lock file holds what the line installed, and npm ci needs the line's waiver too
		c.Printed = c.Printed || words[0] == managerNPM && !slices.Contains(words, "--prefix")
		c.Waived = c.Waived || slices.Contains(words, peerWaiver)
	default:
		c.Others = append(c.Others, l.Tool)
	}
}

// toolCILine is the line check asks a CI step to run, from where check takes it.
// An upgrade does not compare it: it names the run line and the CI's own words.
func toolCILine(tool string, m modelplugin.Tool, ask ProjectWiringAsk, files wired) []model.WiringLine {
	ci, _ := commandInCI(tool, m, runWords{Package: ask.Package, Table: ask.Table}, asIs)
	asked := files.judged.nothing(m) == "" || judgesNewWorkflow(m, ask, files)
	if ci == "" || !asked || files.noModule(tool, m) != "" {
		return nil
	}
	return []model.WiringLine{atPlace(model.WiringLine{Kind: model.WiringCI, Tool: tool, Text: ci}, files.ci(), "one step of your CI, after the install")}
}

// askedHere is why init prints no line of m, "" where it prints them.
// forWorkflow is set where the only file m has to judge is the workflow init is
// about to give.
func askedHere(m modelplugin.Tool, ask ProjectWiringAsk, files wired) (why string, forWorkflow bool) {
	why = files.judged.nothing(m)
	if why != "" && ask.wholeWorkflow && judgesNewWorkflow(m, ask, files) {
		return "", true
	}
	return why, false
}

// givesWorkflow says whether every CI line of tools can be a step of the
// workflow init gives: with one that cannot (ciFacts.fill), it gives none.
func givesWorkflow(tools []string, ask ProjectWiringAsk, files wired) bool {
	return !slices.ContainsFunc(tools, func(tool string) bool {
		return slices.ContainsFunc(toolCILine(tool, ask.Released[tool], ask, files), func(l model.WiringLine) bool { return !stepOfWorkflow(l.Text) })
	})
}

// stepOfWorkflow says whether text, a tool's CI line, can be a step of the
// whole workflow.
func stepOfWorkflow(text string) bool { return !strings.Contains(text, "sha256:") && !unwritable(text) }

// judgesNewWorkflow says whether m judges the workflow init is about to give
// whole: once that is saved, check asks for the step of the tool.
func judgesNewWorkflow(m modelplugin.Tool, ask ProjectWiringAsk, files wired) bool {
	if m.Wiring == nil || ask.Words.read.Workflow == "" || files.above != nil || !files.hasNoCI() {
		return false
	}
	return slices.ContainsFunc(m.Wiring.Judges, func(glob string) bool { return project.PathGlob(glob, ownWorkflow) })
}

// goPathWrite is the line of init's own writes that names GOPATH.
func goPathWrite(words project.Words) string {
	at := slices.IndexFunc(words.OwnWrites, func(line string) bool { return strings.Contains(line, "GOPATH") })
	if at < 0 {
		return ""
	}
	return words.OwnWrites[at]
}

// perPackage is w with the packages' lines after their tools' root lines.
func (f *ciFacts) perPackage(w model.ProjectWiring) model.ProjectWiring {
	if f == nil || len(f.packages.dirs) == 0 {
		return w
	}
	return f.packages.afterRoot(w, f.released, wiredAt(f.tree, f.root))
}
