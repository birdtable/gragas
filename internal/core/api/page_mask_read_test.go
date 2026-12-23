package coreapi

import (
	"context"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestAQuotedRefusalHidesAListedName: a refusal quotes what a file says, and
// masking it still finds a name with a sign that shows nothing. A page of docs
// with such codes and no name stays byte for byte.
func TestAQuotedRefusalHidesAListedName(t *testing.T) {
	t.Parallel()
	names, err := format.ParseNames([]byte("zorbquux\n"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = readPinned(context.Background(), port.Ports{}, Releases{}, pinned{role: "parent", rulebook: "acme", version: "zorb\u200bquux"})
	if err == nil || names.Mask(err.Error()) != format.MaskedName {
		t.Errorf("the refusal is %v", err)
	}
	const bs = "\x5c"
	page := "a " + bs + "u200b b, " + bs + "x41, C:" + bs + "out" + bs + "u1234\n"
	got, err := maskedFiles([]model.File{{Path: "a.md", Data: []byte(page)}}, names)
	if err != nil || len(got) != 1 || string(got[0].Data) != page {
		t.Errorf("a page with no name: %q, %v", got, err)
	}
}
