package coreapi

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// bindingCompare is how two bindings of one entry compare, by the rank of the
// plugin that serves the tool: looser when link reads it as loosening,
// unknown when it cannot be ranked (which the diff counts as loosened), tighter when it tightens, and the same otherwise.
func bindingCompare(rank func(tool string) link.Rank) release.CompareBinding {
	return func(was, now model.Binding) release.Order {
		r := rank(now.Tool)
		switch same, against := link.Tighten(r, was, now); {
		case link.Loosens(r, was, now):
			return release.OrderLooser
		case same:
			return release.OrderSame
		case against == nil:
			return release.OrderTighter
		}
		return release.OrderUnknown
	}
}

// told is what a release is listed with and not refused over, the bindings
// without a proof aside (unproven) and the tools whose proofs' age was not
// compared.
func told(b model.Bundle, aged proofAge, bumped release.Bumped, expected *release.Level) []string {
	var out []string
	if e := b.Book.Identity.Extends; e != nil {
		out = append(out, sourceLeftOut("parent", e.Rulebook, e.Source)...)
	}
	for _, im := range b.Book.Identity.Imports {
		out = append(out, sourceLeftOut("import", im.Rulebook, im.Source)...)
	}
	for _, u := range aged.unavailable() {
		out = append(out, u.Name+" was "+u.Reason)
	}
	if expected != nil && !bumped.First && release.Exceeds(bumped.Level, *expected) {
		out = append(out, fmt.Sprintf("the bump is %s, larger than the %s expected", bumped.Level, *expected))
	}
	if t := b.Grid.TestedSet; t != nil {
		for _, v := range t.Tools {
			if !slices.ContainsFunc(b.Grid.Cells, func(c model.Cell) bool { return c.ToolVersion == v.Version }) {
				out = append(out, fmt.Sprintf("the tested set holds %s %s, which no proof column holds", v.Name, v.Version))
			}
		}
	}
	return out
}

// sourceLeftOut is said of a parent or an import whose source the release does not
// carry (withoutPaths), and prints no path.
func sourceLeftOut(role, rulebook, source string) []string {
	switch {
	case model.PortableSource(source):
		return nil
	case source == "":
		return []string{fmt.Sprintf("the release names no source for its %s %s: rulebook.json gives none, and others need an address to fetch it", role, rulebook)}
	}
	return []string{fmt.Sprintf("the release names no source for its %s %s: the one rulebook.json gives is no https:// or ssh:// address and is left out, and others need an address to fetch it", role, rulebook)}
}

// expectedLevel is the size of bump named, nil for none.
func expectedLevel(name string) (*release.Level, error) {
	for _, l := range []release.Level{release.LevelPatch, release.LevelMinor, release.LevelMajor} {
		if l.String() == name {
			return &l, nil
		}
	}
	if name != "" {
		return nil, fmt.Errorf("the bump expected is %q, which is not patch, minor or major", name)
	}
	return nil, nil
}

// versionRefusals is the refusal of a rulebook that declares a version which is
// neither the previous release's, which the yes raises, nor this release's,
// which a person may have written ahead of it. Any other was typed by hand, and
// is neither published nor written over.
func versionRefusals(rep BookReport, plan ReleasePlan) []model.BundleRefusal {
	declared := rep.Book.Identity.Version
	if plan.First || declared == plan.Previous || declared == plan.Version {
		return nil
	}
	return []model.BundleRefusal{{
		Subject: bookAt{dir: rep.Dir, tables: rep.tables}.identity(),
		Why: fmt.Sprintf("it declares version %s, which is neither %s, the last release, nor %s, which this release's changes make; set it to %s",
			declared, plan.Previous, plan.Version, plan.Version),
	}}
}
