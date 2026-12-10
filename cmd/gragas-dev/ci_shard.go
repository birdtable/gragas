package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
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

// shardSystems are the systems a skip's reason may name, each as the reason writes it, and the
// name of the same system that go-task's OS gives.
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

// countShard counts the tests of events that passed, failed and skipped, and how many of the
// skips are for another system than runner's: a skip whose reason, the last line the test logged,
// ends "on <system> alone" (or a list of them) and names no system that is runner's. Any other
// skip proves nothing on the runner.
func countShard(events []shardEvent, runner string) shardCounts {
	var c shardCounts
	last := map[string]string{}
	for _, e := range events {
		if e.Test == "" {
			continue
		}
		key := e.Package + " " + e.Test
		switch e.Action {
		case "pass":
			c.passed++
		case "fail":
			c.failed++
		case "output":
			if skipLine.MatchString(e.Output) {
				last[key] = e.Output
			}
		}
	}
	for _, e := range events {
		if e.Test == "" || e.Action != "skip" {
			continue
		}
		c.skipped++
		m := skipNames.FindStringSubmatch(last[e.Package+" "+e.Test])
		if m == nil {
			continue
		}
		forRunner := false
		for _, name := range strings.FieldsFunc(m[1], func(r rune) bool { return r == ',' || r == ' ' }) {
			if name == runner {
				forRunner = true
			}
		}
		if !forRunner {
			c.elsewhere++
		}
	}
	return c
}

// shardOutput is what the shard prints of events: the output of each test that failed or skipped
// and, for each package that failed with no test of its own failing, the head of its panic and
// the end of all it wrote.
func shardOutput(events []shardEvent, suffix string) string {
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
	seen := map[string]bool{}
	for _, e := range events {
		if e.Test != "" || e.Action != "fail" || seen[e.Package] {
			continue
		}
		seen[e.Package] = true
		var lines []string
		for _, o := range events {
			if o.Package == e.Package && o.Action == "output" {
				lines = append(lines, strings.Split(strings.TrimRight(strings.ReplaceAll(o.Output, "\r", ""), "\n"), "\n")...)
			}
		}
		fmt.Fprintf(&b, "FAIL %s%s\n", e.Package, suffix)
		for i, l := range lines {
			if strings.HasPrefix(l, "panic: ") {
				for _, p := range lines[i:min(i+40, len(lines))] {
					b.WriteString(p + "\n")
				}
				break
			}
		}
		fmt.Fprintf(&b, "... the end of what %s wrote:\n", e.Package)
		b.WriteString(strings.Join(lines[max(0, len(lines)-60):], "\n") + "\n")
	}
	return b.String()
}

// shardRun is one go test run of a shard: its events, and whether go test ended with success.
type shardRun struct {
	events []shardEvent
	ok     bool
}

// shardVerdict is the report of a shard, and whether it is red. The plain run is red on a failed
// test, on a go test that failed with no failed test of its own, on a skip nothing excuses and on
// no test passing. The race run, when race says one was made, is red on the same failures; its
// skips are the plain run's own tests, judged there.
func shardVerdict(shard, runner string, plain shardRun, race *shardRun) (report string, red bool) {
	c := countShard(plain.events, runner)
	if !plain.ok && c.failed == 0 {
		c.failed = 1
	}
	var b strings.Builder
	b.WriteString(shardOutput(plain.events, ""))
	line := fmt.Sprintf("tests (%s): %d passed, %d failed, %d skipped, %d of them for another system", shard, c.passed, c.failed, c.skipped, c.elsewhere)
	red = c.failed != 0 || c.skipped != c.elsewhere || c.passed == 0
	if race != nil {
		rc := countShard(race.events, runner)
		b.WriteString(shardOutput(race.events, " (race)"))
		if !race.ok && rc.failed == 0 {
			rc.failed = 1
		}
		if len(race.events) == 0 {
			line += "; the race run wrote nothing"
		} else {
			line += fmt.Sprintf("; under -race: %d passed, %d failed", rc.passed, rc.failed)
		}
		red = red || rc.failed != 0 || !race.ok
	}
	b.WriteString(line + "\n")
	return b.String(), red
}

