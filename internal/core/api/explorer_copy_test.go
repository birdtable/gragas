package coreapi_test

import (
	"errors"
	"io/fs"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/digest"
)

type copyAssets map[string]string

func (m copyAssets) Read(p string) ([]byte, error) {
	if c, ok := m[p]; ok {
		return []byte(c), nil
	}
	return nil, fs.ErrNotExist
}

func (m copyAssets) List(string) ([]string, error) { return nil, nil }

func builtCopy(file string) copyAssets {
	sum := digest.Prefixed([]byte("script"))
	tree := digest.Prefixed([]byte(sum + "  element/" + file + "\n"))
	return copyAssets{
		"explorer/element/index.js": "script",
		"explorer/manifest.json": `{"version":"v1.2.3","digest":"` + tree + `","packagings":[{"name":"element","files":[{"path":"` +
			file + `","digest":"` + sum + `"}]}]}`,
	}
}

// TestTheExplorerCopyIsHeldToItsManifest: a file is answered only as the
// manifest lists it. Planted: other bytes, another tree digest, a path that
// leaves its folder.
func TestTheExplorerCopyIsHeldToItsManifest(t *testing.T) {
	t.Parallel()
	a := builtCopy("index.js")
	c, err := coreapi.ReadExplorerCopy(a)
	if err != nil {
		t.Fatal(err)
	}
	files, err := coreapi.ReadExplorerFiles(a, c, "element")
	if err != nil || len(files) != 1 || files[0].Path != "index.js" || string(files[0].Data) != "script" || c.Version != "v1.2.3" {
		t.Fatalf("files = %v %v of %v", files, err, c)
	}
	a["explorer/element/index.js"] = "changed"
	if files, err := coreapi.ReadExplorerFiles(a, c, "element"); err == nil || files != nil {
		t.Errorf("changed bytes answer %v, %v", files, err)
	}
	if _, err := coreapi.ReadExplorerFiles(a, c, "embed"); err == nil {
		t.Error("a packaging the copy lacks is answered")
	}
	a["explorer/manifest.json"] = strings.Replace(a["explorer/manifest.json"], `"digest":"sha256:`, `"digest":"sha256:0`, 1)
	if _, err := coreapi.ReadExplorerCopy(a); err == nil {
		t.Error("another tree digest is taken")
	}
	if _, err := coreapi.ReadExplorerCopy(builtCopy("../out.js")); err == nil {
		t.Error("a path that leaves its folder is taken")
	}
	if _, err := coreapi.ReadExplorerCopy(copyAssets{}); !errors.Is(err, coreapi.ErrNoExplorerCopy) {
		t.Errorf("no manifest answers %v", err)
	}
}
