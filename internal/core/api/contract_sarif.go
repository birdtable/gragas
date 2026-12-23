package coreapi

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ContractSARIF is got, the check of the document typed as file, as one SARIF
// document of the contract (cli.output.2): every finding is about that
// document, at the place documentPlace gives it. The names list is held to the
// place before it is encoded. tag is as for ValidationSARIF.
func ContractSARIF(p port.Ports, got model.ContractCheck, file, namesFile, tag string) ([]byte, error) {
	names, _, err := readBookNames(p.Owned, namesFile)
	if err != nil {
		return nil, err
	}
	place := names.Mask(documentPlace(p.Tree, file))
	v := model.Validation{Findings: slices.Clone(got.Findings)}
	for i := range v.Findings {
		v.Findings[i].File = place
	}
	return ValidationSARIF(v, tag)
}

// documentPlace is the file a person typed as a report another machine reads
// names it: relative to the project the run is in, however it was typed, and
// by its last name alone when it lies outside or cannot be placed, never by
// the folder that holds it. A word that is not shown keeps what stands for it.
// Where an address with a login stands further in, in the word or in the place,
// the place is the last name alone, or those same words where the login may
// reach into that name.
func documentPlace(tree port.Tree, file string) string {
	if shown := ShownWord(file); shown != file {
		return shown
	}
	last := path.Base(file)
	place, err := belowProject(tree, file)
	if err != nil {
		place = last
	}
	if !holdsLogin(file) && !holdsLogin(place) {
		return place
	}
	// A password may hold a slash, and its end is then in the last name.
	if holdsLogin(last) || strings.Contains(last, "@") {
		return notShown
	}
	return last
}

// belowProject is where file lies in the repository the working folder is in,
// or in the working folder where there is no repository.
func belowProject(tree port.Tree, file string) (string, error) {
	here, err := tree.Open("")
	if err != nil {
		return "", fmt.Errorf("open the working folder: %w", err)
	}
	root, err := tree.Locate(string(here), ".git")
	if errors.Is(err, fs.ErrNotExist) {
		root, err = here, nil
	}
	if err != nil {
		return "", fmt.Errorf("find the repository: %w", err)
	}
	dir, base := path.Split(file)
	folder, err := tree.Open(dir)
	if err != nil {
		return "", fmt.Errorf("open the document's folder: %w", err)
	}
	rel, err := tree.Within(root, strings.TrimSuffix(string(folder), "/")+"/"+base)
	if err != nil {
		return "", fmt.Errorf("place the document in the project: %w", err)
	}
	return rel, nil
}
