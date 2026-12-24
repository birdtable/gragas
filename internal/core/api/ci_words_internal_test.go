package coreapi

import (
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/port"
)

// ShippedWords is the words file the product ships, as its reader takes it.
func ShippedWords() CIWords {
	data, err := os.ReadFile("../../host/assets/audit/ci_words.yaml")
	if err != nil {
		panic(err)
	}
	words, err := project.ParseWords(data)
	if err != nil {
		panic(err)
	}
	return CIWords{words}
}

// WordsOf are words a test writes itself, as the operations hold them.
func WordsOf(words project.Words) CIWords { return CIWords{words} }

// ProgramEnds are the endings of a program's file name the words list.
func (w CIWords) ProgramEnds() []string { return w.read.ProgramEnds }

type oneAsset struct {
	port.Assets
	data []byte
	err  error
}

func (a oneAsset) Read(string) ([]byte, error) { return a.data, a.err }

// TestAWordsFileThatIsNotThereIsSaid: a words file that is not embedded, or is
// empty, gives words that say why they are missing. Risk: the CI and hook
// files are read with no words and reported as holding nothing.
func TestAWordsFileThatIsNotThereIsSaid(t *testing.T) {
	t.Parallel()
	for name, a := range map[string]oneAsset{"not embedded": {err: fs.ErrNotExist}, "empty": {data: []byte{}}} {
		if why := LoadCIWords(a).Missing(); !strings.HasPrefix(why, CIWordsFile) {
			t.Errorf("%s: %q, want the file named", name, why)
		}
	}
	if why := LoadCIWords(oneAsset{err: port.ErrUnavailable}).Missing(); why == "" {
		t.Error("a build with no assets has words")
	}
}
