package sandbox

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-proc/sandbox"

	"github.com/birdtable/gragas/internal/exit"
)

// Block is the call that sets go-proc's block and execs the tool:
// sandbox.RunHolding in the product, a fake in a test that holds the
// child's answers without the kernel. It returns only when the tool did not
// run.
type Block func(f sandbox.Folders, path string, args, environ []string) error

// tempVar is the variable os.TempDir reads on Linux and macOS, the two
// systems go-proc sets a block on. The child points it at the folder its
// argv names, so go-proc makes the probe's folder outside every grant.
const tempVar = "TMPDIR"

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
func Child(args, environ []string, stderr io.Writer, block Block) int {
	h, err := exit.ParseHeld(args)
	if err != nil {
		say(stderr, err)
		return exit.Usage
	}
	code, err := openCode(h.Code)
	if err != nil {
		say(stderr, err)
		return exit.Usage
	}
	defer func() { _ = code.Close() }()
	if _, err := code.WriteAt([]byte{exit.HeldArmed}, 0); err != nil {
		say(stderr, fmt.Errorf("the code file %s could not be written, so the block is not asked for: %w", h.Code, err))
		return exit.Failed
	}
	// The tool's environment is environ as the parent gave it; the child's
	// own temporary folder is the one its argv names, set after environ was
	// taken, so the tool never sees it.
	tool := append([]string(nil), environ...)
	if err := os.Setenv(tempVar, h.Temp); err != nil {
		return answer(code, stderr, exit.HeldNotStarted, fmt.Errorf("the temporary folder %s could not be set: %w", h.Temp, err))
	}
	err = block(sandbox.Folders{ReadWrite: h.ReadWrite, ReadOnly: h.ReadOnly}, h.Path, h.Args, tool)
	if err == nil {
		err = errors.New("the block returned with no error, and the tool did not run")
	}
	if errors.Is(err, sandbox.ErrNoBlock) {
		return answer(code, stderr, exit.HeldNoBlock, err)
	}
	return answer(code, stderr, exit.HeldNotStarted, err)
}

// openCode opens the code file at path to be written, in its folder held as
// a root, with no link followed and nothing made.
func openCode(path string) (*os.File, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, fmt.Errorf("the code file's folder %s: %w", filepath.Dir(path), err)
	}
	defer func() { _ = root.Close() }()
	f, err := confine.Open(root, filepath.Base(path), os.O_WRONLY, 0)
	if err != nil {
		return nil, fmt.Errorf("the code file %s, which the parent makes before the start: %w", path, err)
	}
	return f, nil
}

// answer writes b over the code file's first byte and why on stderr, and is
// the code the child ends on: Failed, since the tool did not run.
func answer(code *os.File, stderr io.Writer, b byte, why error) int {
	if _, err := code.WriteAt([]byte{b}, 0); err != nil {
		why = errors.Join(why, fmt.Errorf("and the code file could not be written: %w", err))
	}
	say(stderr, why)
	return exit.Failed
}

// say writes err on stderr as the held child's line.
func say(stderr io.Writer, err error) {
	_, _ = fmt.Fprintf(stderr, "gragas %s: %v\n", exit.HeldWord, err)
}

// RunHolding is the product's Block: go-proc's sandbox.RunHolding.
func RunHolding(f sandbox.Folders, path string, args, environ []string) error {
	return sandbox.RunHolding(f, path, args, environ)
}
