// Package git is the one adapter that runs git (arch.ports.6, cli.process.1),
// the adapter over go-gitrun's gitrun. It serves the History port: the
// identity (Who), the merge base, the files and blobs of a tree or the
// index, and the tags (history.go), each one of gitrun's readers. It serves
// the Remote port too: a tag fetched into the releases cache from a path on
// this machine or from a host over https or ssh, a commit of named paths,
// and an annotated tag (remote.go, shell.go), each a verb of gragas's own
// that gitrun runs (verbs.go).
//
// git is run by the absolute path the settings file names (programs.git),
// never from PATH and never from a literal (code.config.1), and so are the
// ssh and the credential helper git runs for a host (programs.ssh,
// programs.credential). Before each run the path is walked from / with
// Lstat, and every folder, every link and the file itself must be root's or
// this account's and not writable by group or others (program.go): gitrun
// asks this adapter's check (WithCheck) on every run. gitrun holds each run
// to a fixed argv, a bare environment, the pins every run carries, a cap on
// what it prints and a deadline (cli.process.2).
package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/birdtable/go-gitrun/gitrun"

	"github.com/birdtable/gragas/internal/model"
)

// Setting is the settings key that names git's path.
const Setting = "programs.git"

// FailureKind is the kind of a failure of git itself: a run that ends at the
// deadline, prints past the cap or exits in a way the verb does not expect.
const FailureKind model.Kind = "git"

// deadline is how long a run of git may take, a fetch and a listing of a
// host's refs twelve times it: the longest gitrun takes (WithDeadline).
const deadline = 10 * time.Second

// longRuns is how many deadlines gitrun gives a Long verb, as a fetch is.
// The line said before a fetch names that long, and a test times a fetch of a
// silent host against it.
const longRuns = 12

// releaseTime is how long the fetch of a release may take.
const releaseTime = 10 * time.Minute

// Config is what the adapter is made from. Every field comes from config,
// never from a literal and never from the environment directly.
type Config struct {
	// Say hides what the names list holds in a word that an error or a note of
	// Versions cuts, before it is cut; nil says it as it is. No version, path,
	// commit or file the adapter answers goes through it.
	Say func(word string) string
	// Git is the absolute path the settings file gives programs.git, "" when
	// it names none.
	Git string
	// SettingsFile is the settings file's path on this machine, which a fix
	// that names a setting gives; "" when not known.
	SettingsFile string
	// Releases is the releases cache, an absolute folder, which Fetch fetches
	// into; "" when there is none.
	Releases string
	// SSH is the absolute path the settings file gives programs.ssh, the
	// ssh git runs to fetch from an ssh:// host; "" when it names none.
	SSH string
	// Credential is the absolute path the settings file gives
	// programs.credential, the one credential helper a fetch from an
	// https:// host may ask; "" when it names none, and then no credential
	// is sent.
	Credential string
	// Agent is the socket of the account's ssh agent, as the caller read
	// SSH_AUTH_SOCK, which an ssh fetch is handed; "" hands it none. Any
	// other value is an absolute, clean path (HomeOK), else New refuses it.
	Agent string
	// Home is the account's home folder, handed to git as HOME so it reads
	// the account's own git config. "" hands it none; any other value is an
	// absolute, clean path (HomeOK), else New refuses it.
	Home string
	// Run is the id of this run, which a failure names.
	Run string
	// Mounts are config.Config's Mounts: folders on whose disks a name
	// mounted nosuid, or noexec without nosuid, is judged by its owners in
	// place of refused, in the walk of each program.
	Mounts []string
	// LetGo is told of a folder of the releases cache before Discard removes
	// it, so whoever reads the cache holds it open no longer; nil when nobody
	// does. An error of it ends the Discard with nothing removed.
	LetGo func(dir string) error
	// Parent has a release's fetch take the tagged commit's parents too,
	// which pin-place reads a built release's source from; else a fetch
	// takes no history.
	Parent bool
	// Note is told the line said before a release is fetched; nil says none.
	Note func(line string)
}

// Git runs git for one run. Make it with New.
type Git struct {
	cfg Config
	// wait is how long a run may take: deadline, unless a test of this
	// package set it shorter.
	wait time.Duration
	// release is how long the fetch of a release may take, releaseTime, over
	// receiving, waiting for the cache's lock and landing together: the line
	// before the fetch says it. lockWait is how long a fetch waits for
	// another run's lock. A test sets either.
	release, lockWait time.Duration
	// bound is the most a fetch from a source writes, fetchBytes, and
	// measure says how much one has: a test sets either.
	bound   int64
	measure func(dir string) (int64, error)
	// look is how long a fetch runs between two looks, lookEvery: a test
	// sets it.
	look time.Duration
	// mu guards ran.
	mu  sync.Mutex
	ran []Ran
	// gitrun is the runner of cfg.Git, nil when the setting is no path
	// gitrun starts git at: every run then answers the check's own not
	// ready or refused (runner).
	gitrun *gitrun.Git
	// archiving is gitrun's runner without the account's home, for Archive
	// alone, in the place gragas has just made itself: it reads no config of
	// the account's or the system's, so no filter or line ending set there
	// reaches a release, and a filter set in the place's own config is
	// refused. The machine's attributes file is no config, and is still read.
	// Nil when gitrun is.
	archiving *gitrun.Git
	// opening, when a test of this package sets it, runs after the last
	// Lstat of a named path and before the path is opened, with the name
	// of the path in the root, so a test can put another file there between
	// the check and the open. It runs only in a test binary.
	opening func(name string)
	// renaming, when a test of this package sets it, is how a fetch moves its
	// files into the cache, in place of confine.RenameNoReplace, so a test can
	// answer what a system's rename answers. It runs only in a test binary.
	renaming func(root *os.Root, from, to string) error
	// ca, when a test of this package sets it, is the CA file an https
	// fetch checks its server against (testCA). It is read only in a test
	// binary.
	ca string
}

