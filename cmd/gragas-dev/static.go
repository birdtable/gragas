package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/birdtable/gragas/internal/dev/say"
)

// A static member is one of landing's own tasks that the static job on a builder's pull request
// runs on the ubuntu runner, with its timeout, as gragas-dev landing members reads it. when names
// the paths a change must touch for the member to run: none means always. A path ending "/"
// names the folder and all below it; any other names that file, or a file of that name in any
// folder when it starts "*/".
type staticMember struct {
	task, timeout string
	when          []string
}

// staticEverything is the paths whose change runs every member: what each member is run by.
func staticEverything() []string {
	return []string{"Taskfile.yml", ".github/", "tools.yaml", "cmd/gragas-dev/"}
}

// staticMembers is the static job's list, in run order. Most reds that only landing caught came
// from the generated files and from explorer, so both are on the pull request.
func staticMembers() []staticMember {
	return []staticMember{
		{"vet-linux", "15m", nil},
		{"vet-other", "15m", nil},
		{"lint", "20m", nil},
		{"generated-files", "15m", nil},
		{"explorer-format", "5m", staticExplorer()},
		{"explorer-typecheck", "10m", staticExplorer()},
		{"explorer-lint", "10m", staticExplorer()},
		{"explorer-test", "20m", staticExplorer()},
		{"vuln", "10m", staticModules()},
		{"licences", "10m", staticModules()},
	}
}

// staticExplorer is what explorer's checks read beyond explorer/ itself (Taskfile.yml's
// EXPLORER_TEST_INPUTS).
func staticExplorer() []string {
	return []string{
		"explorer/", "presets/prettier/", ".node-version", "tools/.node/",
		"internal/testdata/contract-v1/", "internal/host/assets/contract/fixture/",
	}
}

// staticModules is what vuln and licences read: the module graphs, the package manifests, the
// pinned tools and the pnpm lock.
func staticModules() []string {
	return []string{
		"*/go.mod", "*/go.sum", "*/package.json", "tools/", "explorer/pnpm-lock.yaml",
		"gate/licence-sources.txt", "gate/licences.txt",
	}
}

// staticTouches says whether the changed path p is one the path rule w names.
func staticTouches(w, p string) bool {
	if name, ok := strings.CutPrefix(w, "*/"); ok {
		return p == name || strings.HasSuffix(p, "/"+name)
	}
	if strings.HasSuffix(w, "/") {
		return strings.HasPrefix(p, w)
	}
	return p == w
}

// staticPick is the members to run for a change to the paths changed, as task:timeout. known
// false, a diff that could not be read, runs every member: the job fails closed.
func staticPick(changed []string, known bool) []string {
	all := !known
	for _, p := range changed {
		for _, w := range staticEverything() {
			all = all || staticTouches(w, p)
		}
	}
	var out []string
	for _, m := range staticMembers() {
		run := all || len(m.when) == 0
		for _, p := range changed {
			for _, w := range m.when {
				run = run || staticTouches(w, p)
			}
		}
		if run {
			out = append(out, m.task+":"+m.timeout)
		}
	}
	return out
}

// runStaticMembers is the static-members command: the members of the static job for the
// pull request's merged tree in -C, HEAD, read against its first parent, the base it was merged
// onto, one a line. When HEAD is no merge or git cannot say what changed, it says so on stderr
// and prints every member.
func runStaticMembers(ctx context.Context, environ, args []string, stdout, stderr io.Writer) int {
	talk := &say.Speaker{W: stderr}
	fl := flag.NewFlagSet("static-members", flag.ContinueOnError)
	fl.SetOutput(stderr)
	dir := fl.String("C", ".", "the merged tree")
	if err := fl.Parse(args); err != nil || fl.NArg() != 0 {
		talk.Text(usage)
		return exitUsage
	}
	var changed []string
	known := false
	if _, err := output(ctx, environ, *dir, nil, "git", "rev-parse", "--verify", "--quiet", "HEAD^2^{commit}"); err != nil {
		talk.Text("gragas-dev static-members: HEAD is no merge, so the change is not known; every member runs\n")
	} else if out, err := output(ctx, environ, *dir, nil, "git", "diff", "--name-only", "--no-renames", "HEAD^1", "HEAD"); err != nil {
		talk.Text("gragas-dev static-members: " + err.Error() + "; every member runs\n")
	} else {
		changed, known = strings.Fields(string(out)), true
	}
	picked := staticPick(changed, known)
	(&say.Speaker{W: stdout}).Text(strings.Join(picked, "\n") + "\n")
	talk.Text(fmt.Sprintf("%s%d of %d members for %d changed paths\n", reportMark, len(picked), len(staticMembers()), len(changed)))
	return exitDone
}
