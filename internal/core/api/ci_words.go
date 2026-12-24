package coreapi

import (
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/port"
)

// CIWordsFile is the file of the Assets port that holds the words gragas looks
// for in a project's own files.
const CIWordsFile = "audit/ci_words.yaml"

// CIWords are the words of CIWordsFile as the operations hold them: a caller
// loads them and hands them on, and reaches nothing of them.
type CIWords struct{ read project.Words }

// Missing is why the words cannot be used, "" where they can.
func (w CIWords) Missing() string { return w.read.Missing() }

// LoadCIWords reads the words file from the Assets port. When it cannot be
// read, Missing says why: what needs the words is then not judged.
func LoadCIWords(a port.Assets) CIWords {
	data, err := a.Read(CIWordsFile)
	switch {
	case errors.Is(err, port.ErrUnavailable):
		return CIWords{}
	case err != nil:
		return CIWords{project.Words{Refused: fmt.Sprintf("%s could not be read: %v", CIWordsFile, err)}}
	}
	words, err := project.ParseWords(data)
	if err != nil {
		return CIWords{project.Words{Refused: fmt.Sprintf("%s: %v", CIWordsFile, err)}}
	}
	return CIWords{words}
}
