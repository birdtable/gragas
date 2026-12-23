package coreapi

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// cutReport is a tree whose every file is a report cut off in its middle.
type cutReport struct{ port.Tree }

func (cutReport) ReadWithin(model.Root, string, int64, port.Names) ([]byte, error) {
	return []byte(`{"findings":`), nil
}

// TestAReportThatIsNotJSONIsNamedWithItsListedNameHidden: the refusal names the
// file by its path, with each name of the list hidden, and is still not ready.
// Risk: a listed name in a folder's name reaches the screen by an error.
func TestAReportThatIsNotJSONIsNamedWithItsListedNameHidden(t *testing.T) {
	t.Parallel()
	names, err := format.ParseNames([]byte("zorbquux\n"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = hereReport(cutReport{}, "", "zorbquux", "report.json", names)
	if !errors.Is(err, ErrNotReady) {
		t.Fatalf("got %v, want not ready", err)
	}
	if said := err.Error(); strings.Contains(said, "zorbquux") || !strings.Contains(said, format.MaskedName+"/report.json is not JSON") {
		t.Errorf("said %q", said)
	}
}
