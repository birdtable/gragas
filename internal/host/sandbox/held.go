package sandbox

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-proc/proc"
	"github.com/birdtable/go-proc/sandbox"

	"github.com/birdtable/gragas/internal/exit"
)

// Block is the call that sets go-proc's block and execs the tool:
// sandbox.RunHolding in the product, a fake in a test that holds the
// child's answers without the kernel. It returns only when the tool did not
// run.
type Block func(f sandbox.Folders, path string, args, environ []string) error

// Setenv sets one variable of this process's environment, os.Setenv in
// gragas: the child points go-proc's temporary variables at its own folder
// through it, and a test hands one that records instead, so no test changes
// the environment of the process it runs in.
type Setenv func(key, value string) error

// Child is gragas started as the held child of a sandboxed run, args being
// what follows exit.HeldWord (exit.Held): it opens the code file the parent
// made, writes exit.HeldArmed, sets the block with the tool's files held to
// the folders named, and execs the tool with environ, the environment the
// parent started it with. It returns only when the tool did not run, with
// the code it ends on, having written why on the code file and on stderr.
//
// It can only narrow what runs. The tool's path, its argv and the folders
// come from args alone, never from a file or a variable the child reads,
// and an argv of any other shape is refused (exit.ErrHeldUsage) before
// anything is set. The code file is opened before the block, since the block
// denies it once set, with no link followed and never made (confine.Open
// with no os.O_CREATE): a file the parent did not make is refused. Its
// descriptor is closed at the exec, as every one above stderr is, so the
// tool holds none of it.
func Child(args, environ []string, setenv Setenv, stderr io.Writer, block Block) int {
	h, err := exit.ParseHeld(args, absClean, tempName)
	if err != nil {
		return say(stderr, exit.Usage, err)
	}
	code, err := openCode(h.Code)
	if err != nil {
		return say(stderr, exit.Usage, err)
	}
	ended := armed(code, h, environ, setenv, stderr, block)
	if err := code.Close(); err != nil {
		ended = say(stderr, ended, fmt.Errorf("the code file %s could not be closed: %w", h.Code, err))
	}
	return ended
}

// armed writes armed on the code file, asks block for the block and, when
// it returns, answers why on the code file: the tool did not run.
func armed(code *os.File, h exit.Held, environ []string, setenv Setenv, stderr io.Writer, block Block) int {
	if _, err := code.WriteAt([]byte{exit.HeldArmed}, 0); err != nil {
		return say(stderr, exit.Failed, fmt.Errorf("the code file %s could not be written, so the block is not asked for: %w", h.Code, err))
	}
	// The tool's environment is environ as the parent gave it; the child's
	// own temporary folder is the one its argv names, each variable of
	// h.TempNames (go-proc's, by the parent) set to it after environ was
	// taken, so the tool never sees it and go-proc makes the probe's folder
	// outside every grant.
	tool := append([]string(nil), environ...)
	for _, n := range h.TempNames {
		if err := setenv(n, h.Temp); err != nil {
			return answer(code, stderr, exit.HeldNotStarted, fmt.Errorf("the temporary folder %s could not be set: %w", h.Temp, err))
		}
	}
	err := block(sandbox.Folders{ReadWrite: h.ReadWrite, ReadOnly: h.ReadOnly}, h.Path, h.Args, tool)
	if err == nil {
		err = errors.New("the block returned with no error, and the tool did not run")
	}
	if errors.Is(err, sandbox.ErrNoBlock) {
		if !errors.Is(err, sandbox.ErrNoSystem) {
			err = fmt.Errorf("%w; %s; %s", err, insideAnother, nullDevice)
		}
		return answer(code, stderr, exit.HeldNoBlock, err)
	}
	return answer(code, stderr, exit.HeldNotStarted, err)
}

// insideAnother follows the reason a system that gives the block did not set
// it: a system may set no second block inside one of another go-proc, as
// inside a sandboxed step of another gragas, and its own words don't name
// the block around it. The run stays refused: no step is run without its block.
const insideAnother = "one cause can be a block already set around gragas, as in a sandboxed step of another version: run the command again outside that block"

// nullDevice follows insideAnother: go-proc sets no block where the null device
// is not the system's own. Its error's type doesn't tell that cause from
// another, so the line names it as one. It is short, since the parent clips the
// child's line.
const nullDevice = "another is a " + os.DevNull + " that is missing, a file, a link or another device"

// absClean is whether p is an absolute path in this system's clean form,
// the one form the held argv takes.
func absClean(p string) bool { return filepath.IsAbs(p) && filepath.Clean(p) == p }

// tempName is whether n is one of the temporary variables go-proc's
// proc.TempEnv sets, the only names the held argv may have the child set:
// anything else, PATH or a loader's variable among them, is usage. TempEnv
// is asked of this program's own path for its names alone, the path never
// used; with no path no name is taken, and the argv is refused.
func tempName(n string) bool {
	self, err := os.Executable()
	if err != nil {
		return false
	}
	env, err := proc.TempEnv(self)
	if err != nil {
		return false
	}
	for _, kv := range env {
		if k, _, _ := strings.Cut(kv, "="); k == n {
			return true
		}
	}
	return false
}

// openCode opens the code file at path to be written, in its folder held as
// a root, with no link followed and nothing made.
func openCode(path string) (*os.File, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, fmt.Errorf("the code file's folder %s: %w", filepath.Dir(path), err)
	}
	f, err := confine.Open(root, filepath.Base(path), os.O_WRONLY, 0)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("the code file %s, which the parent makes before the start: %w", path, err), root.Close())
	}
	if err := root.Close(); err != nil {
		return nil, errors.Join(fmt.Errorf("the code file's folder %s could not be closed: %w", filepath.Dir(path), err), f.Close())
	}
	return f, nil
}

// answer writes b over the code file's first byte and why on stderr, and is
// the code the child ends on: Failed, since the tool did not run.
func answer(code *os.File, stderr io.Writer, b byte, why error) int {
	if _, err := code.WriteAt([]byte{b}, 0); err != nil {
		why = errors.Join(why, fmt.Errorf("and the code file could not be written: %w", err))
	}
	return say(stderr, exit.Failed, why)
}

// say writes err on stderr as the held child's line and is the code the
// child ends on: ended, or Failed when the line could not be written.
func say(stderr io.Writer, ended int, err error) int {
	if _, werr := fmt.Fprintf(stderr, "gragas %s: %v\n", exit.HeldWord, err); werr != nil {
		return exit.Failed
	}
	return ended
}

// RunHolding is the product's Block: go-proc's sandbox.RunHolding.
func RunHolding(f sandbox.Folders, path string, args, environ []string) error {
	// RunHolding returns only on failure: it replaces this process when it holds.
	return fmt.Errorf("sandbox run holding: %w", sandbox.RunHolding(f, path, args, environ))
}
