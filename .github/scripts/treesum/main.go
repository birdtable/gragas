// Command treesum prints the fingerprint of a folder and, below it, the listing it is the sum of:
// one line for each folder, file and link. It is the sum a release's tag states.
package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/birdtable/go-files/treesum"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "treesum:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("one folder is read, and %d were named", len(args))
	}
	root, err := os.OpenRoot(args[0])
	if err != nil {
		return fmt.Errorf("open the folder: %w", err)
	}
	defer root.Close()
	skip := func(rel string) bool { return rel == ".git" || strings.HasPrefix(rel, ".git/") }
	sum, listing, err := treesum.Sum(root, ".", treesum.Caps{Entries: 20_000, Bytes: 256 << 20, Skip: skip})
	if err != nil {
		return fmt.Errorf("sum the folder: %w", err)
	}
	_, err = fmt.Printf("%s\n%s", sum, listing)
	return err
}
