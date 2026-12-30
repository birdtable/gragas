package coreapi

// The shipped workflow filled from the project and the plan of init. What is not
// known stays a named place in < >, so there is always a whole file.

import (
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"slices"
	"strconv"
	"strings"
)

// The actions that set the tools up, each held by commit.
const (
	useSetupGo   = "actions/setup-go@b7ad1dad31e06c5925ef5d2fc7ad053ef454303e # v7.0.0"
	useSetupNode = "actions/setup-node@8fccf151e3ba8038c300f83b40c8fd1e94f9c5ce # v7.2.0"
	useSetupPnpm = "pnpm/action-setup@73e46992e05b19abd31f2f3c20e0e7370d762115 # v6.1.1"
)

// The parts of the shipped workflow that are filled or left out.
const (
	ciAfterCheckout = "          fetch-depth: 0\n"
	ciOwnInstall    = "      # Install the project's own packages here (npm ci, pnpm install), before\n" +
		"      # its linters' steps: gragas installs none.\n"
	ciNodeCopy = "      # Leave this step out where no tool of the project runs as node.\n" +
		"      - name: a copy of node in a folder others cannot write\n" +
		"        run: install -m 755 \"$(command -v node)\" \"$RUNNER_TEMP/gragas-bin/node\"\n"
	ciApproveFrom = "      # Leave this step out where the lock names no plugin.\n"
	ciApproveTo   = " --apply\n"
	ciDigestPlace = "sha256:<the digest the plan printed>"
)

const projectInstallPlace = "<the install of the project's packages>"

// installsByName starts a step that installs packages by name, each at one exact
// version, which zizmor's audit adhoc-packages names, and says why that one audit
// is left out.
const installsByName = "      # zizmor's adhoc-packages is left out here: the version named is exact, and the program\n" +
	"      # is installed outside the checkout, where gragas looks for it. The packages below it\n" +
	"      # are held by no lock file.\n" +
	"      - run: | # zizmor: ignore[adhoc-packages]\n"

// ciFill is what the shipped workflow is filled with.
type ciFill struct {
	Digest   string // the digest over the lock's plugins; "" keeps its place
	NoPlugin bool   // the lock names no plugin
	Manager  packageManager
	Locked   bool     // the manager's lock file is there
	Waived   bool     // an npm install line keeps the waiver of npm's peer check
	Node     bool     // a tool runs as node
	NodeFile string   // the project's file that names node's version
	GoMod    bool     // the project has a go.mod
	Installs []string // the go install lines
	GoPath   string   // the line that puts what they install on PATH
	GoBin    []string // the folder they are installed in, as the job names it
	FileStep []string // the lines of the step that writes the tools file
	Global   []string // the npm and pnpm lines that install for the whole runner
	Others   []string // the tools whose install has no step gragas can write
	Outside  []string // the npm lines that put a program outside the checkout
	Machine  []string // the tools file's entries, one for each program a step installs
	Printed  bool     // init prints an npm line that writes the project's lock file
	Tools    []string // the tools' lines, as check asks for them
}

// filledWorkflow is the shipped workflow with fill in it.
func filledWorkflow(workflow string, fill ciFill) string {
	text := strings.Replace(workflow, ciAfterCheckout, ciAfterCheckout+fill.setUp(), 1)
	text = strings.Replace(text, ciOwnInstall, fill.install(), 1)
	if !fill.Node {
		text = strings.Replace(text, ciNodeCopy, "", 1)
	}
	switch {
	case fill.NoPlugin:
		before, rest, from := strings.Cut(text, ciApproveFrom)
		// the step's last line is the approval that applies
		_, after, to := strings.Cut(rest, ciApproveTo)
		if from && to {
			text = before + after
		}
	case fill.Digest != "":
		text = strings.Replace(text, ciDigestPlace, fill.Digest, 1)
	}
	for _, line := range fill.Tools {
		text += runStep(line)
	}
	return text
}

// runStep is a step that runs commands, in a block, so that YAML reads none of their signs.
func runStep(commands ...string) string {
	return "      - run: |\n" + block(commands)
}

// block is commands as the lines of a step's block.
func block(commands []string) string {
	return "          " + strings.Join(commands, "\n          ") + "\n"
}

// installStep is the step that runs lines. It leaves the audit out only where
// each package they name is at one exact version, so that zizmor names the rest.
func installStep(lines []string) string {
	for _, line := range lines {
		if !exactPackages(line) {
			return runStep(lines...)
		}
	}
	return installsByName + block(lines)
}

