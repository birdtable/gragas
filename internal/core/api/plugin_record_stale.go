package coreapi

// What an earlier call of a case left in a version folder. A file there is
// named by its case, so calls of two cases keep their own; a call of one case
// again would leave what it does not write beside what it does, and show a run
// that never happened.

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// isRecorderName says rel is a name plugins.Raw gives: <round>-<step> and one
// of its endings, or a file below <round>-<step>.files.
func isRecorderName(rel string) bool {
	stem, ending, _ := strings.Cut(rel, ".")
	round, step, _ := strings.Cut(stem, "-")
	for _, n := range []string{round, step} {
		if _, err := strconv.ParseUint(n, 10, 31); err != nil {
			return false
		}
	}
	switch ending {
	case "stdout", "stderr", "exit":
		return true
	}
	return strings.HasPrefix(ending, "files/")
}

// recordingPrefix starts the path of every file the case name records at the
// tool version: testdata/recordings/<tool>/<case>-.
func recordingPrefix(tool, name string) string {
	return "testdata/recordings/" + tool + "/" + name + "-"
}

// staleRecordings are the files the case name recorded at the tool version
// that writes does not hold, each at its path and with its digest, sorted.
func staleRecordings(p port.Ports, root model.Root, tool, name string, writes []string) ([]model.Target, error) {
	dir := "testdata/recordings/" + tool
	entries, err := p.Tree.List(root, dir, model.Every)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", dir, err)
	}
	var out []model.Target
	for _, e := range entries {
		rel, ours := strings.CutPrefix(e.Path, recordingPrefix(tool, name))
		if e.Dir || !ours || !isRecorderName(rel) || slices.Contains(writes, e.Path) {
			continue
		}
		data, err := p.Tree.Read(root, e.Path)
		if err != nil {
			return nil, fmt.Errorf("%s could not be read: %w", e.Path, err)
		}
		out = append(out, model.Target{Path: e.Path, Before: apply.DigestBytes(data), Delete: true})
	}
	slices.SortFunc(out, func(a, b model.Target) int { return strings.Compare(a.Path, b.Path) })
	return out, nil
}
