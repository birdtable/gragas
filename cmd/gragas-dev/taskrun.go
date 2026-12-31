package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/birdtable/go-gitrun/gitenv"
	"github.com/birdtable/go-proc/proc"
	"github.com/birdtable/gragas/internal/dev/pinned"
	"github.com/birdtable/gragas/internal/dev/say"
)

// taskRunner runs the clone's own task in the clone at root, with the
// environment it was made from cut to the allowlist (allowed), for landing run
// and landing members.
type taskRunner struct {
	root, task     string
	env            []string
	stdout, stderr io.Writer
	say            *say.Speaker
}

// newTaskRunner finds git's top level from dir and the clone's .tools/bin/task
// there. exec.LookPath of the path with no suffix finds the program with
// the system's own suffix where there is one. env is cut to the allowlist
// first (allowed), so no git, task or member the run starts is given a
// variable the gate has not named. GIT_INDEX_FILE is not on it: git names an
// index to a pre-commit hook alone, so here the name is the caller's, and an
// index of theirs (one at the base, or an empty one) would make a changed input
// read as unchanged and empty a member's list of files.
//
// The git it asks takes gitenv.ReadArgs's arguments, so it takes no optional
// lock and runs no hook and no file system monitor the clone's own
// configuration names. Its -C dir names the folder, so the command sets no Dir:
// a relative dir would be read twice.
func newTaskRunner(ctx context.Context, dir string, env []string, stdout, stderr io.Writer) (*taskRunner, error) {
	env, err := allowed(ctx, env)
	if err != nil {
		return nil, err
	}
	out, err := runRead(ctx, "git", "", env, gitenv.ReadArgs(dir, "rev-parse", "--show-toplevel"))
	if err != nil {
		return nil, fmt.Errorf("git rev-parse --show-toplevel: %w", err)
	}
	root := filepath.Clean(filepath.FromSlash(strings.TrimSpace(string(out))))
	task, err := exec.LookPath(filepath.Join(root, ".tools", "bin", "task"))
	if err != nil {
		return nil, fmt.Errorf("%s is not there: run  CGO_ENABLED=0 go build -C tools/task -trimpath -o ../../.tools/bin/task github.com/go-task/task/v3/cmd/task  then  .tools/bin/task tools (%w)",
			filepath.Join(root, ".tools", "bin", "task"), err)
	}
	return &taskRunner{root: root, task: task, env: env, stdout: stdout, stderr: stderr, say: &say.Speaker{W: stderr}}, nil
}

// pathFirst is env with dir first on its PATH, then the folders of the list the environment already had,
// joined by go-proc's proc.LocalPathList (task and pnpm both start a program from the pinned
// folder). The PATH is found whatever the case of its name, as a system that folds environment names
// reads it, and set once. An empty element of the old list, which a reader takes for the working
// folder, is dropped, so no program is found in the folder a task runs in. A folder the list cannot
// hold as one element, a pinned folder whose path holds the separator among them, is refused by name
// (proc.ErrPathElement), and nothing is joined.
func pathFirst(env []string, dir string) ([]string, error) {
	list := []string{dir}
	for _, kv := range env {
		if k, v, _ := strings.Cut(kv, "="); strings.EqualFold(k, "PATH") {
			for _, d := range filepath.SplitList(v) {
				if d != "" {
					list = append(list, d)
				}
			}
		}
	}
	path, err := proc.LocalPathList(list...)
	if err != nil {
		return nil, fmt.Errorf("proc local path list: %w", err)
	}
	return append(withoutVars(env, []string{"PATH"}), "PATH="+path), nil
}

// runOutput is the most of each stream of a program the dev entry runs that is
// kept: a program that writes more is ended, and says so.
const runOutput = 64 << 20

