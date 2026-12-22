package release

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/ordered"
)

// A release is in one of two forms: its bundle (BundlePath), or its
// rulebook's table files, of which RulebookTable says what it is. A release
// the engine writes before v0.2.0 holds both.

// RulebookTable is the rulebook table of a release, relative to its root: one
// line that states its name, its version and the contract it is written to.
const RulebookTable = "rulebook.jsonl"

// Form is the file a release is read by, "" for one that holds neither. This
// is the one place that says which form wins when a release holds both: the
// bundle does, so a release that has one is read as it was before the tables
// were in it.
func Form(list List) string {
	for _, at := range []string{BundlePath, RulebookTable} {
		if slices.ContainsFunc(list.Files, func(e Entry) bool { return e.Path == at }) {
			return at
		}
	}
	return ""
}

// rulebookLine is what the rulebook table says of its release.
type rulebookLine struct {
	name, version string
	// contract is the version a bundle states, major.minor: the table holds
	// the major alone.
	contract string
}

// rulebookOf reads the one line of the rulebook table. Its other columns are
// the store's to judge, when the tables are loaded.
func rulebookOf(table []byte) (rulebookLine, error) {
	// a second line is refused too: the table is one JSON value
	doc, err := ordered.ParseStrict(table)
	head, ok := doc.(*ordered.Map)
	if err != nil || !ok {
		return rulebookLine{}, refuse(FileNotPlain, "%s is not one line that can be read, so no contract the release is written to is known", RulebookTable)
	}
	major, ok := head.Val("contract").(int64)
	if !ok || major < 1 {
		return rulebookLine{}, refuse(FileNotPlain, "%s states no contract", RulebookTable)
	}
	line := rulebookLine{contract: fmt.Sprintf("%d.0", major)}
	// a name or a version that is no text stays "", which a tag refuses
	if name, ok := head.Val("name").(string); ok {
		line.name = name
	}
	if version, ok := head.Val("version").(string); ok {
		line.version = version
	}
	return line, nil
}
