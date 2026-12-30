package git

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"

	"github.com/birdtable/go-gitrun/gitrun"

	hosttrust "github.com/birdtable/gragas/internal/host/trust"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// NotReady is a run that cannot start until something is set: git's path,
// or the identity git commits as. It ends "not ready" with the line to type.
type NotReady struct {
	model.Refusal
}

func (e *NotReady) Error() string { return e.Observed() }

// Refused is git at a path the adapter will not run: another account owns
// it, a folder on the way to it or a link on the way, its group or others
// can write the file or such a folder, or it is not a regular file it may
// execute (cli.process.2).
type Refused struct {
	model.Refusal
}

func (e *Refused) Error() string { return e.Observed() }

// Failed is git itself failing: it ran past the deadline, printed past the
// cap, or ended in a way the verb does not expect. It names the run id, says
// what was being done, and unwraps to its cause.
type Failed struct {
	model.Caused
	// late is the mark the failure matches: the port's, of a listing of a
	// source's tags or a fetch from it that ended at the deadline, or
	// errNoSmartProtocol. Nil for any other failure.
	late error
	// deadline says the run was ended by a limit of this package's own, which
	// its cause names as the context's end and not as gitrun.ErrDeadline.
	deadline bool
}

// Is matches the failure's mark.
func (f *Failed) Is(target error) bool {
	return f.late != nil && target == f.late || f.deadline && target == gitrun.ErrDeadline
}

// noIdentity is the not ready of a repository that commits as nobody, naming
// what is missing: user.name, user.email or both, as gitrun says it. The fix
// is one command for each, a step of its own that every shell runs as it is: two
// joined with " && " are an error in Windows PowerShell 5.1.
func noIdentity(missing string) error {
	steps := []string{`git config --global user.name "Your Name"`, "git config --global user.email you@example.com"}
	switch missing {
	case "user.name":
		steps = steps[:1]
	case "user.email":
		steps = steps[1:]
	}
	r, err := model.NewRefusal(model.NotReady,
		"git config sets no "+missing+", so there is no one to name as who", nil, steps...)
	if err != nil {
		return fmt.Errorf("model new refusal: %w", err)
	}
	return &NotReady{r}
}

// failed is a *Failed of this run. New refuses an empty run id, so the
// failure is always built; were it not, the cause is still answered.
func (g *Git) failed(what string, err error) error {
	c, cerr := model.NewCaused(FailureKind, g.cfg.Run, what, err)
	if cerr != nil {
		return fmt.Errorf("model new caused: %w", cerr)
	}
	return &Failed{Caused: c}
}

// notReady is a *NotReady of what is observed, with the lines that fix it, one
// a step.
func notReady(observed string, fix ...string) error {
	r, err := model.NewRefusal(model.NotReady, observed, nil, fix...)
	if err != nil {
		return fmt.Errorf("model new refusal: %w", err)
	}
	return &NotReady{r}
}

// tooOld is the not ready of a git before 2.38, which lacks the machine
// formats the History methods read (history-version-bands).
func tooOld(found string) error {
	return notReady("git "+found+" is older than 2.38, which the history reads need",
		"install git 2.38 or later and set "+Setting+" in the settings file to its path")
}

// partialClone is the not ready of a git before 2.44 in a repository that
// names a promisor remote: such a git fetches a missing object from it, and
// only 2.44 can be told not to (history-version-bands).
func partialClone(found string) error {
	return notReady("the repository names a promisor remote, and git "+found+" would fetch a missing object from it; git 2.44 or newer reads a partial clone without fetching",
		"install git 2.44 or later and set "+Setting+" in the settings file to its path")
}

// belowTop is the not ready of a folder that git found below the top of
// its repository: the .git the folder holds is not a repository, or git
// ran in a folder of one.
func belowTop() error {
	return notReady("the folder is not the top of its git repository, so the listing's paths are not its own",
		"run in the top folder of the repository, or run git init in this folder")
}

// shallowClone is the not ready of a read a shallow clone cannot answer.
func shallowClone(what string) error {
	return notReady("the repository is a shallow clone, so "+what+" may not be in it", "git fetch --unshallow")
}

// separatorInTemp is the not ready of a temp folder whose path holds the
// character that parts a list of paths on this system, a colon or, on
// Windows, a semicolon: git takes the folders it stops looking above as such
// a list, so gitrun keeps no run in a folder below it.
func separatorInTemp() error {
	parts := strconv.QuoteRune(filepath.ListSeparator)
	return notReady("the path of the temp folder holds "+parts+", which parts one path from the next in a list, so git cannot be told to stay in the folder gragas makes there",
		"set the temp folder (TMPDIR, or TMP on Windows) to a folder whose path holds no "+parts)
}