// runTask runs the clone's task with args in the clone, with the runner's
// environment, its output on the runner's own streams, and the clone's
// .tools/bin first on the PATH, through proc.Run: its tree is killed whole when
// it ends, at timeout, or when ctx ends, as Ctrl+C ends it (term.Main). The
// task reads no stdin: a terminal would be refused, as proc gives the task none.
// It answers taskEnd's code, and says why when the task gave no exit code of
// its own.
func (r *taskRunner) runTask(ctx context.Context, timeout time.Duration, args ...string) int {
	env, err := pathFirst(r.env, filepath.Join(r.root, ".tools", "bin"))
	if err != nil {
		r.say.Text("task " + args[0] + " is not run: " + err.Error() + "\n")
		return exitFailed
	}
	res, err := proc.Run(ctx, proc.Cmd{
		Path:      r.task,
		Args:      args,
		Dir:       r.root,
		Env:       append(env, "GIT_OPTIONAL_LOCKS=0"),
		Stdout:    r.stdout,
		Stderr:    r.stderr,
		Timeout:   timeout,
		MaxOutput: runOutput,
		Drain:     proc.DefaultDrain,
	})
	code, why := taskEnd(res.Code, err)
	if why != "" {
		r.say.Text("task " + args[0] + " " + why + "\n")
	}
	return code
}

// taskEnd is the exit code the dev entry answers for a task's run, and what it
// says of it: the task's own code above 0, exitDone at 0; and exitFailed, with
// why, for a run that did not reach its end (refused, its timeout, its output
// cap, ctx) or a task that gave no code of its own, as one ended by a signal
// does, which said nothing before.
func taskEnd(code int, err error) (int, string) {
	switch {
	case err != nil:
		return exitFailed, "did not run to its end: " + err.Error()
	case code > 0:
		return code, ""
	case code == 0:
		return exitDone, ""
	}
	return exitFailed, "was ended by a signal, and gave no exit code of its own"
}

// readTimeout ends a short read of git or go the dev entry makes that hangs:
// none takes a second on a healthy clone.
const readTimeout = 2 * time.Minute

// progRun is one run of a program through proc.Run: name, a
// bare name found on this process's PATH as exec.Command found it, or a path;
// its args; the folder it runs in; env, its whole environment, never nil,
// which proc reads as a bare one; the timeout at which its tree is killed
// whole, as it is when ctx ends; and the writers, when not nil, that are given
// its streams as it writes them. Each stream is kept up to runOutput.
type progRun struct {
	name, dir      string
	args, env      []string
	timeout        time.Duration
	stdin          io.Reader
	stdout, stderr io.Writer
}

// do runs r. Its error is a program not found or a run that did not reach its
// end; the program's own exit is Result.Code, -1 when a signal ended it.
func (r progRun) do(ctx context.Context) (proc.Result, error) {
	path, err := exec.LookPath(r.name)
	if err != nil {
		return proc.Result{Code: -1}, fmt.Errorf("exec look path: %w", err)
	}
	res, err := proc.Run(ctx, proc.Cmd{
		Path: path, Args: r.args, Dir: r.dir, Env: r.env,
		Stdin: r.stdin, Stdout: r.stdout, Stderr: r.stderr,
		Timeout: r.timeout, MaxOutput: runOutput, Drain: proc.DefaultDrain,
	})
	if err != nil {
		return res, fmt.Errorf("run %s: %w", r.name, err)
	}
	return res, nil
}

// exitWords is how a run that reached its end with code failed: its exit
// status, or the signal that ended it, which gives none.
func exitWords(code int) string {
	if code < 0 {
		return "ended by a signal"
	}
	return fmt.Sprintf("exit status %d", code)
}

// runRead runs the program name with args in dir, env its whole environment,
// and ends it at readTimeout. It answers the program's stdout when it exits 0;
// else an error holding its stderr, how it ended when it printed none, or why
// the run did not reach its end.
func runRead(ctx context.Context, name, dir string, env, args []string) ([]byte, error) {
	res, err := progRun{name: name, dir: dir, args: args, env: env, timeout: readTimeout}.do(ctx)
	if err != nil {
		return nil, err
	}
	if res.Code != 0 {
		if msg := strings.TrimSpace(string(res.Stderr)); msg != "" {
			return nil, errors.New(msg)
		}
		return nil, errors.New(exitWords(res.Code))
	}
	return res.Stdout, nil
}

