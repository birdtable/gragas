package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// keyedPackage is a tree whose package.json writes a key twice.
type keyedPackage struct{ port.Tree }

func (keyedPackage) OpenIn(root model.Root, _ string) (model.Root, error) { return root, nil }

func (keyedPackage) ReadWithin(model.Root, string, int64, port.Names) ([]byte, error) {
	return []byte(`{"a\nzorbquux":1,"a\nzorbquux":2}`), nil
}

func TestARepeatedKeyOfAProjectFileOrTheRulebooksRowIsNotSaid(t *testing.T) {
	t.Parallel()
	_, pkg := packageVersion(keyedPackage{}, "", "node_modules/a")
	_, row := rulebookAt([]byte(`{"a\nzorbquux":1,"a\nzorbquux":2}`), "1.0.0", "")
	for _, err := range []error{pkg, row} {
		if err == nil {
			t.Fatal("read")
		}
		if got := err.Error(); strings.Contains(got, "zorbquux") || !strings.Contains(got, "at byte") {
			t.Errorf("said %q; want the place and no key", got)
		}
	}
}
