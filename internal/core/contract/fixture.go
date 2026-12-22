package contract

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/port"
)

// FixtureDir is the folder of the Assets port that holds the fixture
// rulebook's documents: a generated copy of the repository's contract/fixture
// (the embed site cannot reach the folder above it).
const FixtureDir = "contract/fixture"

// suiteDirs are the folders of the Assets port that hold the conformance
// suite: the cases with their files, and the schemas they name.
func suiteDirs() []string { return []string{"fixture", "format/schema", "project/schema"} }

// FixtureFile is one file of what `contract fixture` writes.
type FixtureFile struct {
	// Path is slash-separated and relative to the folder written.
	Path string
	// Data is its bytes.
	Data []byte
}

// Fixture is the fixture rulebook's documents, at the top of the folder, and
// the conformance suite, each of its files at its path in the Assets port, so
// that the paths the cases name resolve. The files are sorted by path.
func Fixture(files port.Assets) ([]FixtureFile, error) {
	var out []FixtureFile
	for _, dir := range append([]string{FixtureDir}, suiteDirs()...) {
		paths, err := files.List(dir)
		if err != nil {
			return nil, fmt.Errorf("list the fixture's files under %s: %w", dir, err)
		}
		if len(paths) == 0 {
			return nil, fmt.Errorf("the build holds no fixture files under %s", dir)
		}
		for _, p := range paths {
			data, err := files.Read(p)
			if err != nil {
				return nil, fmt.Errorf("read the fixture's %s: %w", p, err)
			}
			out = append(out, FixtureFile{Path: strings.TrimPrefix(p, FixtureDir+"/"), Data: data})
		}
	}
	slices.SortFunc(out, func(a, b FixtureFile) int { return strings.Compare(a.Path, b.Path) })
	return out, nil
}