// switchPrefixes begin the names of the variables a tool of the tiers reads
// as a switch, a patch or a program to start, any one of which a caller could
// set for a landing to green a red member:
//   - TASK_: go-task's own flags. TASK_DRY prints the tier and runs none of
//     it, and exits 0 (go-task v3.54.0 internal/flags/flags.go:150).
//   - GOLANGCI_: golangci-lint's diff patch, which keeps no finding outside
//     its hunks (pkg/result/processors/diff.go:43), and its cache program
//     (internal/go/cache/default.go:55).
//   - PNPM_CONFIG_ and NPM_CONFIG_: pnpm's settings, script-shell among them,
//     which picks the program a script runs under.
//   - NODE_OPTIONS: node's, which preloads a file.
//   - GOCACHEPROG: go's, which answers for the build and test cache.
//   - GOENV: the file go reads every variable from that the environment does
//     not set, GOCACHEPROG among them (go1.27 cmd/go/internal/cfg/cfg.go:437).
//
// landing run hands on none of them, as allowed names none; landing begin,
// check and merge refuse a lander's environment that holds one, as they judge
// that environment and build none.
func switchPrefixes() []string {
	return []string{"TASK_", "GOLANGCI_", "PNPM_CONFIG_", "NPM_CONFIG_", "NODE_OPTIONS", "GOCACHEPROG", "GOENV"}
}

// isSwitch is whether the name of kv begins with one of switchPrefixes,
// whatever its case, except exactly GOENV=off: that is the one value that makes go read no file of
// variables, which allowed adds to the environment of every member, so the landing's
// own environment holds it and is not refused for it. Any other GOENV, a path or an
// empty value, is still one.
func isSwitch(kv string) bool {
	if kv == "GOENV=off" {
		return false
	}
	k, _, _ := strings.Cut(kv, "=")
	return slices.ContainsFunc(switchPrefixes(), func(p string) bool {
		return len(k) >= len(p) && strings.EqualFold(k[:len(p)], p)
	})
}

// kept is a variable of the caller's that landing run hands on, and why a git or
// a member of the tiers needs it.
type kept struct{ name, why string }

// gateKept is the gate's own part of the allowlist: the names
// landing run hands on of the environment it is given besides the system's,
// which go-proc names (allowedNames). Every other name is dropped, in any case,
// so a route nobody listed is closed, not open: git's GIT_CONFIG_COUNT and
// GIT_CONFIG_PARAMETERS, go's GOMODCACHE, GOCACHE, GOEXPERIMENT, GODEBUG and
// CGO_ENABLED, and any later tool's variable. A name a member needs that this
// table leaves out turns its tier red, never green. Not here, as they are set,
// not kept: GOFLAGS, GOTOOLCHAIN, GOWORK and GOPROXY, which the Taskfile sets
// for every member; GIT_OPTIONAL_LOCKS and GOENV, which the run sets. No member
// of these tiers runs gh: names is a release member. The hooks hold their own
// list, which hatch hook reads (hooks/).
func gateKept() []kept {
	const fetch = "a fetch by go, git or govulncheck: "
	return []kept{
		{"GOPRIVATE", "the modules go fetches from their own repositories and asks no proxy or sum database of, so a private module's path never reaches the public ones; read from the person's go env file too (goPrivate)"},
		{"GONOPROXY", "as GOPRIVATE, for the proxy alone"},
		{"GONOSUMDB", "as GOPRIVATE, for the sum database alone; go.sum and -mod=readonly still verify every module"},
		{"SSH_AUTH_SOCK", fetch + "the agent git signs in to a repository with over ssh, a private module's among them"},
		{"SSL_CERT_FILE", fetch + "the certificates it trusts, where the system's are not the ones"},
		{"SSL_CERT_DIR", fetch + "as SSL_CERT_FILE, a folder of them"},
		{"HTTPS_PROXY", fetch + "the proxy it reaches the network by"},
		{"HTTP_PROXY", fetch + "as HTTPS_PROXY, for plain http"},
		{"NO_PROXY", fetch + "the hosts it reaches without the proxy"},
		{"TERM", "the terminal, which says whether a tool's output may carry colour"},
		{"GITHUB_ACTIONS", "the word that the run is GitHub Actions', on which alone the preset step runs; dropped, the step is left out with exit 0 on GitHub too"},
		{"CI", "the word that the run is CI, where a preset step left out is red"},
		{"NO_COLOR", "the person's word that no tool's output carries colour"},
		{"GATE_WEIGHT", "the concurrency the Taskfile's explorer-lint gives eslint, auto when it is unset"},
		{pinned.ReleasesVar, "the folder gate/ci-prepare.sh placed the pinned rulebook release in, which the explorer's tests read; unset, they read .tools/releases"},
		{"GRAGAS_BROWSER_ENGINES", "the browser engines explorer-test runs the explorer's tests in (explorer/test/engines.ts), both when it is unset; CI's landing and a builder's static job name chromium, the one engine whose libraries they install"},
	}
}

