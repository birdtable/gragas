package coreapi

// The line that prints the rules of the staged files at a commit.

import (
	"errors"

	"github.com/birdtable/gragas/internal/model"
)

// rulesSays is where the line of the staged files' rules goes.
const rulesSays = "the pre-commit hook too, above check's line so that check's result is the hook's, if you want the rules of the staged files printed: it ends 0, and check does not ask for it"

// stagedRulesLine prints the rules of the files a commit holds: git names
// them, from the folder the hook is in and unquoted, and query reads the names.
func stagedRulesLine(line LineMaker) (string, error) {
	// A shell that writes no line for a program other than gragas gets none:
	// a pipe put into words is nothing to paste.
	names, err := line([]string{"git", "-c", "core.quotePath=false", "diff", "--cached", "--name-only", "--relative", "--diff-filter=ACMR"})
	if errors.Is(err, model.ErrOtherProgram) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	query, err := lineOrWords(line, []string{"gragas", "query", standardQuery, "--files-from", "-", "--hook"})
	if err != nil {
		return "", err
	}
	return names + " | " + query, nil
}
