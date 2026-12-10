package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/birdtable/gragas/internal/dev/say"
)

// shardRunLimit ends a go test of a shard that outlives its own -timeout.
const shardRunLimit = 90 * time.Minute

// shardEvent is the part of one line of go test -json the verdict reads.
type shardEvent struct {
	Action  string
	Package string
	Test    string
	Output  string
}

// readShardEvents is each line of r that is a go test -json event; any other line is left out.
func readShardEvents(r io.Reader) []shardEvent {
	var out []shardEvent
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for sc.Scan() {
		var e shardEvent
		if json.Unmarshal(sc.Bytes(), &e) == nil && e.Action != "" {
			out = append(out, e)
		}
	}
	return out
}

// shardSystems are the systems a skip's reason may name, each as go-task's OS gives it and as
// the reason writes it.
func shardSystems() [][2]string {
	return [][2]string{{"linux", "Linux"}, {"darwin", "macOS"}, {"windows", "Windows"}, {"freebsd", "FreeBSD"}}
}

// skipNames matches the end of a skip's reason that says which systems the test is for:
// "on <system> alone", "on <system> and <system> alone" or "on <system>, <system> and <system> alone".
var skipNames = regexp.MustCompile(`\bon ((?:Linux|macOS|Windows|FreeBSD)(?:(?:, and |, | and )(?:Linux|macOS|Windows|FreeBSD))*) alone\s*$`)

// skipLine matches a line a test logged: its file, line number and text.
var skipLine = regexp.MustCompile(`_test\.go:[0-9]+: `)

// shardCounts is what a shard's events say.
type shardCounts struct {
	passed, failed, skipped, elsewhere int
}

// lastLogged is, for each test of events, the last line it logged.
func lastLogged(events []shardEvent) map[string]string {
	last := map[string]string{}
	for _, e := range events {
		if e.Test != "" && e.Action == "output" && skipLine.MatchString(e.Output) {
			last[e.Package+" "+e.Test] = e.Output
		}
	}
	return last
}

// forAnotherSystem says whether reason ends "on <system> alone", or a list of systems, and names
// no system that is runner's.
func forAnotherSystem(reason, runner string) bool {
	m := skipNames.FindStringSubmatch(reason)
	if m == nil {
		return false
	}
	for name := range strings.FieldsFuncSeq(m[1], func(r rune) bool { return r == ',' || r == ' ' }) {
		if name == runner {
			return false
		}
	}
	return true
}

// countShard counts the tests of events that passed, failed and skipped, and how many of the
// skips are for another system than runner's: a skip whose reason, the last line the test logged,
// is forAnotherSystem. Any other skip proves nothing on the runner.
func countShard(events []shardEvent, runner string) shardCounts {
	var c shardCounts
	last := lastLogged(events)
	for _, e := range events {
		if e.Test == "" {
			continue
		}
		switch e.Action {
		case "pass":
			c.passed++
		case "fail":
			c.failed++
		case "skip":
			c.skipped++
			if forAnotherSystem(last[e.Package+" "+e.Test], runner) {
				c.elsewhere++
			}
		}
	}
	return c
}

// failedTestOutput is the output of each test of events that failed or skipped.
func failedTestOutput(events []shardEvent) string {
	bad := map[string]bool{}
	for _, e := range events {
		if e.Test != "" && (e.Action == "fail" || e.Action == "skip") {
			bad[e.Package+" "+e.Test] = true
		}
	}
	var b strings.Builder
	for _, e := range events {
		if e.Action == "output" && e.Test != "" && bad[e.Package+" "+e.Test] {
			b.WriteString(strings.ReplaceAll(e.Output, "\r", ""))
		}
	}
	return b.String()
}

// packageEnd is what a package that failed with no test of its own failing wrote: the head of its
// panic, which names the tests still running, and the end of all it wrote, which the panic's
// goroutines can push the head out of.
func packageEnd(events []shardEvent, pkg string) string {
	var lines []string
	for _, e := range events {
		if e.Package == pkg && e.Action == "output" {
			lines = append(lines, strings.Split(strings.TrimRight(strings.ReplaceAll(e.Output, "\r", ""), "\n"), "\n")...)
		}
	}
	var b strings.Builder
	for i, l := range lines {
		if strings.HasPrefix(l, "panic: ") {
			b.WriteString(strings.Join(lines[i:min(i+40, len(lines))], "\n") + "\n")
			break
		}
	}
	fmt.Fprintf(&b, "... the end of what %s wrote:\n", pkg)
	b.WriteString(strings.Join(lines[max(0, len(lines)-60):], "\n") + "\n")
	return b.String()
}

