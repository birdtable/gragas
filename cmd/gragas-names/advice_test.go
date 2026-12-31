package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/core/format"
)

// readsAList prints how many lines of a text the public-text reader finds by a
// plain names list: list, text and reader are files beside it, the last with the reader's path.
// The reader reads a head's tracked files besides the lines it is given, so the folder is a
// repository whose one commit holds no file, and each line is asked by itself.
const readsAList = `import { readFileSync } from "node:fs";
import { pathToFileURL } from "node:url";
const { parsePlain, plainNames } = await import(pathToFileURL(readFileSync("reader", "utf8")).href);
const names = parsePlain("list");
const lines = readFileSync("text", "utf8").split("\n");
console.log("lines found: " + lines.filter((line) => plainNames(names, ".", "HEAD", [line]).hit).length);
`

// TestALineWrittenAsAdvisedFindsItsName: a made-up name written with a sign that
// does not show is found by gragas and by the repository's text check when its
// line is written as the warning of that sign advises, and the name without the
// sign is not.
//
// Risk: a line written as advised does not find its name.
func TestALineWrittenAsAdvisedFindsItsName(t *testing.T) {
	t.Parallel()
	node, err := filepath.Abs(filepath.Join("..", "..", ".tools", "bin", "node"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := exec.LookPath(node); err != nil {
		node = "node" // no pinned one in this checkout: the one on PATH
	}
	reader, err := filepath.Abs(filepath.Join("..", "..", "gate", "public-text", "check.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	dir := testenv.TempDir(t)
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"-c", "user.email=a@example.com", "-c", "user.name=a", "commit", "-qm", "empty", "--allow-empty"}} {
		configtest.MustGit(t, dir, nil, args...)
	}
	write("reads.mjs", readsAList)
	write("reader", reader)
	for what, c := range map[string]struct{ sign, escape string }{
		"a sign of four digits": {"\u200c", `\u200c`},
		"a tag past U+FFFF":     {"\U000e0061", ""},
		"a selector past it":    {"\U000e0101", ""},
	} {
		bare, err := format.ParseNames([]byte("zorb" + c.sign + "quux"))
		if err != nil || len(bare.Unsure()) != 1 {
			t.Fatalf("%s: %q, %v; want the bare sign warned of", what, bare.Unsure(), err)
		}
		_, advised, _ := strings.Cut(bare.Unsure()[0], "is written with it, write ")
		if c.escape != "" {
			advised = strings.Replace(advised, `its escape, \uXXXX`, c.escape, 1)
		}
		advised, _, _ = strings.Cut(advised, " in its place")
		line, text := "zorb"+advised+"quux", "a zorb"+c.sign+"quux b\nzorbquux\n"
		names, err := format.ParseNames([]byte(line))
		if err != nil || len(names.Unsure()) != 0 || names.Find(text) != "zorb"+c.sign+"quux" || names.Find("zorbquux") != "" {
			t.Errorf("%s: gragas reads %q: %v; want the name found with its sign alone, and no warning", what, line, err)
		}
		write("list", line+"\n")
		write("text", text)
		cmd := exec.CommandContext(t.Context(), "node", "reads.mjs")
		cmd.Path, cmd.Err = exec.LookPath(node)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil || strings.TrimSpace(string(out)) != "lines found: 1" {
			t.Errorf("%s: the public-text reader reads %q: %v, %q; want one line found", what, line, err, out)
		}
	}
}