// New makes the adapter. It runs nothing and reads no file: a git that is
// missing or unsafe is found when it is first run, and every run checks it
// again. A run id is required, since every failure names it.
func New(cfg Config) (*Git, error) {
	if cfg.Run == "" {
		return nil, model.ErrNoRun
	}
	if cfg.Home != "" && !HomeOK(cfg.Home) {
		return nil, fmt.Errorf("the home folder %q is not an absolute, clean path: git would read a config from the folder it runs in", cfg.Home)
	}
	if cfg.Agent != "" && !HomeOK(cfg.Agent) {
		return nil, fmt.Errorf("the agent's socket %q is not an absolute, clean path", cfg.Agent)
	}
	// the home and the agent's socket are made this system's own form once,
	// here at the edge, so git is handed the paths HomeOK judged
	cfg.Home, cfg.Agent = filepath.FromSlash(cfg.Home), filepath.FromSlash(cfg.Agent)
	g := &Git{cfg: cfg, wait: deadline, release: releaseTime, lockWait: longRuns * deadline, bound: fetchBytes, measure: packBytes, look: lookEvery}
	if err := g.build(); err != nil {
		return nil, err
	}
	return g, nil
}

// build makes the two gitrun runners of cfg.Git, each with the adapter's
// check, its deadline and its record of each run: gitrun, with the account's
// home, and archiving, without it. A setting that is no path gitrun starts
// git at leaves both nil, so each run answers the check's own words for it,
// as before git ever starts.
func (g *Git) build() error {
	path := filepath.FromSlash(g.cfg.Git)
	opts := []gitrun.Option{
		gitrun.WithCheck(func(ctx context.Context, _ string) (string, error) { return g.program(ctx) }),
		gitrun.WithDeadline(g.wait),
		gitrun.WithOnRun(g.record),
	}
	archiving, err := gitrun.New(path, opts...)
	var r *gitrun.Git
	if err == nil {
		if g.cfg.Home != "" {
			opts = append(opts, gitrun.WithHome(g.cfg.Home))
		}
		r, err = gitrun.New(path, opts...)
	}
	switch {
	case err == nil:
		g.gitrun, g.archiving = r, archiving
	case errors.Is(err, gitrun.ErrProgram):
		// the setting: the check says what is wrong with it, at each run
		g.gitrun, g.archiving = nil, nil
	default:
		// an option: the home, which HomeOK judged and gitrun judges again
		return fmt.Errorf("git could not be set up: %w", err)
	}
	return nil
}

// runner is the gitrun runner, or, when the setting is no path gitrun
// starts git at, the check's own answer for it: a *NotReady or a *Refused.
func (g *Git) runner(ctx context.Context) (*gitrun.Git, error) {
	if g.gitrun != nil {
		return g.gitrun, nil
	}
	if _, err := g.program(ctx); err != nil {
		return nil, err
	}
	return nil, g.failed("git could not be set up", fmt.Errorf("%w: %q", gitrun.ErrProgram, g.cfg.Git))
}

// record keeps r, one run gitrun made.
func (g *Git) record(r gitrun.Ran) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.ran = append(g.ran, Ran(r))
}

// Ran is the record of one run of git: the verb, the argv as it was run, its
// whole environment, the folder, and the exit code (-1 when it did not
// exit).
type Ran struct {
	Verb string
	Argv []string
	Env  []string
	Dir  string
	Code int
}

// Ran answers every run this adapter made, in order, a copy.
func (g *Git) Ran() []Ran {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]Ran, len(g.ran))
	for i, r := range g.ran {
		r.Argv = append([]string(nil), r.Argv...)
		r.Env = append([]string(nil), r.Env...)
		out[i] = r
	}
	return out
}

// Who answers the name and address the repository at root commits as:
// the repository's own config, then the account's. The machine-wide config
// is not read: it names no person. Each is one line with its control
// sequences stripped. None configured, or either half missing, is a
// *NotReady naming git config; git that is missing is a *NotReady naming
// programs.git; git that is unsafe to run is a *Refused; git that hangs,
// prints past the cap or fails is a *Failed with the run id.
func (g *Git) Who(ctx context.Context, root model.Root) (model.Identity, error) {
	dir, err := dirOf(root)
	if err != nil {
		return model.Identity{}, err
	}
	r, err := g.runner(ctx)
	if err != nil {
		return model.Identity{}, err
	}
	id, err := r.Who(ctx, dir)
	if err != nil {
		return model.Identity{}, g.answer("git config could not be read", err)
	}
	return model.Identity{Name: id.Name, Email: id.Email}, nil
}

// HomeOK is whether h can be handed to git as HOME: absolute, clean and free
// of control characters. A relative HOME makes git read the account's config
// from the folder it runs in, which is the repository, so a file the head
// commits would be read as the account's own.
func HomeOK(h string) bool {
	// The model's slash form is judged as this system's own: git is handed the same native form.
	return nativeClean(filepath.FromSlash(h)) && !strings.ContainsFunc(h, unicode.IsControl)
}
