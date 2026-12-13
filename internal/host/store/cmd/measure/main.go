// Command measure is the proxy for gragas explain <path> in the G15 slice: it
// opens the rules, matches a path against their scopes and prints the hits,
// and nothing else. A fresh process per run, so its time and memory are a cold
// start's. It also makes the synthetic fixture and the speed copy.
//
//	measure gen <dir> <rules>        synthetic rules, 50 a file, 2 KB each
//	measure copy <db> <dir>          the DuckDB copy of a folder of JSON lines
//	measure files <dir> <path>       explain from the JSON lines
//	measure db <db> <path>           explain from the copy
//	measure find <db> <word>...      --find over the copy (a trailing * is a prefix)
//	measure bench <dir> <db> [runs]  all the cases, a process each, with times and peak memory
//	measure none                    start and exit (the process's own floor)
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/host/store"
)

const letters = "abcdefghijklmnopqrstuvwxyz"

func main() {
	if err := run(context.Background(), os.Stdout, os.Stderr, os.Args[1:]); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "measure:", err) // the process is ending; a failed write has nowhere to go
		os.Exit(1)
	}
}

func run(ctx context.Context, stdout, stderr io.Writer, a []string) error {
	if len(a) == 0 {
		return errors.New("a mode is needed")
	}
	switch {
	case a[0] == "none":
		return nil
	case a[0] == "gen" && len(a) == 3:
		n, err := strconv.Atoi(a[2])
		if err != nil {
			return fmt.Errorf("gen: rules: %w", err)
		}
		return gen(a[1], n)
	case a[0] == "bench" && len(a) >= 3:
		return runBench(ctx, stdout, a)
	case a[0] == "copy" && len(a) == 3:
		return makeCopy(ctx, a[1], a[2])
	case a[0] == "find" && len(a) >= 3:
		return find(ctx, stdout, stderr, a[1], a[2:])
	case (a[0] == "files" || a[0] == "db") && len(a) == 3:
		return explain(ctx, stdout, stderr, a)
	default:
		return errors.New("usage: see the file's comment")
	}
}

// makeCopy writes the DuckDB copy of dir at file, with the find index.
func makeCopy(ctx context.Context, file, dir string) error {
	if err := store.Copy(ctx, file, dir); err != nil {
		return fmt.Errorf("copy: %w", err)
	}
	if err := store.BuildFind(ctx, file); err != nil {
		return fmt.Errorf("copy: %w", err)
	}
	return nil
}

// find prints the ids of the rules that hold every word.
func find(ctx context.Context, stdout, stderr io.Writer, file string, words []string) error {
	ids, err := store.Find(ctx, file, words...)
	if err != nil {
		return fmt.Errorf("find: %w", err)
	}
	for _, id := range ids {
		if _, err := fmt.Fprintln(stdout, id); err != nil {
			return fmt.Errorf("find: %w", err)
		}
	}
	if _, err := fmt.Fprintln(stderr, len(ids), "rules hold the words"); err != nil {
		return fmt.Errorf("find: %w", err)
	}
	return nil
}

// runBench reads the optional run count and times the cases.
func runBench(ctx context.Context, stdout io.Writer, a []string) error {
	runs := 7
	if len(a) == 4 {
		var err error
		if runs, err = strconv.Atoi(a[3]); err != nil {
			return fmt.Errorf("bench: runs: %w", err)
		}
	}
	return bench(ctx, stdout, a[1], a[2], runs)
}

// explain prints the ids of the rules that hold a path, read from the JSON
// lines (files) or from the copy (db).
func explain(ctx context.Context, stdout, stderr io.Writer, a []string) error {
	var hits []store.Hit
	var err error
	if a[0] == "files" {
		hits, err = store.ExplainFiles(ctx, a[1], a[2])
	} else {
		hits, err = store.ExplainCopy(ctx, a[1], a[2])
	}
	if err != nil {
		return fmt.Errorf("%s: %w", a[0], err)
	}
	w := bufio.NewWriter(stdout)
	for _, h := range hits {
		if _, err := fmt.Fprintln(w, h.ID); err != nil {
			return fmt.Errorf("%s: %w", a[0], err)
		}
	}
	if err := w.Flush(); err != nil {
		return fmt.Errorf("%s: %w", a[0], err)
	}
	if _, err := fmt.Fprintln(stderr, len(hits), "rules hold the path"); err != nil {
		return fmt.Errorf("%s: %w", a[0], err)
	}
	return nil
}

// makeFolder makes the last element of dir, inside its parent, which must exist.
func makeFolder(dir string) (err error) {
	dir = filepath.Clean(dir) // a trailing slash would make Base empty and Dir the folder itself
	parent, err := os.OpenRoot(filepath.Dir(dir))
	if err != nil {
		return fmt.Errorf("gen: %w", err)
	}
	defer func() { err = errors.Join(err, parent.Close()) }()
	if err := parent.MkdirAll(filepath.Base(dir), 0o750); err != nil {
		return fmt.Errorf("gen: %w", err)
	}
	return nil
}

// gen writes n synthetic rules, 50 to a file, into dir/<part>/<concern>.jsonl,
// each with a 2 KB statement of seeded random words and scope paths.
func gen(dir string, n int) (err error) {
	if err := makeFolder(dir); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("gen: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	r := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // G404: a fixed seed makes the fixture the same bytes on every run; crypto/rand cannot be seeded
	words := make([]string, 4000)
	for i := range words {
		var b strings.Builder
		for j := 0; j < 3+r.IntN(7); j++ {
			b.WriteByte(letters[r.IntN(len(letters))])
		}
		words[i] = b.String()
	}
	dirs := make([]string, 300)
	for i := range dirs {
		dirs[i] = fmt.Sprintf("internal/%s/%s/%%", words[r.IntN(len(words))], words[r.IntN(len(words))])
	}
	for f := 0; f*50 < n; f++ {
		part := "p" + strconv.Itoa(f%20)
		if err := root.MkdirAll(part, 0o750); err != nil {
			return fmt.Errorf("gen: %w", err)
		}
		var b strings.Builder
		for i := f * 50; i < min(n, f*50+50); i++ {
			var st strings.Builder
			for st.Len() < 2000 {
				st.WriteString(words[r.IntN(len(words))])
				st.WriteByte(' ')
			}
			scope := "null"
			if i%5 != 0 {
				scope = fmt.Sprintf(`{"paths":["%s","%s"]}`, dirs[r.IntN(len(dirs))], dirs[r.IntN(len(dirs))])
			}
			fmt.Fprintf(&b, `{"id":"%s.c%d.%d","part":"%s","concern":"c%d","statement":"%s","strength":"must","status":"active","origin":"authored","reasoning":{"definition":"d"},"sources":null,"relations":null,"scope":%s,"exemptions":null,"bindings":null,"pairs":null,"replaced_by":null}`+"\n",
				part, f, i, part, f, strings.TrimSpace(st.String()), scope)
		}
		if err := root.WriteFile(filepath.Join(part, "c"+strconv.Itoa(f)+".jsonl"), []byte(b.String()), 0o600); err != nil {
			return fmt.Errorf("gen: %w", err)
		}
	}
	return nil
}
