package main

import (
	"path/filepath"
	"strings"

	"github.com/birdtable/gragas/internal/host/treepin"
)

// nodeToolsTree is the pnpm tree that holds the node tools of tools.yaml.
const nodeToolsTree = "tools/.node"

// nodeToolProblems is why a node tool of tools.yaml (a "from: node" row), as
// installed under tree, is not the package its row pins: the sha256 of the row
// for platform is treepin.Package of node_modules/<package>.
func nodeToolProblems(data []byte, tree, platform string) []string {
	var problems []string
	for line := range strings.SplitSeq(string(data), "\n") {
		id, ok := strings.CutPrefix(line, "  - id: ")
		if !ok {
			continue
		}
		if p := nodeToolProblem(data, strings.TrimSpace(id), tree, platform); p != "" {
			problems = append(problems, p)
		}
	}
	return problems
}

// nodeToolProblem is nodeToolProblems for one row, "" for a row that holds or
// is no node tool.
func nodeToolProblem(data []byte, id, tree, platform string) string {
	lines, _ := goRowLines(data, id)
	node, pkg := false, ""
	for _, line := range lines {
		node = node || line == "    from: node"
		if v, ok := strings.CutPrefix(line, "    package: "); ok {
			pkg = strings.TrimSpace(v)
		}
	}
	if !node {
		return ""
	}
	r := goRow{id: id, noFor: map[string]bool{}, pins: map[string]string{}}
	for _, line := range lines {
		if p := r.read(line); p != "" {
			return strings.Replace(p, "the go tool ", "the node tool ", 1)
		}
	}
	want := r.pins[platform]
	if pkg == "" || want == "" {
		return "the node tool " + id + "'s row in tools.yaml names no package: or pins no sha256 for " + platform
	}
	got, err := treepin.Package(filepath.Join(tree, "node_modules", filepath.FromSlash(pkg)))
	if err != nil {
		return "the node tool " + id + " cannot be read: " + err.Error() + ": run task tools"
	}
	if got != want {
		return "the node tool " + id + "'s installed package has sha256 " + got + " and tools.yaml pins " + want + " for " + platform + ": run task tools, or, after a version bump, measure the pin again"
	}
	return ""
}
