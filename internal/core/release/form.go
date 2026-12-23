package release

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/ordered"
)

// RulebookTable is rulebook.json of a release, relative to its root: it states
// the rulebook's name, its version and the contract it is written to. A release
// holds the files the rulebook is kept in, and this one says what it is.
const RulebookTable = "rulebook.json"

// Form is the file a release is read by, "" for one that does not hold it.
func Form(list List) string {
	if slices.ContainsFunc(list.Files, func(e Entry) bool { return e.Path == RulebookTable }) {
		return RulebookTable
	}
	return ""
}

// rulebookLine is what rulebook.json says of its release.
type rulebookLine struct {
	name, version string
	// contract is the version a bundle states, major.minor: the table holds
	// the major alone.
	contract string
	// minEngine is the oldest gragas that reads the release, "" where the line
	// asks for none. Anything there but a text with a word in it is its repr,
	// which is no version.
	minEngine string
	// license is the licence of the rules, "" where the line gives no text.
	license string
}

// rulebookOf reads rulebook.json. Its other keys are the store's to judge,
// when the release is loaded.
func rulebookOf(table []byte) (rulebookLine, error) {
	doc, err := ordered.ParseStrict(table)
	head, ok := doc.(*ordered.Map)
	if err != nil || !ok {
		return rulebookLine{}, refuse(FileNotPlain, "%s is not one object that can be read, so no contract the release is written to is known", RulebookTable)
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
	if license, ok := head.Val("licence_rules").(string); ok {
		line.license = license
	}
	if asks := head.Val("min_engine"); asks != nil {
		text, isText := asks.(string)
		if !isText || text == "" {
			text = ordered.Repr(asks)
		}
		line.minEngine = text
	}
	return line, nil
}
