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
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/store"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "measure:", err)
		os.Exit(1)
	}
}

func run(a []string) error {
	if len(a) == 0 {
		return fmt.Errorf("a mode is needed")
	}
	var hits []store.Hit
	var err error
	switch {
	case a[0] == "none":
		return nil
	case a[0] == "gen" && len(a) == 3:
		n, _ := strconv.Atoi(a[2])
		return gen(a[1], n)
	case a[0] == "bench" && len(a) >= 3:
		runs := 7
		if len(a) == 4 {
			runs, _ = strconv.Atoi(a[3])
		}
		return bench(a[1], a[2], runs)
	case a[0] == "copy" && len(a) == 3:
		if err := store.Copy(a[1], a[2]); err != nil {
			return err
		}
		return store.BuildFind(a[1])
	case a[0] == "find" && len(a) >= 3:
		ids, err := store.Find(a[1], a[2:]...)
		for _, id := range ids {
			fmt.Println(id)
		}
		fmt.Fprintln(os.Stderr, len(ids), "rules hold the words")
		return err
	case a[0] == "files" && len(a) == 3:
		hits, err = store.ExplainFiles(a[1], a[2])
	case a[0] == "db" && len(a) == 3:
		hits, err = store.ExplainCopy(a[1], a[2])
	default:
		return fmt.Errorf("usage: see the file's comment")
	}
	if err != nil {
		return err
	}
	w := bufio.NewWriter(os.Stdout)
	defer w.Flush()
	for _, h := range hits {
		fmt.Fprintln(w, h.ID)
	}
	fmt.Fprintln(os.Stderr, len(hits), "rules hold the path")
	return nil
}

// gen writes n synthetic rules, 50 to a file, into dir/<part>/<concern>.jsonl,
// each with a 2 KB statement of seeded random words and scope paths.
func gen(dir string, n int) error {
	r := rand.New(rand.NewPCG(1, 2))
	words := make([]string, 4000)
	for i := range words {
		var b strings.Builder
		for j := 0; j < 3+r.IntN(7); j++ {
			b.WriteByte(byte('a' + r.IntN(26)))
		}
		words[i] = b.String()
	}
	dirs := make([]string, 300)
	for i := range dirs {
		dirs[i] = fmt.Sprintf("internal/%s/%s/%%", words[r.IntN(len(words))], words[r.IntN(len(words))])
	}
	for f := 0; f*50 < n; f++ {
		part := "p" + strconv.Itoa(f%20)
		if err := os.MkdirAll(filepath.Join(dir, part), 0o755); err != nil {
			return err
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
		if err := os.WriteFile(filepath.Join(dir, part, "c"+strconv.Itoa(f)+".jsonl"), []byte(b.String()), 0o644); err != nil {
			return err
		}
	}
	return nil
}
