package format

import (
	"errors"
	"strings"
	"testing"
)

func TestAHistoryLineThatCannotBeReadIsAFindingAtItsLine(t *testing.T) {
	t.Parallel()
	good, _, _ := strings.Cut(fixtureFilesOf(t, "base")[HistoryFile], "\n")
	w, root := world(t, map[string]string{HistoryFile: good + "\n\n{\"format\":3,\n" + good + "\n"})
	p := w.Ports()
	history, findings, err := ReadHistory(p.Tree, p.Schema, root, "")
	if err != nil || len(findings) != 1 || findings[0].File != HistoryFile || findings[0].Line != 3 {
		t.Fatalf("ReadHistory = %v, %v; want one finding at history.jsonl:3", findings, err)
	}
	if len(history) != 2 {
		t.Errorf("the lines on either side were not kept: %d", len(history))
	}
}

func TestANewerFormatInTheHistoryEndsNotReadyNamingBothVersions(t *testing.T) {
	t.Parallel()
	good, _, _ := strings.Cut(fixtureFilesOf(t, "base")[HistoryFile], "\n")
	w, root := world(t, map[string]string{HistoryFile: strings.Replace(good, `"format":3`, `"format":4`, 1) + "\n"})
	p := w.Ports()
	_, _, err := ReadHistory(p.Tree, p.Schema, root, "")
	nr, ok := errors.AsType[*NotReady](err)
	if !ok || nr.File != HistoryFile || nr.Found != 4 {
		t.Fatalf("err = %v; want *NotReady naming the history and format 4", err)
	}
	for _, want := range []string{HistoryFile, "format 4", "format 3"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%q does not name %q", err, want)
		}
	}
}