// goPrivateNames are the variables goPrivate reads.
func goPrivateNames() []string { return []string{"GOPRIVATE", "GONOPROXY", "GONOSUMDB"} }

// allowedNames is the allowlist: the variables a child needs to run on this
// system (proc.Needed: PATH, LANG and the home names), every variable a program
// here reads for the person's home, configuration, cache, state or temp folder
// (proc.HomeEnv's names), which hold go's caches, gragas-tmp's stable folder and
// each tool's own settings where they are, so a landing finds its caches warm,
// and gateKept's. go-proc names the system's variables, so no file of this tree
// does (os-code kind E).
func allowedNames() []string {
	names := proc.Needed()
	for _, kv := range proc.HomeEnv(proc.NeutralDir()) {
		k, _, _ := strings.Cut(kv, "=")
		names = append(names, k)
	}
	for _, k := range gateKept() {
		names = append(names, k.name)
	}
	return names
}

// allowed is env cut to allowedNames, matched in any case, with goPrivate's
// values in place of the caller's and GOENV off: go reads no file of variables
// for a member, the person's or one a caller names.
func allowed(ctx context.Context, env []string) ([]string, error) {
	names := allowedNames()
	env = slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")
		return !slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(n, k) })
	})
	private, err := goPrivate(ctx, env)
	if err != nil {
		return nil, err
	}
	return append(withoutVars(env, goPrivateNames()), append(private, "GOENV=off")...), nil
}

// goPrivate is goPrivateNames as go reads them under env, the allowlist, which
// holds no GOENV: the caller's own exported values, else the person's go env -w
// file at its default place under the home, never a file a caller names. Each
// that is set is NAME=value. go runs in proc.NeutralDir with GOTOOLCHAIN=local,
// so no go.mod there and no line of that file starts another toolchain.
func goPrivate(ctx context.Context, env []string) ([]string, error) {
	out, err := runRead(ctx, "go", proc.NeutralDir(), append(slices.Clone(env), "GOTOOLCHAIN=local"), append([]string{"env", "-json"}, goPrivateNames()...))
	if err != nil {
		return nil, fmt.Errorf("go env %s: %w", strings.Join(goPrivateNames(), " "), err)
	}
	return parseGoPrivate(out)
}

// parseGoPrivate is go env -json's answer for goPrivateNames: each name that is
// set, as NAME=value, in goPrivateNames' order. Anything but a JSON object of
// strings is an error.
func parseGoPrivate(out []byte) ([]string, error) {
	var got map[string]string
	if err := json.Unmarshal(out, &got); err != nil {
		return nil, fmt.Errorf("go env %s: %w", strings.Join(goPrivateNames(), " "), err)
	}
	var set []string
	for _, k := range goPrivateNames() {
		if v := got[k]; v != "" {
			set = append(set, k+"="+v)
		}
	}
	return set, nil
}

// withoutVars is env less each of names, whatever its case.
func withoutVars(env, names []string) []string {
	return slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")
		return slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(n, k) })
	})
}
