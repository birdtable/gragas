package coreapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// explorerManifest is where the program's copy of the explorer lists its
// files: `task explorer-copy` writes it, and the placeholder has none.
const explorerManifest = "explorer/manifest.json"

// ErrNoExplorerCopy is the answer of a build that embeds the placeholder page.
var ErrNoExplorerCopy = errors.New("this build holds no copy of the explorer")

// ReadExplorerCopy reads the manifest and holds it to itself: every name and
// path stays below its folder, and the tree's digest is the one of its lines.
func ReadExplorerCopy(a port.Assets) (model.ExplorerCopy, error) {
	data, err := a.Read(explorerManifest)
	if errors.Is(err, fs.ErrNotExist) {
		return model.ExplorerCopy{}, ErrNoExplorerCopy
	}
	if err != nil {
		return model.ExplorerCopy{}, fmt.Errorf("the explorer's manifest could not be read: %w", err)
	}
	var c model.ExplorerCopy
	if err := json.Unmarshal(data, &c); err != nil {
		return model.ExplorerCopy{}, fmt.Errorf("the explorer's manifest is not one: %w", err)
	}
	var tree strings.Builder
	for _, p := range c.Packagings {
		if !fs.ValidPath(p.Name) || p.Name == "." || strings.Contains(p.Name, "/") {
			return model.ExplorerCopy{}, fmt.Errorf("the explorer's manifest names a packaging %q", p.Name)
		}
		for _, f := range p.Files {
			if !fs.ValidPath(f.Path) || f.Path == "." {
				return model.ExplorerCopy{}, fmt.Errorf("the explorer's manifest lists a path %q", f.Path)
			}
			tree.WriteString(f.Digest + "  " + p.Name + "/" + f.Path + "\n")
		}
	}
	if got := digest.Prefixed([]byte(tree.String())); got != c.Digest {
		return model.ExplorerCopy{}, fmt.Errorf("the explorer's manifest says %s for its files, which make %s", c.Digest, got)
	}
	return c, nil
}

// ReadExplorerFiles reads one packaging's files, by path below its folder, each
// held to its digest. It answers none unless all of them hold, so a caller
// writes a whole packaging or nothing.
func ReadExplorerFiles(a port.Assets, c model.ExplorerCopy, packaging string) ([]model.File, error) {
	for _, p := range c.Packagings {
		if p.Name != packaging {
			continue
		}
		out := make([]model.File, 0, len(p.Files))
		for _, f := range p.Files {
			data, err := a.Read(path.Join(path.Dir(explorerManifest), p.Name, f.Path))
			if err != nil {
				return nil, fmt.Errorf("the explorer's %s/%s could not be read: %w", p.Name, f.Path, err)
			}
			if digest.Prefixed(data) != f.Digest {
				return nil, fmt.Errorf("the explorer's %s/%s is not the file the manifest lists", p.Name, f.Path)
			}
			out = append(out, model.File{Path: f.Path, Data: data})
		}
		return out, nil
	}
	return nil, fmt.Errorf("the explorer's copy has no packaging %q", packaging)
}
