package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/port"
)

// testWorld is the world main makes, over a Tree of its own, both closed at the
// test's end.
func testWorld(t testing.TB, out port.Terminal, cfg config.Config) port.Ports {
	t.Helper()
	tree := newTree(t)
	tree.Mounts = cfg.Mounts
	return testWorldOver(t, tree, out, cfg)
}

// testWorldOver is testWorld over tree. Its store is closed and then tree, so
// that neither holds a file or a folder open when the test's folders are
// removed, which Windows refuses. The look at what t leaves open is asked for
// first, so it comes after the closes and before the folders go.
func testWorldOver(t testing.TB, tree *hostfs.Tree, out port.Terminal, cfg config.Config) port.Ports {
	t.Helper()
	configtest.NoOpenFiles(t)
	p := worldOver(tree, out, cfg, nil)
	store := p.Store
	t.Cleanup(func() {
		if c, ok := store.(io.Closer); ok {
			if err := c.Close(); err != nil {
				t.Errorf("close the store: %v", err)
			}
		}
		if err := tree.Close(); err != nil {
			t.Errorf("close the tree: %v", err)
		}
	})
	return p
}

// worldsMade are the places src, a test file, makes a world itself.
func worldsMade(name string, src []byte) ([]string, error) {
	files := token.NewFileSet()
	f, err := parser.ParseFile(files, name, src, 0)
	if err != nil {
		return nil, err
	}
	var out []string
	ast.Inspect(f, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if fun, ok := call.Fun.(*ast.Ident); ok && (fun.Name == "world" || fun.Name == "worldOver") {
				out = append(out, files.Position(call.Pos()).String())
			}
		}
		return true
	})
	return out, nil
}

// TestNoTestMakesAWorldItself: every test of this package gets its world from
// testWorld or testWorldOver. Risk: a world whose store and Tree nobody closes,
// so that the removal of the test's folder fails on Windows.
func TestNoTestMakesAWorldItself(t *testing.T) {
	t.Parallel()
	planted := []byte("package main\n\nfunc f() { _ = world(nil, c); _ = worldOver(tr, nil, c); _ = testWorld(t, nil, c) }\n")
	if got, err := worldsMade("planted_test.go", planted); err != nil || len(got) != 2 {
		t.Errorf("the plant: %q, %v; want two places", got, err)
	}
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if name := e.Name(); strings.HasSuffix(name, "_test.go") && name != "world_test.go" {
			src, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			got, err := worldsMade(name, src)
			if err != nil {
				t.Fatal(err)
			}
			for _, at := range got {
				t.Errorf("%s: makes a world itself, use testWorld or testWorldOver", at)
			}
		}
	}
}
