package contract

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
)

// structureFromTags is the structure the bundle's fixed shape holds, built
// from the rulebook's tags: a tag of each dimension the shape names, placed by
// what it implies, in the order of the tags' ids. A dimension the rulebook
// lacks gives an empty list. Tag ids are unique across dimensions, so a
// concern's id is its part, a full stop and its slug, and a kind's is the
// dimension's name, a full stop and its slug; the shape's slug is the id
// without that prefix. A tag the shape has no place for is refused by name.
func (w *bundleWriter) structureFromTags(v model.Vocabulary, guides map[string]string) mc.Structure {
	out := mc.Structure{Layers: []mc.StructureLayers{}, Parts: []mc.StructureParts{}}
	// The shape's names for the dimensions, each written here and nowhere else.
	of := map[string][]model.VocabularyTag{}
	for _, t := range slices.SortedFunc(slices.Values(v.Tags), func(a, b model.VocabularyTag) int { return strings.Compare(a.ID, b.ID) }) {
		of[t.Dimension] = append(of[t.Dimension], t)
	}
	layers, parts, concerns, kinds := of["layer"], of["part"], of["concern"], of["kind"]

	placed := map[string]bool{}
	for i, l := range layers {
		out.Layers = append(out.Layers, mc.StructureLayers{Slug: mc.Slug(l.ID), Name: mc.Text(l.Description), Order: i + 1})
		order := 0
		for _, p := range parts {
			if !slices.Contains(p.Implies, l.ID) {
				continue
			}
			if placed[p.ID] {
				w.refuse("the part %s: it implies two layers, and the bundle places it in one", p.ID)
				continue
			}
			placed[p.ID] = true
			order++
			part := mc.StructureParts{
				Slug: mc.Slug(p.ID), Name: mc.Text(p.Description), Layer: mc.Slug(l.ID), Order: order,
				Guide: mc.TextOrEmpty(guides[p.ID]), Owners: []mc.Text{}, Aliases: []mc.Slug{},
			}
			part.Concerns = concernsOf(p.ID, concerns, placed)
			out.Parts = append(out.Parts, part)
		}
	}
	for _, p := range parts {
		if !placed[p.ID] {
			w.refuse("the part %s: it implies no layer, so the bundle has no place for it", p.ID)
		}
	}
	for _, c := range concerns {
		if !placed[c.ID] {
			w.refuse("the concern %s: it implies %q, and it must imply one part of a layer, the one its id begins with", c.ID, c.Implies)
		}
	}
	out.Kinds = w.kindsFromTags(kinds)
	return out
}

// concernsOf are part's concerns: each that implies it alone and whose id
// begins with it, marked as placed.
func concernsOf(part string, concerns []model.VocabularyTag, placed map[string]bool) []mc.StructurePartsConcerns {
	var out []mc.StructurePartsConcerns
	for _, c := range concerns {
		if slug, ok := strings.CutPrefix(c.ID, part+"."); ok && slices.Equal(c.Implies, []string{part}) {
			placed[c.ID] = true
			out = append(out, mc.StructurePartsConcerns{Slug: mc.Slug(slug), Name: mc.Text(c.Description), Order: len(out) + 1})
		}
	}
	return out
}

func (w *bundleWriter) kindsFromTags(kinds []model.VocabularyTag) []mc.StructureKinds {
	out := []mc.StructureKinds{}
	for _, k := range kinds {
		slug, ok := strings.CutPrefix(k.ID, "kind.")
		if !ok {
			w.refuse("the kind %s: its id does not begin with \"kind.\"", k.ID)
			continue
		}
		out = append(out, mc.StructureKinds{Slug: mc.Slug(slug), Name: mc.Text(k.Description), Description: mc.TextOrEmpty(k.Description)})
	}
	return out
}
