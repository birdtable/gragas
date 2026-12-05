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
)

const selfCheckUsage = `usage: gragas-dev self-check [-C root]
`

// runSelfCheck is `self-check`: gragas's own project held to the rulebook
// release its pin names, by the gragas built from this tree. The run keeps a
// state, a cache and a settings file of its own (newApprovedRun), approves
// each plugin tools.yaml pins by its digest, fetches the pinned release with
// gragas fetch --apply into that cache, and runs gragas --json check in root.
// It is red unless the check ends done. It replaces the self-check of the
// book gragas held in its tree, which the release now carries.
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
	(&say.Speaker{W: stdout}).Text("self-check: gragas check holds the project to its pinned rulebook, in a state and cache folder of this run: " + said + "\n")
	return exitDone
}

// selfCheck is the member: the run's folders and gragas built from src, the
// pinned plugins approved, the pinned release fetched, then gragas --json
// check in root. It answers the check's own sentence.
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
	if err := run.approve(ctx, abs); err != nil {
		return "", err
	}
	if _, err := outputIn(ctx, abs, run.env, run.gragas, "fetch", "--apply"); err != nil {
		return "", fmt.Errorf("the pinned release was not fetched into the run's cache: %w", err)
	}
	res, err := progRun{name: run.gragas, dir: abs, args: []string{"--json", "check"}, env: run.env, timeout: outputTimeout}.do(ctx)
	if err != nil {
		return "", fmt.Errorf("gragas --json check: %w", err)
	}
	return judgeSelfCheck(res.Code, res.Stdout, res.Stderr)
}

// selfChecked is as much of gragas --json check's document (coreapi.ProjectDoc)
// as the member reads: the closing word and the findings beside it.
type selfChecked struct {
	Word     string            `json:"word"`
	Findings []json.RawMessage `json:"findings"`
}

// judgeSelfCheck is the member's verdict on the check's run: code its exit
// status, out its stdout, stderr what it said there. It is green only on exit
// 0 with a document whose word is done; any other is red, with what the check said.
func judgeSelfCheck(code int, out, stderr []byte) (string, error) {
	var got selfChecked
	derr := json.Unmarshal(out, &got)
	switch {
	case code == 0 && derr == nil && got.Word == "done":
		return fmt.Sprintf("%s, findings: %d", got.Word, len(got.Findings)), nil
	case derr != nil:
		return "", fmt.Errorf("gragas --json check: %s, and its answer could not be read (%w): %s", exitWords(code), derr, strings.TrimSpace(string(stderr)))
	default:
		return "", fmt.Errorf("gragas --json check: %s, it ended %q, findings: %d\n%s", exitWords(code), got.Word, len(got.Findings), strings.TrimSpace(string(out)))
	}
}