// runCIShard is the ci-shard command: one shard of the tests, the go test the shard's list of
// gate/test-shards.txt names (and, on the race shard, the race packages' under -race), its events
// written under --out (made when it is not there), and the verdict of shardVerdict, with its line added to the step summary
// when the environment names one. It serves the Taskfile's ci-test-* targets, interim, until the
// shared workflow's unit and race jobs hold them.
func runCIShard(ctx context.Context, environ, args []string, stdout, stderr io.Writer) int {
	talk := &say.Speaker{W: stderr}
	fl := flag.NewFlagSet("ci-shard", flag.ContinueOnError)
	fl.SetOutput(stderr)
	dir := fl.String("C", ".", "the root of the tree")
	shard := fl.String("shard", "", "the shard: a name test-shard knows, or race")
	out := fl.String("out", "", "the folder the run's events are written under, made when it is not there")
	system := fl.String("system", "", "the runner's system, as go-task's OS names it")
	short := fl.Bool("short", false, "pass -short to go test")
	race := fl.Bool("race", true, "on the race shard, run the race packages under -race")
	timeout := fl.Duration("timeout", 0, "the time go test is held to")
	if err := fl.Parse(args); err != nil || fl.NArg() != 0 || *shard == "" || *out == "" || *timeout <= 0 {
		talk.Text(usage)
		return exitUsage
	}
	fail := func(err error) int {
		talk.Text("gragas-dev ci-shard: " + err.Error() + "\n")
		return exitFailed
	}
	runner := ""
	for _, s := range shardSystems() {
		if strings.EqualFold(s[0], *system) {
			runner = s[1]
		}
	}
	if runner == "" {
		return fail(fmt.Errorf("--system %q is no system the skips name", *system))
	}
	if err := os.MkdirAll(*out, 0o700); err != nil {
		return fail(err)
	}
	listed := func(name string, sub func(context.Context, []string, []string, io.Writer, io.Writer) int, subArgs ...string) ([]string, error) {
		var b bytes.Buffer
		if code := sub(ctx, environ, append([]string{"-C", *dir}, subArgs...), &b, stderr); code != exitDone {
			return nil, fmt.Errorf("%s ended with exit %d", name, code)
		}
		return strings.Fields(b.String()), nil
	}
	test := func(file string, flags []string, pkgs []string) (shardRun, error) {
		f, err := os.Create(filepath.Join(*out, file))
		if err != nil {
			return shardRun{}, err
		}
		args := append([]string{"test", "-json"}, flags...)
		if *short {
			args = append(args, "-short")
		}
		args = append(args, "-shuffle=on", "-count=1", "-timeout", timeout.String())
		res, err := progRun{name: "go", dir: *dir, args: append(args, pkgs...), env: environ, timeout: shardRunLimit, stdout: f, stderr: stderr}.do(ctx)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return shardRun{}, err
		}
		data, err := os.ReadFile(f.Name())
		if err != nil {
			return shardRun{}, err
		}
		return shardRun{events: readShardEvents(bytes.NewReader(data)), ok: res.Code == 0}, nil
	}
	list, err := listed("test-shard", func(c context.Context, e, a []string, o, s io.Writer) int { return runTestShard(c, e, a, o, s) }, *shard)
	if err != nil {
		return fail(err)
	}
	plain, err := test("go-test.json", nil, list)
	if err != nil {
		return fail(err)
	}
	var raced *shardRun
	if *shard == "race" && *race {
		pkgs, err := listed("race-packages", func(c context.Context, e, a []string, o, s io.Writer) int { return runRacePackages(c, e, a, o, s) })
		if err != nil {
			return fail(err)
		}
		r, err := test("go-test-race.json", []string{"-race"}, pkgs)
		if err != nil {
			return fail(err)
		}
		raced = &r
	}
	report, red := shardVerdict(*shard, runner, plain, raced)
	(&say.Speaker{W: stdout}).Text(report)
	if path := envValue(environ, "GITHUB_STEP_SUMMARY"); path != "" {
		if f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o600); err == nil {
			_, _ = f.WriteString(lastLine(report))
			_ = f.Close()
		}
	}
	if red {
		return exitFailed
	}
	return exitDone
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

// lastLine is the last line of s, with its newline.
func lastLine(s string) string {
	s = strings.TrimRight(s, "\n")
	if i := strings.LastIndex(s, "\n"); i >= 0 {
		s = s[i+1:]
	}
	return s + "\n"
}
