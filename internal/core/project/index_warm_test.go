package project_test

import (
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestTheConfigCacheIsWarmExactlyWhenItsSetDigestIsUnchanged is a property:
// over seeded runs of changes to a config file of the set, the tool, the
// tool's version or the gragas version, or none, a config read is warm
// exactly when the set's digest, and the version that wrote the file, are
// those of an entry kept before. A change back to a set seen before is warm
// again, for the file keeps each set.
func TestTheConfigCacheIsWarmExactlyWhenItsSetDigestIsUnchanged(t *testing.T) {
	t.Parallel()
	for seed := range uint64(300) {
		g := configtest.NewDraw(seed)
		c := newCacheWorld(t)
		tool, toolVersion, version := "vet", "1", "1.0.0"
		path := "a/.gragas/manifest.json"
		// The file keeps each set its last writer's gragas version wrote; a
		// read by another version finds none, and its write starts the file over.
		fileVersion, kept := "", map[string]bool{}
		for step := range 8 {
			switch g.Uint64() % 5 {
			case 0:
				c.change(path, fmt.Sprintf("cfg: %d-%d\n", seed, g.Uint64()%3))
			case 1:
				tool = []string{"vet", "lint"}[g.Uint64()%2]
			case 2:
				toolVersion = strconv.FormatUint(g.Uint64()%3, 10)
			case 3:
				version = fmt.Sprintf("1.0.%d", g.Uint64()%3)
			}
			set, err := project.ConfigSetDigest(c.tree, c.l, tool, toolVersion, []project.ConfigFile{{Tool: tool, Path: path}})
			if err != nil {
				t.Fatalf("seed %d step %d: ConfigSetDigest = %v", seed, step, err)
			}
			reads := 0
			entries, warm, err := c.cache(version).Config(c.l, set, func() ([]plugin.Entry, error) {
				reads++
				return []plugin.Entry{{Key: set, On: true, Value: canon.String(set)}}, nil
			})
			want := fileVersion == version && kept[set]
			if warm != want || (reads == 0) != want {
				t.Fatalf("seed %d step %d: warm %v with %d reads, want warm %v", seed, step, warm, reads, want)
			}
			if err != nil || len(entries) != 1 || entries[0].Key != set {
				t.Fatalf("seed %d step %d: Config = %v, %v", seed, step, entries, err)
			}
			if fileVersion != version {
				fileVersion, kept = version, map[string]bool{}
			}
			kept[set] = true
		}
	}
}

// TestAWarmExplainStartsNoChild holds two ways that the kept index answers
// with no child process. The cache is given the project's tree, an owned
// reader, a writer and a clock, no port that starts a process: its source
// imports nothing that starts one, and a warm explain prepares no sandbox
// and takes no step of the world's, which fails the test on a call it was
// not seeded for.
func TestAWarmExplainStartsNoChild(t *testing.T) {
	t.Parallel()
	c := newCacheWorld(t)
	builds := 0
	c.explain(t, "1.0.0", &builds)
	c.tree.read = nil
	if _, warm := c.explain(t, "1.0.0", &builds); !warm || builds != 1 {
		t.Fatalf("second explain: warm %v, builds %d, want the kept index", warm, builds)
	}
	if n := len(c.w.Prepared); n != 0 {
		t.Errorf("a warm explain prepared %d sandboxes, want none", n)
	}
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("the package's files: %v, %v", files, err)
	}
	banned := []string{"os/exec", "os", "syscall"}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || !strings.HasPrefix(f, "index_") && !strings.HasPrefix(f, "cache_") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), f, src, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, im := range parsed.Imports {
			p, _ := strconv.Unquote(im.Path.Value)
			for _, b := range banned {
				if p == b || strings.HasSuffix(p, "/"+b) {
					t.Errorf("%s imports %s, which can start a process", f, p)
				}
			}
		}
	}
}
