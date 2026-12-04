// Command writer is the program the held journey runs behind gragas's held
// child: it makes the folder the variable OUT names and writes the file f in
// it, and exits 9 when it cannot. It never asks for its own path, so a block
// that hides the folders above its own is no refusal of it.
package main

import (
	"fmt"
	"os"
	"path/filepath"
)

func main() { os.Exit(run()) }

func run() int {
	out := os.Getenv("OUT")
	if out == "" {
		_, _ = fmt.Fprintln(os.Stderr, "writer: OUT is not set")
		return 2
	}
	if err := os.MkdirAll(out, 0o700); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "writer:", err)
		return 9
	}
	if err := os.WriteFile(filepath.Join(out, "f"), []byte("x"), 0o600); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "writer:", err)
		return 9
	}
	return 0
}
