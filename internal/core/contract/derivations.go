package contract

import (
	"slices"
	"strings"
)

// Each field of the reference is of one of three kinds: authored (a person
// states it, directly in a file or through a command), derived (the engine
// computes it, and its rule says how) or nothing writes it yet. A field of
// none of the three reads "to be written". The tables are keyed by the section
// of the page ("entity-health") and the field's dotted name ("numbers[].name"),
// joined by a slash, or by the section alone.

// The words the page shows for the two kinds that have no rule of their own.
const (
	derivationAuthored  = "authored"
	derivationUnwritten = "nothing writes this yet"
	derivationMissing   = "to be written"
)

// kinds are the tables a field's kind is read from.
type kinds struct {
	// Rules are the derivation rules, by section/field. A rule is a current
	// fact (docs.freshness.4): it says what the engine's code computes.
	Rules map[string]string
	// AuthoredSections are the sections whose fields are authored unless Rules
	// or Unwritten says otherwise, with the schemas, under
	// internal/host/assets, that each field's name stands in.
	AuthoredSections map[string][]string
	// AuthoredFields are authored fields of other sections, or of a name those
	// schemas lack, each with the file a person states it in.
	AuthoredFields map[string]string
	// Unwritten are the fields, or whole sections, that no code sets.
	Unwritten map[string]bool
	// Meanings say what a field is that no rule describes, by section and field.
	Meanings map[string]map[string]string
}

// of is the derivation column of one field: its rule, what the page says of
// its kind, or the placeholder.
func (k kinds) of(section, field string) string {
	key := section + "/" + field
	kind := derivationMissing
	switch {
	case k.Rules[key] != "":
		return k.Rules[key]
	case k.Unwritten[section] || k.Unwritten[key]:
		kind = derivationUnwritten
	case k.AuthoredSections[section] != nil || k.AuthoredFields[key] != "":
		kind = derivationAuthored
	}
	if m := k.Meanings[section][field]; m != "" && kind != derivationMissing {
		return kind + ": " + m
	}
	return kind
}

// derivedNames are the last parts of the fields the spec says are derived
// (the field reference, under 3.1): none of them is ever authored.
func derivedNames() []string {
	return []string{"standing", "marks", "coverage", "bump", "observation", "provenance", "health"}
}

// isDerivedName says whether field's last part is one of derivedNames.
func isDerivedName(field string) bool {
	last := strings.TrimSuffix(field[strings.LastIndex(field, ".")+1:], "[]")
	return slices.Contains(derivedNames(), last)
}