// exactPackages says whether line, a manager's install, names a package and
// each it names at one exact version.
func exactPackages(line string) bool {
	var words []string
	folder := false
	for w := range strings.FieldsSeq(line) {
		if !folder && !strings.HasPrefix(w, "-") {
			words = append(words, w)
		}
		folder = w == "--prefix"
	}
	// the manager and its verb, then the packages
	return len(words) > 2 && !slices.ContainsFunc(words[2:], func(w string) bool {
		at := strings.LastIndex(w, "@")
		return at < 1 || !release.ExactVersion(w[at+1:])
	})
}

// setUp is the steps that set up Go, pnpm and node.
func (c ciFill) setUp() string {
	var out string
	if c.GoMod || len(c.Installs) > 0 {
		version := "go-version-file: go.mod"
		if !c.GoMod {
			version = "go-version: <the version of Go>"
		}
		out += "      - uses: " + useSetupGo + "\n        with:\n          " + version + "\n          cache: false\n"
	}
	if c.Manager.Name == managerPNPM {
		out += "      - uses: " + useSetupPnpm + "\n"
		if c.Manager.version == "" {
			out += "        with:\n          version: <the version of pnpm>\n"
		}
	}
	if c.Node || c.Manager.Name != "" || len(c.Global) > 0 || len(c.Outside) > 0 || c.fromPrinted() {
		version := "node-version: <the version of node>"
		if c.NodeFile != "" {
			version = "node-version-file: " + c.NodeFile
		}
		out += "      - uses: " + useSetupNode + "\n        with:\n          " + version + "\n          package-manager-cache: false\n"
	}
	return out
}

// startsBelow says whether a tool's line starts a file of the project's packages.
func (c ciFill) startsBelow() bool {
	return slices.ContainsFunc(c.Tools, func(line string) bool { return strings.Contains(line, "node_modules/") })
}

// fromPrinted says whether the project's packages come only from the line init
// prints: nothing names a manager yet, and that line is npm's.
func (c ciFill) fromPrinted() bool {
	return c.Manager.Name == "" && c.Manager.Why == "" && c.Printed && (c.Node || c.startsBelow())
}

// install is the project's own install, then the linters no lock file holds.
func (c ciFill) install() string {
	var out string
	switch {
	case c.Manager.Name == managerNPM && c.Locked && c.Waived:
		out = runStep("npm ci " + peerWaiver)
	case c.Manager.Name == managerNPM && c.Locked:
		out = runStep("npm ci")
	case c.Manager.Name == managerPNPM && c.Locked:
		out = runStep("pnpm install --frozen-lockfile")
	case c.fromPrinted() && c.Waived:
		out = runStep("npm ci " + peerWaiver)
	case c.fromPrinted():
		out = runStep("npm ci")
	case c.Manager.Name != "" || c.Manager.Why != "" || c.Node || c.startsBelow():
		out = runStep(projectInstallPlace)
	}
	if len(c.Installs) > 0 {
		// a linter may ask a newer Go than the module names
		out += "      - name: the linters at the version their plugin names\n        env:\n          GOTOOLCHAIN: auto\n" +
			"        run: |\n          " + strings.Join(append(slices.Clone(c.Installs), c.GoPath), "\n          ") + "\n"
	}
	for _, lines := range [][]string{c.Global, c.Outside} {
		if len(lines) > 0 {
			out += installStep(lines)
		}
	}
	for _, tool := range c.Others {
		out += runStep("<the install of " + tool + ">")
	}
	return out + c.toolsFile()
}

// toolsFile is the step that names, for check, each program the steps before it
// installed. It is the account's own, whose folder no env of a step moves: a
// step that moves it ends the reading of init's line that names GOPATH.
func (c ciFill) toolsFile() string {
	if len(c.Machine) == 0 {
		return ""
	}
	entries := strings.Join(c.Machine, ",\n          ")
	return strings.Replace(strings.Join(c.FileStep, "\n"), project.ToolsPlace, entries, 1) + "\n"
}

// unwritable says whether line cannot stand in a workflow as it is: YAML may
// break a line at what is not printable, and GitHub fills ${{ before it runs.
func unwritable(line string) bool {
	return line == "" || strings.ContainsFunc(line, func(r rune) bool { return !strconv.IsPrint(r) }) || strings.Contains(line, "${{")
}
