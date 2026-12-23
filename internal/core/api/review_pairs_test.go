package coreapi

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// heldPairs is a Tree of the files of a copy, read by their paths.
type heldPairs struct {
	port.Tree
	files map[string]string
}

func (t heldPairs) ReadWithin(_ model.Root, path string, _ int64, _ port.Names) ([]byte, error) {
	data, ok := t.files[path]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return []byte(data), nil
}

// TestAPairOfAReviewFileThatIsNotTheListedOneEndsTheRender: a copy whose bytes
// are not those listed is a fault here and is named; what the release itself
// lacks is left out.
// Risk: a review file written without a pair, and nobody told.
func TestAPairOfAReviewFileThatIsNotTheListedOneEndsTheRender(t *testing.T) {
	t.Parallel()
	const good, bad = "pairs/go.style.2/1/good.go", "pairs/go.style.2/1/bad.go"
	listed := func(path, data string) model.LockFile {
		return model.LockFile{Path: path, Digest: digest.Prefixed([]byte(data))}
	}
	cases := []struct {
		name  string
		files []model.LockFile
		shown bool
		says  string
	}{
		{name: "both as listed", files: []model.LockFile{listed(good, "g"), listed(bad, "b")}, shown: true},
		{name: "other bytes", files: []model.LockFile{listed(good, "g"), listed(bad, "what was released")}, says: bad + " is not the file the release lists"},
		{name: "no bad side", files: []model.LockFile{listed(good, "g")}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			p := port.Ports{Tree: heldPairs{files: map[string]string{good: "g", bad: "b"}}}
			pair, err := reviewPairs(p, pairPlace{}, func(model.RuleID) ([]model.LockFile, error) { return c.files, nil })("go.style.2", 1)
			said := ""
			if err != nil {
				said = err.Error()
			}
			if (c.says == "") != (err == nil) || !strings.Contains(said, c.says) || (pair != nil) != c.shown {
				t.Errorf("pair %v, %q; want shown %t, saying %q", pair, said, c.shown, c.says)
			}
		})
	}
}
