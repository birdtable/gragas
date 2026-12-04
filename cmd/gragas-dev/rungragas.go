package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/birdtable/gragas/internal/dev/say"
)

const runGragasUsage = `usage: gragas-dev run-gragas [-call-limit duration] -- gragas args
`

// runGragasTimeout ends a gragas run-gragas starts that hangs. It is a backstop past the longest step the Taskfile
// gives one, the rulebook member's 30 minutes, whose own timeout ends it first.
const runGragasTimeout = 35 * time.Minute

// runRunGragas is `run-gragas`: gragas built from the module in the folder the command runs in, as preset-plugins
// builds it (buildGragas), and run there with the words after "-- gragas", in the caller's environment, its streams and
// its exit code passed through. The line names the program it runs, so a task's command reads as the gragas run it is,
// and the tier table's check member ("gragas check") finds it. A call limit past zero is stamped on that build as main's callLimit, so a member that runs
// gragas over a real preset on a loaded CI runner holds each plugin call to CI's bound; with none, nothing is stamped
// and the binary holds the product's limit. The Taskfile names no stamp of its own (TestNoReleaseBuildStampsACallLimit),
// so a task gives a limit only through here or preset-plugins.
func runRunGragas(ctx context.Context, environ []string, args []string, stdout, stderr io.Writer) int {
	talk := &say.Speaker{W: stderr}
	fl := flag.NewFlagSet("run-gragas", flag.ContinueOnError)
	fl.SetOutput(stderr)
	limit := fl.Duration("call-limit", 0, "the time limit of one plugin call the gragas this run builds holds, for a CI run that bounds its own calls; none is the product's")
	// Flags end at the first "--", the word after it names gragas, and every word after that is gragas's own, whatever
	// it looks like.
	cut := slices.Index(args, "--")
	if cut < 0 || len(args) < cut+3 || args[cut+1] != "gragas" {
		talk.Text(runGragasUsage)
		return exitUsage
	}
	if err := fl.Parse(args[:cut]); err != nil || fl.NArg() != 0 || *limit < 0 {
		talk.Text(runGragasUsage)
		return exitUsage
	}
	return gragasRun{src: ".", limit: *limit, args: args[cut+2:]}.do(ctx, environ, stdout, stderr)
}

// gragasRun is one run of run-gragas: the module gragas is built from and run in, the call limit stamped on the build
// (none when it is zero), and the words gragas is given.
type gragasRun struct {
	src   string
	limit time.Duration
	args  []string
}

// do builds gragas from the module at g.src, its plugin calls held to g.limit when it is past zero, and runs it in
// g.src with g.args and environ. A build that fails is red and runs nothing.
func (g gragasRun) do(ctx context.Context, environ []string, stdout, stderr io.Writer) (code int) {
	talk := &say.Speaker{W: stderr}
	tmp, err := os.MkdirTemp("", "gragas-run-gragas-")
	if err != nil {
		talk.Text("gragas-dev run-gragas: " + err.Error() + "\n")
		return exitFailed
	}
	defer func() {
		if err := os.RemoveAll(tmp); err != nil {
			talk.Text("gragas-dev run-gragas: the build's folder was not removed: " + err.Error() + "\n")
			code = exitFailed
		}
	}()
	report := filepath.Join(tmp, callReportName)
	gragas, err := buildGragas(ctx, environ, g.src, tmp, stamps{limit: g.limit, report: report})
	if err != nil {
		talk.Text("gragas-dev run-gragas: gragas was not built: " + err.Error() + "\n")
		return exitFailed
	}
	res, err := progRun{name: gragas, dir: g.src, args: g.args, env: environ, timeout: runGragasTimeout, stdout: stdout, stderr: stderr}.do(ctx)
	code, why := taskEnd(res.Code, err)
	if why != "" {
		talk.Text("gragas-dev run-gragas: gragas " + why + "\n")
	}
	raw, err := os.ReadFile(report)
	if errors.Is(err, fs.ErrNotExist) {
		raw, err = nil, nil
	}
	for _, l := range slowestLines(raw, err) {
		talk.Text(l + "\n")
	}
	return code
}
