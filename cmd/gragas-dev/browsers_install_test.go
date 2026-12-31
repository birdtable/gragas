package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
)

// hostSeen runs the pnpm command as the browsers install does, over a
// tools.yaml with one browsers row and the stand-in node, and answers whether
// the child was given PLAYWRIGHT_HOST_PLATFORM_OVERRIDE, and its value.
func hostSeen(t *testing.T, row string) string {
	t.Helper()
	dir := testenv.TempDir(t)
	bin := filepath.Join(dir, "bin")
	installAs(t, bin, "node")
	put(t, dir, "tools.yaml", "browsers:\n  platforms:\n    planted/one: "+row+"\n")
	environ := withoutVars(os.Environ(), []string{"PLAYWRIGHT_HOST_PLATFORM_OVERRIDE"})
	var out, errs bytes.Buffer
	args := []string{"-C", dir, "--tools", bin, "--program", "node", "--tools-yaml", filepath.Join(dir, "tools.yaml"), "--browsers-row", "planted/one", "--", "host-override"}
	if code := runPnpm(context.Background(), environ, args, &out, &errs); code != exitDone {
		t.Fatalf("exit %d: %s", code, errs.String())
	}
	return out.String()
}

// TestARowsHostReachesTheBrowserInstall holds that a browsers row with a host
// hands it to the install's environment, a row without one sets nothing, and
// the Taskfile's install runs through that command.
func TestARowsHostReachesTheBrowserInstall(t *testing.T) {
	t.Parallel()
	tree := "tree: browsers2:" + strings.Repeat("0", 64)
	if got := hostSeen(t, "{"+tree+", host: planted-x64}"); got != "true planted-x64" {
		t.Errorf("a row with a host: the install sees %q, want true planted-x64", got)
	}
	if got := hostSeen(t, "{"+tree+"}"); got != "false " {
		t.Errorf("a row without a host: the install sees %q, want it unset", got)
	}
	b, err := os.ReadFile(filepath.Join("..", "..", "Taskfile.yml"))
	if err != nil {
		t.Fatal(err)
	}
	installs := 0
	for line := range strings.SplitSeq(string(b), "\n") {
		if strings.Contains(line, "cli.js install ") {
			installs++
			if !strings.Contains(line, "--browsers-row {{OS}}/{{ARCH}} -- node_modules/playwright/cli.js install ") {
				t.Errorf("the Taskfile installs the browsers without the row's host: %s", line)
			}
		}
	}
	if installs != 1 {
		t.Errorf("the Taskfile holds %d browser installs, want one", installs)
	}
}
