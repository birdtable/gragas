// Command writer is the program the held journey runs behind gragas's held
// child: it makes the folder the variable OUT names and writes the file f in
// it, and exits 9 when it cannot. It never asks for its own path, so a block
// that hides the folders above its own is no refusal of it. With the variable
// GONE it empties the folder GONE names instead, then moves it, removes it and
// makes it again, and prints how each ended. With the variable DEVICES it writes
// a byte to each device named there, one space between two, reads one from it,
// and prints how each ended.
package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func main() { os.Exit(run()) }

func run() int {
	if dir := os.Getenv("GONE"); dir != "" {
		return gone(dir)
	}
	if names := os.Getenv("DEVICES"); names != "" {
		return devices(strings.Fields(names))
	}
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

// gone empties dir, then moves it aside and back, removes it and makes it
// again, each tried whatever the one before it did, and prints one word for
// each: done, denied for a refusal of permission, or the error.
func gone(dir string) int {
	entries, err := os.ReadDir(dir)
	for _, e := range entries {
		err = errors.Join(err, os.RemoveAll(filepath.Join(dir, e.Name())))
	}
	aside := dir + "-aside"
	moved := os.Rename(dir, aside)
	if moved == nil {
		moved = os.Rename(aside, dir)
	}
	removed := os.Remove(dir)
	made := removed
	if removed == nil {
		made = os.Mkdir(dir, 0o700)
	}
	if _, err := fmt.Printf("empty=%s move=%s remove=%s make=%s\n", ended(err), ended(moved), ended(removed), ended(made)); err != nil {
		return 2
	}
	return 0
}

// devices writes a byte to each device of names and reads one from it, the read
// tried whatever the write did, and prints how each ended. A device with nothing
// to read is read.
func devices(names []string) int {
	for _, name := range names {
		if _, err := fmt.Printf("%s write=%s read=%s\n", filepath.Base(name), ended(written(name)), ended(readFrom(name))); err != nil {
			return 2
		}
	}
	return 0
}

// written opens the device name to write alone, and writes a byte to it.
func written(name string) error {
	f, err := os.OpenFile(name, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_, err = f.Write([]byte("x"))
	return errors.Join(err, f.Close())
}

// readFrom opens the device name to read alone, and reads a byte from it.
func readFrom(name string) error {
	f, err := os.Open(name)
	if err != nil {
		return err
	}
	if _, err = f.Read(make([]byte, 1)); errors.Is(err, io.EOF) {
		err = nil
	}
	return errors.Join(err, f.Close())
}

// ended is how a step ended with err.
func ended(err error) string {
	switch {
	case err == nil:
		return "done"
	case errors.Is(err, fs.ErrPermission):
		return "denied"
	}
	return err.Error()
}
