package coreapi

import (
	"errors"
	"io/fs"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// sharedRegistry is the project's registry of shared capabilities, the file
// whose rows the lint config renders a ban and an owner's exclusion from.
const sharedRegistry = "gate/shared.json"

// oldSharedRegistry is the name of a registry written in YAML, which nothing
// reads. It is looked for so that a project that holds one is told.
const oldSharedRegistry = "gate/shared.yaml"

// oldShared is the finding for a registry under its old name, there beside the
// JSON one or alone: the count of exclusions knows no owner by it.
func oldShared(repo fs.FS) []model.GateFinding {
	if _, err := fs.Stat(repo, oldSharedRegistry); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return []model.GateFinding{gateFinding(model.GateUnreadRecord, "shared", oldSharedRegistry, 0,
		oldSharedRegistry+" is not read, so the exclusions of its rows' owners are counted as any other",
		"write its rows as JSON in "+sharedRegistry+", as {\"shared\":[…]}, and delete "+oldSharedRegistry)}
}

// sharedOwners is the owner of each row of the work tree's registry that is
// banned and bans a call, since only such a row has an owner exclusion: the
// ban of a later row is not rendered, and a row that bans only an import has
// no call to make an exception for. A tree with no registry, one too large
// to read, or one that does not parse has no owners, so every exclusion of
// it stands counted. The registry is read as the work tree holds it, for
// both sides of the count: a row it adds, drops or moves is judged by its
// own gate.
func (a RepoAudit) sharedOwners() []audit.SharedOwner {
	if a.Src == nil {
		return nil
	}
	data, err := fs.ReadFile(a.Src, sharedRegistry)
	if err != nil || len(data) > maxRead {
		return nil
	}
	doc, err := ordered.ParseJSON(data)
	if err != nil {
		return nil
	}
	root, ok := doc.(*ordered.Map)
	if !ok {
		return nil
	}
	var out []audit.SharedOwner
	for _, row := range ordered.Maps(root.List("shared")) {
		name, owner := row.Str("capability"), row.Str("owner")
		if name == "" || owner == "" || row.Str("status") == "later" {
			continue
		}
		for _, p := range ordered.Maps(row.List("primitives")) {
			if p.Str("call") != "" {
				out = append(out, audit.SharedOwner{Row: name, Package: owner})
				break
			}
		}
	}
	return out
}
