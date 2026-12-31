package coreapi

// A ledger file of the project as a target of a write.

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// projectFile reads file in root, which may be absent.
func projectFile(tree port.Tree, root model.Root, file string) (ledgerFile, error) {
	out := ledgerFile{root: root, file: file}
	data, err := tree.Read(root, file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return out, nil
	case err != nil:
		return out, fmt.Errorf("read %s: %w", file, err)
	}
	out.data, out.exists = data, true
	return out, nil
}

// target is the file replaced whole by data, held to the bytes it was read as.
func (r ledgerFile) target(data []byte) model.Target {
	return model.Target{Path: r.file, Data: data, Before: r.input().Digest}
}
