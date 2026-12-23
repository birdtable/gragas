package coreapi

// What a docs export does to the folder, decided from what the folder holds.

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/publish"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// docsPlanned is the files to write and to remove, and the answer of the run
// that does so.
type docsPlanned struct {
	targets []model.Target
	answer  model.DocsExport
}

func (d docsPlanned) delta() model.Delta {
	out := model.Delta{}
	for _, t := range d.targets {
		out.Changes = append(out.Changes, model.Change{Entity: "file:" + t.Path})
	}
	return out
}

// planDocs compares want with the folder root. A folder of another profile,
// a manifest that does not read, a path that leaves the folder and a file the
// manifest does not list where a page goes are each refused.
func planDocs(p port.Ports, root model.Root, want docsWanted) (docsPlanned, error) {
	var none docsPlanned
	last, err := ReadRenderingManifest(p, root)
	if err != nil {
		return none, &apply.RefusedError{Reason: err.Error(), Hint: "export into a new folder", Advice: true}
	}
	// a manifest that lists nothing is the one that made the folder
	if last != nil && len(last.Renderings) > 0 && last.Profile != want.profile {
		return none, &apply.RefusedError{Reason: fmt.Sprintf("the folder holds pages of the profile %q, not of %q", last.Profile, want.profile),
			Hint: "export into a new folder", Advice: true}
	}
	if err := notWritten(last, want.writes()); err != nil {
		return none, err
	}
	d := docsPlanned{answer: model.DocsExport{Schema: model.DocsExportSchema, Edited: []string{}, Left: []string{}}}
	listed := map[string]model.Rendering{}
	manifest := model.RenderingManifest{Profile: want.profile, Renderings: []model.Rendering{}}
	if last != nil {
		manifest.Accepted = last.Accepted
		for _, r := range last.Renderings {
			listed[r.Path] = r
		}
	}
	if err := d.addPages(p, root, want, listed, &manifest); err != nil {
		return none, err
	}
	for _, path := range slices.Sorted(maps.Keys(listed)) {
		have, held, err := docsHeld(p, root, path)
		switch {
		case err != nil:
			return none, err
		case !held:
		case standingDigest(path, have, listed[path].WrittenHash) == listed[path].WrittenHash:
			d.targets = append(d.targets, model.Target{Path: path, Before: apply.DigestBytes(have), Delete: true})
		default:
			d.answer.Left = append(d.answer.Left, path)
		}
	}
	if err := d.addManifest(p, root, last, manifest); err != nil {
		return none, err
	}
	d.answer.Findings = docsFindings(last, want, manifest)
	d.answer.Written, d.answer.Removed = sortedPaths(d.targets, false), sortedPaths(d.targets, true)
	return d, nil
}

// notOurs refuses a manifest that lists a file no export could have written:
// its digest alone lets nothing be replaced or removed.
func notOurs(last *model.RenderingManifest, nav model.DocsNav) error {
	return notWritten(last, docsWanted{nav: nav}.writes())
}

// writes says which paths an export of want may replace or remove.
func (w docsWanted) writes() func(path string) bool {
	if w.own != nil {
		return w.own
	}
	return func(path string) bool { return publish.Writes(w.nav, path) }
}

func notWritten(last *model.RenderingManifest, writes func(string) bool) error {
	if last == nil {
		return nil
	}
	var strange []string
	for _, r := range last.Renderings {
		if !writes(r.Path) {
			strange = append(strange, model.Shown(r.Path))
		}
	}
	if len(strange) == 0 {
		return nil
	}
	slices.Sort(strange)
	return &apply.RefusedError{Reason: "the manifest lists files no export writes: " + strings.Join(strange, ", "),
		Hint: "export into a new folder", Advice: true}
}

// addPages writes each page that differs, and takes it off listed. A file the
// manifest does not list where a page goes refuses the run.
func (d *docsPlanned) addPages(p port.Ports, root model.Root, want docsWanted, listed map[string]model.Rendering, m *model.RenderingManifest) error {
	var foreign []string
	for _, page := range want.pages {
		m.Renderings = append(m.Renderings, page.Rendering)
		if strings.HasPrefix(page.Path, "rules/") {
			d.answer.Rules++
		}
		have, held, err := docsHeld(p, root, page.Path)
		if err != nil {
			return err
		}
		was, ours := listed[page.Path]
		delete(listed, page.Path)
		switch {
		case held && !ours:
			foreign = append(foreign, page.Path)
		case held && (bytes.Equal(have, page.Data) || bytes.Equal(asWritten(page.Path, have), page.Data)):
		default:
			t := model.Target{Path: page.Path, Data: page.Data}
			if held {
				t.Before = apply.DigestBytes(have)
				if standingDigest(page.Path, have, was.WrittenHash) != was.WrittenHash {
					d.answer.Edited = append(d.answer.Edited, page.Path)
				}
			}
			d.targets = append(d.targets, t)
		}
	}
	if len(foreign) > 0 {
		return &apply.RefusedError{Reason: "the manifest lists no such file, and a page has to go there: " + strings.Join(foreign, ", "),
			Hint: "move these files away, or export into a new folder", Advice: true}
	}
	return nil
}

// addManifest writes the manifest last, when its bytes differ.
func (d *docsPlanned) addManifest(p port.Ports, root model.Root, last *model.RenderingManifest, m model.RenderingManifest) error {
	data, err := EncodeRenderingManifest(last, m)
	if err != nil {
		return err
	}
	have, held, err := docsHeld(p, root, RenderingManifestFile)
	if err != nil || held && bytes.Equal(asWritten(RenderingManifestFile, have), data) {
		return err
	}
	t := model.Target{Path: RenderingManifestFile, Data: data}
	if held {
		t.Before = apply.DigestBytes(have)
	}
	d.targets = append(d.targets, t)
	return nil
}

// docsHeld is the file at path, and whether there is one.
func docsHeld(p port.Ports, root model.Root, path string) ([]byte, bool, error) {
	data, err := p.Tree.Read(root, path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, false, nil
	case errors.Is(err, port.ErrOutside):
		return nil, false, &apply.RefusedError{Reason: path + " leaves the folder through a link", Hint: "remove the link", Advice: true}
	case err != nil:
		return nil, false, fmt.Errorf("read %s: %w", path, err)
	}
	return data, true, nil
}

// docsFindings are those of the pages' links, the anchors that moved since
// the last export, and the omissions the folder has not accepted.
func docsFindings(last *model.RenderingManifest, want docsWanted, m model.RenderingManifest) []model.Finding {
	out := slices.Clone(want.bad)
	if last != nil {
		out = append(out, publish.MovedAnchors(*last, want.pages)...)
	}
	return append(out, omissionFindings(want.profile, m, want.record.entries)...)
}
