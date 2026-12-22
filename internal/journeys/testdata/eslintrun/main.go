// Command eslintrun is the stand-in plugin's program where the proof is to be
// ESLint's: asked its version it answers as the stand-in does, and asked to
// check it has node run lint.mjs, which loads the installed ESLint from the
// folder it runs in. The node is the one named in node.txt beside it.
package main

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

//go:embed lint.mjs
var script []byte

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	if len(args) == 1 && args[0] == "--version" {
		fmt.Println("standin version 1.4.2 (over ESLint)")
		return 0
	}
	if len(args) < 2 || args[0] != "check" {
		return 2
	}
	self, err := os.Executable()
	if err != nil {
		return fail(err)
	}
	node, err := os.ReadFile(filepath.Join(filepath.Dir(self), "node.txt"))
	if err != nil {
		return fail(err)
	}
	c := exec.Command(strings.TrimSpace(string(node)), append([]string{"--input-type=module", "-"}, args[1:]...)...) //nolint:gosec,noctx // the node the test names, run under the step's own deadline
	c.Stdin, c.Stdout, c.Stderr = bytes.NewReader(script), os.Stdout, os.Stderr
	err = c.Run()
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return exit.ExitCode()
	}
	if err != nil {
		return fail(err)
	}
	return 0
}

func fail(err error) int {
	fmt.Fprintln(os.Stderr, "eslintrun:", err)
	return 2
}
