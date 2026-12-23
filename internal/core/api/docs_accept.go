package coreapi

// A host's omissions and the yes to them (docs/spec.md S74).

import (
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// OmissionDigest is the digest of a set of omitted fields, the same in any
// order.
func OmissionDigest(fields []string) string {
	return RenderingDigest([]byte(strings.Join(slices.Sorted(slices.Values(fields)), "\n")))
}

// omissionFindings are those of the fields the pages of m leave out. A yes
// holds for the very set it listed, and only as long as its line is in history.
func omissionFindings(profile string, m model.RenderingManifest, history []model.HistoryEntry) []model.Finding {
	var out []model.Finding
	left := map[string]bool{}
	for _, r := range m.Renderings {
		for _, field := range r.Omitted {
			left[field] = true
		}
	}
	now, accepted := slices.Sorted(maps.Keys(left)), false
	for _, a := range m.Accepted {
		switch {
		case !recordedYes(profile, a, history):
			out = append(out, model.Finding{Entity: RenderingManifestFile, Msg: unrecordedYes(a)})
		case slices.Equal(a.Fields, now):
			accepted = true
		}
	}
	if len(now) > 0 && !accepted {
		out = append(out, model.Finding{Entity: "profile:" + profile,
			Msg: "the profile leaves out " + strings.Join(now, ", ") + ", and the folder has not accepted that"})
	}
	return out
}

// unrecordedYes says an entry of accepted that no line of the history backs.
func unrecordedYes(a model.Acceptance) string {
	return "the acceptance of " + strings.Join(a.Fields, ", ") + " has no line in the history that says it, so it accepts nothing"
}

// recordedYes is whether history holds the yes the entry a claims: the line of
// this profile with the digest of a's own fields, by who and when a names.
// The line is read without checking the chain: check judges the history.
func recordedYes(profile string, a model.Acceptance, history []model.HistoryEntry) bool {
	set := OmissionDigest(a.Fields)
	return a.Set == set && slices.ContainsFunc(history, func(e model.HistoryEntry) bool {
		return e.Kind == model.DocsKind && e.Entity == "docs:"+profile && e.Who == a.Who && e.When == a.When &&
			slices.ContainsFunc(e.Changed, func(c model.FieldChange) bool {
				return c.Field == omissionsField && string(c.After) == set
			})
	})
}

// omissionsField is the field of a docs line that holds the digest of the set.
const omissionsField = "omissions"