// shardOutput is what the shard prints of events: failedTestOutput, then packageEnd of each
// package that failed with no test of its own named, each under a line that names it with suffix.
func shardOutput(events []shardEvent, suffix string) string {
	var b strings.Builder
	b.WriteString(failedTestOutput(events))
	seen := map[string]bool{}
	for _, e := range events {
		if e.Test == "" && e.Action == "fail" && !seen[e.Package] {
			seen[e.Package] = true
			fmt.Fprintf(&b, "FAIL %s%s\n%s", e.Package, suffix, packageEnd(events, e.Package))
		}
	}
	return b.String()
}

// shardRun is one go test run of a shard: its events, and whether go test ended with success.
type shardRun struct {
	events []shardEvent
	ok     bool
}

// failures is how many failed tests run holds, one when go test failed with none of its own.
func (r shardRun) failures(c shardCounts) int {
	if !r.ok && c.failed == 0 {
		return 1
	}
	return c.failed
}

// shardVerdict is the report of a shard, and whether it is red. The plain run is red on a failed
// test, on a go test that failed with no failed test of its own, on a skip nothing excuses and on
// no test passing. The race run, when there is one, is red on the same failures; its skips are
// the plain run's own tests, judged there.
func shardVerdict(shard, runner string, plain shardRun, race *shardRun) (report string, red bool) {
	c := countShard(plain.events, runner)
	failed := plain.failures(c)
	var b strings.Builder
	b.WriteString(shardOutput(plain.events, ""))
	line := fmt.Sprintf("tests (%s): %d passed, %d failed, %d skipped, %d of them for another system", shard, c.passed, failed, c.skipped, c.elsewhere)
	red = failed != 0 || c.skipped != c.elsewhere || c.passed == 0
	if race != nil {
		rc := countShard(race.events, runner)
		rfailed := race.failures(rc)
		b.WriteString(shardOutput(race.events, " (race)"))
		if len(race.events) == 0 {
			line += "; the race run wrote nothing"
		} else {
			line += fmt.Sprintf("; under -race: %d passed, %d failed", rc.passed, rfailed)
		}
		red = red || rfailed != 0
	}
	b.WriteString(line + "\n")
	return b.String(), red
}

// shardOptions are the flags of ci-shard.
type shardOptions struct {
	dir, shard, out, system string
	short, race             bool
	timeout                 time.Duration
}

// parseShardOptions reads the flags of ci-shard; ok is false when they are not a whole command.
func parseShardOptions(args []string, stderr io.Writer) (o shardOptions, ok bool) {
	fl := flag.NewFlagSet("ci-shard", flag.ContinueOnError)
	fl.SetOutput(stderr)
	fl.StringVar(&o.dir, "C", ".", "the root of the tree")
	fl.StringVar(&o.shard, "shard", "", "the shard: a name test-shard knows")
	fl.StringVar(&o.out, "out", "", "the folder the run's events are written under, made when it is not there")
	fl.StringVar(&o.system, "system", "", "the runner's system, as go-task's OS names it")
	fl.BoolVar(&o.short, "short", false, "pass -short to go test")
	fl.BoolVar(&o.race, "race", true, "on the race shard, run the race packages under -race")
	fl.DurationVar(&o.timeout, "timeout", 0, "the time go test is held to")
	if err := fl.Parse(args); err != nil || fl.NArg() != 0 || o.shard == "" || o.out == "" || o.timeout <= 0 {
		return o, false
	}
	return o, true
}

// shardCall is one go test run: the file under --out its events go to, the flags before the
// packages, and the packages.
type shardCall struct {
	file        string
	flags, pkgs []string
}

