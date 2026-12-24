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

// LoadCIWords reads the words file from the Assets port. When it cannot be
// read, Refused says why: what needs the words is then not judged.
func LoadCIWords(a port.Assets) project.Words {
	data, err := a.Read(CIWordsFile)
	switch {
	case errors.Is(err, port.ErrUnavailable):
		return project.Words{}
	case err != nil:
		return project.Words{Refused: fmt.Sprintf("%s could not be read: %v", CIWordsFile, err)}
	}
	words, err := project.ParseWords(data)
	if err != nil {
		return project.Words{Refused: fmt.Sprintf("%s: %v", CIWordsFile, err)}
	}
	return words
}
