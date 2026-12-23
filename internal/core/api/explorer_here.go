package coreapi

// The here view of the standalone explorer: the project's report, in the page.

import (
	"encoding/json"
	"errors"
	"io/fs"
	"path"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// reportBlock is the name of the standalone page's block for the report.
const reportBlock = "report.json"

// hereReport is the report file of the project whose folder lies at folder
// below root, with each name of the list hidden,
// and nil when the project has none: the here view then says so. A report that
// does not read, or is not JSON, is not ready.
func hereReport(tree port.Tree, root model.Root, folder, file string, names *format.Names) ([]byte, error) {
	if file == "" {
		return nil, nil
	}
	at := path.Join(folder, file)
	data, err := tree.ReadWithin(root, at, contract.MaxDocument, port.SoleName)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, maskErr(names, docsNotReady("read %s: %w", at, err))
	case !json.Valid(data):
		return nil, maskErr(names, docsNotReady("%s is not JSON: remove the file, and the page is made with no report", at))
	}
	shown, err := shownFiles([]model.File{{Path: at, Data: data}}, names)
	if err != nil {
		return nil, err
	}
	return shown[0].Data, nil
}