// shardGoTest runs go test -json as o and call say, writing its events to call.file under o.out,
// and reads them back.
func shardGoTest(ctx context.Context, environ []string, o shardOptions, call shardCall, stderr io.Writer) (shardRun, error) {
	path := filepath.Join(o.out, call.file)
	f, err := os.Create(path)
	if err != nil {
		return shardRun{}, fmt.Errorf("create %s: %w", path, err)
	}
	args := append([]string{"test", "-json"}, call.flags...)
	if o.short {
		args = append(args, "-short")
	}
	args = append(args, "-shuffle=on", "-count=1", "-timeout", o.timeout.String())
	res, err := progRun{name: "go", dir: o.dir, args: append(args, call.pkgs...), env: environ, timeout: shardRunLimit, stdout: f, stderr: stderr}.do(ctx)
	if cerr := f.Close(); err == nil && cerr != nil {
		err = fmt.Errorf("close %s: %w", path, cerr)
	}
	if err != nil {
		return shardRun{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return shardRun{}, fmt.Errorf("read %s: %w", path, err)
	}
	return shardRun{events: readShardEvents(bytes.NewReader(data)), ok: res.Code == 0}, nil
}

// shardPrinted is what the gate's own command sub prints, one word a line, for its args.
func shardPrinted(ctx context.Context, environ []string, dir string, sub func(context.Context, []string, []string, io.Writer, io.Writer) int, stderr io.Writer, args ...string) ([]string, error) {
	var b bytes.Buffer
	if code := sub(ctx, environ, append([]string{"-C", dir}, args...), &b, stderr); code != exitDone {
		return nil, fmt.Errorf("the list ended with exit %d", code)
	}
	return strings.Fields(b.String()), nil
}

// appendLine adds line to the file at path.
func appendLine(path, line string) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	_, err = f.WriteString(line)
	return errors.Join(err, f.Close())
}

// lastLine is the last line of s, with its newline.
func lastLine(s string) string {
	s = strings.TrimRight(s, "\n")
	if i := strings.LastIndex(s, "\n"); i >= 0 {
		s = s[i+1:]
	}
	return s + "\n"
}

// envValue is the value of name in environ, empty when it holds none.
func envValue(environ []string, name string) string {
	for _, kv := range environ {
		if v, ok := strings.CutPrefix(kv, name+"="); ok {
			return v
		}
	}
	return ""
}

// shardRunner is the name of o's system as a skip's reason writes it.
func shardRunner(o shardOptions) (string, error) {
	for _, s := range shardSystems() {
		if strings.EqualFold(s[0], o.system) {
			return s[1], nil
		}
	}
	return "", fmt.Errorf("--system %q is no system the skips name", o.system)
}

// runCIShard is the ci-shard command: one shard of the tests, the go test the shard's list of
// gate/test-shards.txt names (and, on the race shard, the race packages' under -race), its events
// written under --out (made when it is not there), and the verdict of shardVerdict, with its line
// added to the step summary when the environment names one. It serves the Taskfile's ci-test-*
// targets, interim, until the shared workflow's unit and race jobs hold them.
func runCIShard(ctx context.Context, environ, args []string, stdout, stderr io.Writer) int {
	o, ok := parseShardOptions(args, stderr)
	if !ok {
		(&say.Speaker{W: stderr}).Text(usage)
		return exitUsage
	}
	fail := func(err error) int {
		(&say.Speaker{W: stderr}).Text("gragas-dev ci-shard: " + err.Error() + "\n")
		return exitFailed
	}
	runner, err := shardRunner(o)
	if err != nil {
		return fail(err)
	}
	if err := os.MkdirAll(o.out, 0o700); err != nil {
		return fail(fmt.Errorf("make %s: %w", o.out, err))
	}
	list, err := shardPrinted(ctx, environ, o.dir, runTestShard, stderr, o.shard)
	if err != nil {
		return fail(fmt.Errorf("test-shard %s: %w", o.shard, err))
	}
	plain, err := shardGoTest(ctx, environ, o, shardCall{file: "go-test.json", pkgs: list}, stderr)
	if err != nil {
		return fail(err)
	}
	var raced *shardRun
	if o.shard == shardRace && o.race {
		pkgs, err := shardPrinted(ctx, environ, o.dir, runRacePackages, stderr)
		if err != nil {
			return fail(fmt.Errorf("race-packages: %w", err))
		}
		r, err := shardGoTest(ctx, environ, o, shardCall{file: "go-test-race.json", flags: []string{"-race"}, pkgs: pkgs}, stderr)
		if err != nil {
			return fail(err)
		}
		raced = &r
	}
	report, red := shardVerdict(o.shard, runner, plain, raced)
	(&say.Speaker{W: stdout}).Text(report)
	if path := envValue(environ, "GITHUB_STEP_SUMMARY"); path != "" {
		if err := appendLine(path, lastLine(report)); err != nil {
			return fail(err)
		}
	}
	if red {
		return exitFailed
	}
	return exitDone
}
