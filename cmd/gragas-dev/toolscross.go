package main

import (
	"context"
	"flag"
	"github.com/birdtable/gragas/internal/dev/say"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// runToolsCross is `tools-cross --platforms goos/goarch,... id=package...`: the
// proof on CI that every system's go tool sum in tools.yaml is the sum its
// build prints. For each system it builds each tool, with tools-go's stated
// build and GOOS and GOARCH of that system, into a folder of its own under
// --bin (goos-goarch), and holds the files to the pins of that system with
// tools-check. The folder of the tools in use is never written to.
func runToolsCross(ctx context.Context, environ, args []string, stdout, stderr io.Writer) int {
	talk := &say.Speaker{W: stderr}
	fl := flag.NewFlagSet("tools-cross", flag.ContinueOnError)
	fl.SetOutput(stderr)
	dir := fl.String("C", ".", "the folder the other paths are read from")
	lock := fl.String("lock", "tools/go.sum", "the lock file the go tools are built from, as go.sum lines")
	pins := fl.String("pins", "tools.yaml", "the file pinning the go tools' builds by sha256, and their ldflags")
	bin := fl.String("bin", ".tools/cross", "the folder each system's tools are built under, one folder a system")
	module := fl.String("module", "tools", "the folder of the tools module, which go build runs in")
	platforms := fl.String("platforms", "", "the systems, goos/goarch, comma separated")
	pairs, err := parseInterspersed(fl, args)
	list := commaList(*platforms)
	if err != nil || len(list) == 0 || len(pairs) == 0 {
		talk.Text(usage)
		return exitUsage
	}
	tools, err := goToolPairs(pairs)
	if err != nil {
		talk.Text("tools-cross: " + err.Error() + "\n")
		return exitUsage
	}
	ids := make([]string, 0, len(tools))
	for _, t := range tools {
		ids = append(ids, t.id)
	}
	out := &say.Speaker{W: stdout}
	failed := false
	for _, p := range list {
		goos, goarch, ok := strings.Cut(p, "/")
		if !ok || goos == "" || goarch == "" {
			talk.Text("tools-cross: a system is goos/goarch, and " + p + " is not\n")
			return exitUsage
		}
		folder := filepath.Join(*bin, goos+"-"+goarch)
		if err := os.MkdirAll(under(*dir, folder), 0o755); err != nil {
			talk.Text("tools-cross: " + err.Error() + "\n")
			return exitFailed
		}
		check := toolsCheckJob{dir: *dir, lock: *lock, pins: *pins, bin: folder, platform: p, environ: environ}
		build := check
		build.environ = overVars(environ, []string{"GOOS=" + goos, "GOARCH=" + goarch})
		problems := toolsGo(ctx, toolsGoJob{check: build, module: *module, tools: tools, build: goBuild}, out)
		check.goTools = ids
		problems = append(problems, toolsCheck(ctx, check, out)...)
		for _, problem := range problems {
			talk.Text("tools-cross: " + p + ": " + problem + "\n")
		}
		if len(problems) > 0 {
			failed = true
		} else {
			out.Text("tools-cross: " + p + " holds its pins\n")
		}
	}
	if failed {
		return exitFailed
	}
	return exitDone
}
