package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/birdtable/gragas/internal/config"
	"github.com/birdtable/gragas/internal/dev/say"
	"github.com/birdtable/gragas/internal/model"
)

const selfCheckUsage = `usage: gragas-dev self-check [-C root]
`

// runSelfCheck is `self-check`: gragas's own project held to the rulebook
// release its pin names, by the gragas built from this tree. The run keeps a
// state, a cache and a settings file of its own (newApprovedRun), approves
// each plugin tools.yaml pins by its digest, fetches the pinned release with
// gragas fetch --apply into that cache, and runs gragas --json check
// --fail-on in root, naming every kind of finding (selfCheckArgs). It is red
// unless the check ends done with no finding. It replaces the self-check of
// the book gragas held in its tree, which the release now carries.
func runSelfCheck(ctx context.Context, environ []string, args []string, stdout, stderr io.Writer) int {
	talk := &say.Speaker{W: stderr}
	fl := flag.NewFlagSet("self-check", flag.ContinueOnError)
	fl.SetOutput(stderr)
	root := fl.String("C", ".", "the project holding .gragas/pin.yaml, tools.yaml and plugins/")
	if err := fl.Parse(args); err != nil || fl.NArg() != 0 {
		talk.Text(selfCheckUsage)
		return exitUsage
	}
	said, err := selfCheck(ctx, environ, ".", *root)
	if err != nil {
		talk.Text("gragas-dev self-check: " + err.Error() + "\n")
		return exitFailed
	}
	(&say.Speaker{W: stdout}).Text(said + "\n")
	return exitDone
}

// selfCheckHeld is what self-check leaves undone while the plugin opens are
// held: the whole of gragas check, since check halts on a plugin it cannot
// open, so no kind of finding is judged.
const selfCheckHeld = "gragas check is not run, so the tier contract, exemptions, waivers, baselines, copies, names, tracked files, counts and wiring go unjudged by self-check"

// selfCheck is the member: the run's folders and gragas built from src, the
// pinned plugins approved, the pinned release fetched, then gragas --json
// check --fail-on in root. It answers the line self-check prints: the
// check's own sentence, or, while pluginOpensRow stands, the held line alone,
// for no check is run then.
func selfCheck(ctx context.Context, environ []string, src, root string) (said string, err error) {
	run, err := newApprovedRun(ctx, environ, src, root, runOpts{prefix: "gragas-self-check-", cache: true})
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, run.done()) }()
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", root, err)
	}
	// The fetch writes the project's state file into root: what it made does not outlive the run.
	state := filepath.Join(abs, config.StateFile)
	if _, serr := os.Stat(state); errors.Is(serr, os.ErrNotExist) {
		defer func() {
			if rerr := os.Remove(state); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
				err = errors.Join(err, rerr)
			}
		}()
	}
	held, err := pluginOpensHeld(abs)
	if err != nil {
		return "", err
	}
	if held == "" {
		if err := run.approve(ctx, abs); err != nil {
			return "", err
		}
	}
	if _, err := outputIn(ctx, abs, run.env, run.gragas, "fetch", "--apply"); err != nil {
		return "", fmt.Errorf("the pinned release was not fetched into the run's cache: %w", err)
	}
	if held != "" {
		return heldLine("self-check", held, selfCheckHeld), nil
	}
	res, err := progRun{name: run.gragas, dir: abs, args: selfCheckArgs(), env: run.env, timeout: outputTimeout}.do(ctx)
	if err != nil {
		return "", fmt.Errorf("gragas --json check: %w", err)
	}
	judged, err := judgeSelfCheck(res.Code, res.Stdout, res.Stderr)
	if err != nil {
		return "", err
	}
	return "self-check: gragas check holds the project to its pinned rulebook, in a state and cache folder of this run: " + judged, nil
}

// selfCheckArgs is the check the member runs: gragas --json check with
// --fail-on naming each kind of finding a project check has, as
// model.ProjectKinds lists them, so a finding of any kind ends the check on
// findings, and a kind added to the list later does too with no edit here.
func selfCheckArgs() []string {
	args := []string{"--json", "check"}
	for _, k := range model.ProjectKinds() {
		args = append(args, "--fail-on", string(k))
	}
	return args
}

// selfChecked is as much of gragas --json check's document (coreapi.ProjectDoc)
// as the member reads: the closing word and the findings beside it.
type selfChecked struct {
	Word     string              `json:"word"`
	Findings []model.GateFinding `json:"findings"`
}

// judgeSelfCheck is the member's verdict on the check's run: code its exit
// status, out its stdout, stderr what it said there. It is green only on exit
// 0 with a document whose word is done and that lists no finding, whatever
// --fail-on asked of the check; any other is red, naming each finding.
func judgeSelfCheck(code int, out, stderr []byte) (string, error) {
	var got selfChecked
	derr := json.Unmarshal(out, &got)
	switch {
	case derr != nil:
		return "", fmt.Errorf("gragas --json check: %s, and its answer could not be read (%w): %s", exitWords(code), derr, strings.TrimSpace(string(stderr)))
	case code == 0 && got.Word == "done" && len(got.Findings) == 0:
		return got.Word + ", findings: 0", nil
	default:
		return "", fmt.Errorf("gragas --json check: %s, it ended %q, findings: %d%s", exitWords(code), got.Word, len(got.Findings), checkSaid(got.Findings, out, stderr))
	}
}

// checkSaid is what a red verdict shows of the check's answer: each finding
// on a line of its own, its kind, rule, entity and message quoted as the check
// wrote them, or the whole answer when it lists none (a not ready names what
// was not checked there), then what the check said on stderr, if anything.
func checkSaid(findings []model.GateFinding, out, stderr []byte) string {
	var b strings.Builder
	for _, f := range findings {
		fmt.Fprintf(&b, "\n  %q %q %q: %q", f.Kind, f.Rule, f.Entity, f.Msg)
	}
	if len(findings) == 0 {
		if s := strings.TrimSpace(string(out)); s != "" {
			b.WriteString("\n" + s)
		}
	}
	if s := strings.TrimSpace(string(stderr)); s != "" {
		b.WriteString("\n" + s)
	}
	return b.String()
}