// tempRefused is the not ready of a temp folder hosttrust.FreshFolder makes no
// folder in, in its own words and with every step of its fix: one the trust
// walk refuses, where the step is to set another if the walk names none, or one
// where no file can be locked. What earlier runs left there and the same call
// could not take away is said after the refusal, whose steps stay the steps. It
// is nil for any other err.
func tempRefused(err error) error {
	beside := ""
	if n, ok := errors.AsType[*hosttrust.NotCleared](err); ok {
		beside = "; and " + n.Error()
	}
	if u, ok := errors.AsType[*hosttrust.Unsafe](err); ok {
		if len(u.Fix) == 0 {
			return notReady(u.Observed+beside, "set the temp folder (TMPDIR, or TMP on Windows) to a folder of your own")
		}
		return notReady(u.Observed+beside, u.Fix...)
	}
	if l, ok := errors.AsType[*hosttrust.NoLocks](err); ok {
		return notReady(l.Observed()+beside, l.Fix())
	}
	return nil
}

// mergeInProgress is the not ready of an index that holds a path at more
// than one stage.
func mergeInProgress() error {
	return notReady("the index holds a merge in progress, so it has no one file at each path",
		"git merge --continue, or git merge --abort")
}

// Missing is a revision the repository does not have. It does not match
// fs.ErrNotExist, which Blob keeps for a path the revision lacks.
type Missing struct {
	// Rev is the revision as it was asked for, checked to be a revision.
	Rev string
}

func (e *Missing) Error() string { return fmt.Sprintf("the revision %q does not exist", e.Rev) }

// Is matches port.ErrNoRev, which the History port names for a revision the
// repository does not have.
func (e *Missing) Is(target error) bool { return target == port.ErrNoRev }

// NoBase is two revisions with no one merge base: none in common, or more
// than one, as after a criss-cross merge, where none is picked.
type NoBase struct {
	// A and B are the revisions as they were asked for.
	A, B string
	// Bases is how many merge bases there are, 0 or more than 1.
	Bases int
}

func (e *NoBase) Error() string {
	if e.Bases == 0 {
		return fmt.Sprintf("%q and %q have no commit in common", e.A, e.B)
	}
	return fmt.Sprintf("%q and %q have %d merge bases, and none is picked", e.A, e.B, e.Bases)
}

// Is matches port.ErrNoBase, which the History port names for two
// revisions with no one merge base.
func (e *NoBase) Is(target error) bool { return target == port.ErrNoBase }

// errBadRev is a revision refused before anything runs: one that could be
// read as an option or as more than a name.
var errBadRev = errors.New("not a revision this adapter runs")

// errBadPath is a path refused before anything runs, or printed by git: one
// that climbs, is absolute, has an empty, "." or ".." part, names .git, or
// holds a control character, a backslash or bytes that are not UTF-8.
var errBadPath = errors.New("not a path of a tree")

// answer is err as a method answers it, in this adapter's words: the
// check's not ready or refused as it is, gitrun's not ready with this
// adapter's sentence and fix where it has one and gitrun's own where it has
// none, gitrun's missing revision and merge base as this adapter's, a
// refused revision or path as this adapter's, and anything else a failure
// of what, or of gitrun's own what, with the run id.
func (g *Git) answer(what string, err error) error {
	if nr, ok := errors.AsType[*NotReady](err); ok {
		return nr
	}
	if rf, ok := errors.AsType[*Refused](err); ok {
		return rf
	}
	if nr, ok := errors.AsType[*gitrun.NotReady](err); ok {
		return notReadyOf(nr)
	}
	if m, ok := errors.AsType[*gitrun.Missing](err); ok {
		return &Missing{Rev: m.Rev}
	}
	if nb, ok := errors.AsType[*gitrun.NoBase](err); ok {
		return &NoBase{A: nb.A, B: nb.B, Bases: nb.Bases}
	}
	switch {
	case errors.Is(err, gitrun.ErrBadRev):
		return fmt.Errorf("%w: %w", errBadRev, err)
	case errors.Is(err, gitrun.ErrBadPath):
		return fmt.Errorf("%w: %w", errBadPath, err)
	}
	if f, ok := errors.AsType[*gitrun.Failed](err); ok {
		return g.failed(f.What, f.Err)
	}
	return g.failed(what, err)
}

// notReadyOf is gitrun's not ready in this adapter's words, with the line
// that fixes it.
func notReadyOf(e *gitrun.NotReady) error {
	switch e.Reason {
	case gitrun.TooOld:
		return tooOld(e.Found)
	case gitrun.PartialClone:
		return partialClone(e.Found)
	case gitrun.Shallow:
		return shallowClone("the commits asked for")
	case gitrun.BelowTop:
		return belowTop()
	case gitrun.MergeInProgress:
		return mergeInProgress()
	case gitrun.NoIdentity:
		return noIdentity(e.Missing)
	case gitrun.HookConfig, gitrun.InitGitDir, gitrun.NoRepository, gitrun.FilterConfig,
		gitrun.FileTransport, gitrun.MergeDriverConfig, gitrun.Submodule, gitrun.OutsideWorkTree,
		gitrun.HiddenEntry, gitrun.IgnoreCase, gitrun.BundleConfig, gitrun.Promisor:
		// gitrun's own words and fix line, which name the setting or the
		// folder to change
	}
	return notReady(e.Error(), e.Fix())
}
