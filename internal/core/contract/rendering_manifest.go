package contract

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
)

// ReadRenderingManifest reads data, the manifest of a docs export, as ReadGrid
// reads a grid: a field the schema does not know, a path that leaves the
// folder and a hash that names no algorithm are all *Refused.
func ReadRenderingManifest(data []byte, s Schemas) (model.RenderingManifest, error) {
	var doc mc.RenderingManifestDocument
	obj, err := readCurrent(RenderingManifest, data, s)
	if err != nil {
		return model.RenderingManifest{}, err
	}
	if err := strict(RenderingManifest, obj, &doc, s.say); err != nil {
		return model.RenderingManifest{}, err
	}
	m := model.RenderingManifest{
		Profile: string(doc.Profile),
		Accepted: mapped(doc.Accepted, func(a mc.RenderingManifestDocumentAccepted) model.Acceptance {
			return model.Acceptance{Fields: mapped(a.Fields, textString), Set: string(a.Set), Who: string(a.Who), When: string(a.When)}
		}),
	}
	m.Renderings = mapped(doc.Renderings, func(r mc.RenderingManifestDocumentRenderings) model.Rendering {
		return model.Rendering{
			Path: string(r.Path), SourceHash: string(r.SourceHash), WrittenHash: string(r.WrittenHash),
			Language: string(r.Language), Omitted: mapped(r.Omitted, textString), Anchors: r.Anchors,
			Rules: mapped(r.Rules, func(v mc.RenderingManifestDocumentRenderingsRules) model.RenderingRule {
				return model.RenderingRule{Rule: string(v.Rule), Standing: string(v.Standing)}
			}),
			Attribution: mapped(r.Attribution, func(v mc.RenderingManifestDocumentRenderingsAttribution) model.Attribution {
				return model.Attribution{Kind: string(v.Kind), Licence: string(v.Licence), Text: string(v.Text)}
			}),
		}
	})
	return m, nil
}

func textString(t mc.Text) string { return string(t) }

// EncodeRenderingManifest is the canonical bytes of m. Its files are written
// by path and every list in one order, so the same pages give the same bytes.
func EncodeRenderingManifest(m model.RenderingManifest) ([]byte, error) {
	doc := mc.RenderingManifestDocument{
		Profile: mc.Slug(m.Profile), Accepted: []mc.RenderingManifestDocumentAccepted{}, Renderings: []mc.RenderingManifestDocumentRenderings{},
	}
	for _, a := range slices.SortedFunc(slices.Values(m.Accepted), func(a, b model.Acceptance) int {
		return cmp.Or(cmp.Compare(a.Set, b.Set), cmp.Compare(a.When, b.When), cmp.Compare(a.Who, b.Who))
	}) {
		doc.Accepted = append(doc.Accepted, mc.RenderingManifestDocumentAccepted{
			Fields: sortedTexts(a.Fields), Set: mc.Digest(a.Set), Who: mc.Text(a.Who), When: mc.Timestamp(a.When),
		})
	}
	for _, r := range slices.SortedFunc(slices.Values(m.Renderings), func(a, b model.Rendering) int { return cmp.Compare(a.Path, b.Path) }) {
		doc.Renderings = append(doc.Renderings, renderingOf(r))
	}
	out, err := Encode(RenderingManifest, doc)
	if err != nil {
		return nil, fmt.Errorf("encode the rendering manifest: %w", err)
	}
	return out, nil
}

func sortedTexts(in []string) []mc.Text {
	out := []mc.Text{}
	for _, v := range slices.Sorted(slices.Values(in)) {
		out = append(out, mc.Text(v))
	}
	return out
}

func renderingOf(r model.Rendering) mc.RenderingManifestDocumentRenderings {
	out := mc.RenderingManifestDocumentRenderings{
		Path: mc.Path(r.Path), SourceHash: mc.Digest(r.SourceHash), WrittenHash: mc.Digest(r.WrittenHash),
		Language: mc.Language(r.Language), Omitted: sortedTexts(r.Omitted), Anchors: r.Anchors,
		Rules:       []mc.RenderingManifestDocumentRenderingsRules{},
		Attribution: []mc.RenderingManifestDocumentRenderingsAttribution{},
	}
	for _, v := range slices.SortedFunc(slices.Values(r.Rules), func(a, b model.RenderingRule) int { return cmp.Compare(a.Rule, b.Rule) }) {
		out.Rules = append(out.Rules, mc.RenderingManifestDocumentRenderingsRules{Rule: mc.ID(v.Rule), Standing: mc.Standing(v.Standing)})
	}
	for _, v := range slices.SortedFunc(slices.Values(r.Attribution), func(a, b model.Attribution) int { return cmp.Compare(a.Kind, b.Kind) }) {
		out.Attribution = append(out.Attribution, mc.RenderingManifestDocumentRenderingsAttribution{
			Kind: mc.RenderingManifestDocumentRenderingsAttributionKind(v.Kind), Licence: mc.Text(v.Licence), Text: mc.Text(v.Text),
		})
	}
	return out
}
