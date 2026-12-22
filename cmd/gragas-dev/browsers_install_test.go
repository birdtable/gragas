package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"mvdan.cc/sh/v3/expand"
	"mvdan.cc/sh/v3/interp"
	"mvdan.cc/sh/v3/syntax"
)

// installLine is the Taskfile's command that places the browsers, with its
// template values filled in for a run under root.
func installLine(t *testing.T, root string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "Taskfile.yml"))
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(string(b), "\n") {
		quoted, ok := strings.CutPrefix(strings.TrimSpace(line), "- cmd: ")
		if !ok || !strings.Contains(quoted, "cli.js install ") {
			continue
		}
		cmd, err := strconv.Unquote(quoted)
		if err != nil {
			t.Fatal(err)
		}
		return strings.NewReplacer("{{.GATE}}", "gate", "{{OS}}/{{ARCH}}", "planted/one", "{{.ROOT_DIR}}", filepath.ToSlash(root),
			"{{.TOOLS}}", "tools", "{{exeExt}}", "").Replace(cmd)
	}
	t.Fatal("the Taskfile holds no command that installs the browsers")
	return ""
}

// installEnv runs the install line over a tools.yaml with one browsers row,
// gate answering as gragas-dev does, and says what the install's environment
// holds under PLAYWRIGHT_HOST_PLATFORM_OVERRIDE and whether it was set.
func installEnv(t *testing.T, row string) (string, bool) {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "explorer"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "tools.yaml"), []byte("browsers:\n  platforms:\n    planted/one: "+row+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var value string
	var set, installed bool
	handler := func(ctx context.Context, args []string) error {
		hc := interp.HandlerCtx(ctx)
		switch args[0] {
		case "gate":
			if code := runBrowsers(append([]string{"-C", root}, args[2:]...), hc.Stdout, io.Discard); code != exitDone {
				return interp.ExitStatus(code)
			}
			return nil
		case "tools/node":
			v := hc.Env.Get("PLAYWRIGHT_HOST_PLATFORM_OVERRIDE")
			value, set, installed = v.String(), v.IsSet() && v.Exported, true
			return os.MkdirAll(filepath.Join(root, filepath.FromSlash(browsersFolder), "one"), 0o755)
		}
		t.Errorf("the install line runs %q", args)
		return interp.ExitStatus(1)
	}
	file, err := syntax.NewParser().Parse(strings.NewReader(installLine(t, root)), "")
	if err != nil {
		t.Fatal(err)
	}
	runner, err := interp.New(interp.Dir(root), interp.Env(expand.ListEnviron()), interp.StdIO(nil, io.Discard, io.Discard),
		interp.ExecHandlers(func(interp.ExecHandlerFunc) interp.ExecHandlerFunc { return handler }))
	if err != nil {
		t.Fatal(err)
	}
	if err := runner.Run(context.Background(), file); err != nil || !installed {
		t.Fatalf("the install line: %v, installed %v", err, installed)
	}
	return value, set
}

// TestARowsHostReachesTheBrowserInstall holds that a browsers row with a host
// hands it to Playwright's install, and a row without one sets nothing.
func TestARowsHostReachesTheBrowserInstall(t *testing.T) {
	t.Parallel()
	tree := "tree: browsers2:" + strings.Repeat("0", 64)
	if got, set := installEnv(t, "{"+tree+", host: planted-x64}"); !set || got != "planted-x64" {
		t.Errorf("a row with a host: %q, set %v, want planted-x64", got, set)
	}
	if got, set := installEnv(t, "{"+tree+"}"); set {
		t.Errorf("a row without a host set %q", got)
	}
}
