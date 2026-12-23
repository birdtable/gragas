package coreapi

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// RenderingManifestFile is the manifest's name in the folder of the pages.
const RenderingManifestFile = "rendering-manifest.json"

// RenderingDigest is the digest a manifest holds of a file's bytes, and of
// the rows it was made from.
func RenderingDigest(data []byte) string { return digest.Prefixed(data) }

// EncodeRenderingManifest is m as the bytes of its file, the same for the same
// pages. previous is the manifest the folder holds, nil for none; one written
// for another profile is refused, since two exports into one folder would
// share one manifest.
func EncodeRenderingManifest(previous *model.RenderingManifest, m model.RenderingManifest) ([]byte, error) {
	if previous != nil && previous.Profile != m.Profile {
		return nil, fmt.Errorf("the folder holds pages of the profile %q; export the profile %q into a folder of its own",
			previous.Profile, m.Profile)
	}
	if err := checkRenderingPaths(m.Renderings); err != nil {
		return nil, err
	}
	b, err := contract.EncodeRenderingManifest(m)
	if err != nil {
		return nil, fmt.Errorf("write %s: %w", RenderingManifestFile, err)
	}
	return b, nil
}

// checkRenderingPaths refuses a path that is not a clean one inside the
// folder, and a path listed twice.
func checkRenderingPaths(renderings []model.Rendering) error {
	seen := map[string]bool{}
	for _, r := range renderings {
		if !fs.ValidPath(r.Path) || r.Path == "." || r.Path == RenderingManifestFile {
			return fmt.Errorf("the rendering manifest lists %q, which is no file inside its folder", r.Path)
		}
		if seen[r.Path] {
			return fmt.Errorf("the rendering manifest lists %q twice", r.Path)
		}
		seen[r.Path] = true
	}
	return nil
}

// ReadRenderingManifest reads the manifest of the folder root, nil when the
// folder holds none. One that fails its schema, or lists a path twice, is
// refused.
func ReadRenderingManifest(p port.Ports, root model.Root) (*model.RenderingManifest, error) {
	data, err := p.Tree.Read(root, RenderingManifestFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", RenderingManifestFile, err)
	}
	m, err := contract.ReadRenderingManifest(data, contract.Schemas{Check: p.Schema, Files: p.Assets, Cap: contract.MaxDocument})
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", RenderingManifestFile, err)
	}
	if err := checkRenderingPaths(m.Renderings); err != nil {
		return nil, err
	}
	return &m, nil
}

// CheckRenderings says how each file m lists stands in the folder root.
// sources answers the digest of the rows a path is made from now, "" for a
// path nothing is made for any more. Only the listed files are opened, and one
// that is a link out of the folder is refused.
func CheckRenderings(p port.Ports, root model.Root, m model.RenderingManifest, sources func(path string) string) ([]model.RenderingFile, error) {
	if err := checkRenderingPaths(m.Renderings); err != nil {
		return nil, err
	}
	out := []model.RenderingFile{}
	for _, r := range m.Renderings {
		now := ""
		data, err := p.Tree.Read(root, r.Path)
		switch {
		case err == nil:
			now = standingDigest(r.Path, data, r.WrittenHash)
		case !errors.Is(err, fs.ErrNotExist):
			return nil, fmt.Errorf("read the rendering %s: %w", r.Path, err)
		}
		state := digest.Compare(r.SourceHash, r.WrittenHash, sources(r.Path), now)
		out = append(out, model.RenderingFile{Path: r.Path, State: model.RenderingState(state)})
	}
	return out, nil
}
