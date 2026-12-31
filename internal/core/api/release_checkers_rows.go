package coreapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// rowTested says whether tests, the path a row of checkers.jsonl names below
// the folder of the checker name at the repository's root, holds a committed
// file with more than white space in it, as HEAD has it. "" names none, and a
// path that is not below that folder is refused.
func rowTested(ctx context.Context, h port.History, root model.Root, name, tests string) (bool, error) {
	if tests == "" {
		return false, nil
	}
	clean := strings.TrimSuffix(tests, "/")
	if clean == "." || !fs.ValidPath(clean) {
		return false, checkerRefusal("name the tests by a path below the checker's folder",
			"%s gives the checker %s the tests %s, which is no path below %s/%s", checkersTable, model.ShownApart(name), model.ShownApart(tests), folderCheckers, name)
	}
	base := path.Join(folderCheckers, name)
	files, err := h.Files(ctx, root, "HEAD")
	if errors.Is(err, port.ErrNoRev) {
		return false, nil // nothing is committed yet
	}
	if err != nil {
		return false, fmt.Errorf("list the committed files of %s: %w", base, err)
	}
	at := path.Join(base, clean)
	for _, e := range files {
		if e.Link || e.Submodule || e.Path != at && !strings.HasPrefix(e.Path, at+"/") {
			continue
		}
		data, err := h.Blob(ctx, root, "HEAD", e.Path)
		if errors.Is(err, port.ErrPastCap) {
			return true, nil
		}
		if err != nil {
			return false, fmt.Errorf("read %s at HEAD: %w", e.Path, err)
		}
		if len(bytes.TrimSpace(data)) > 0 {
			return true, nil
		}
	}
	return false, nil
}
