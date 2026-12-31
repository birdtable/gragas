package model

// ArchiveRulebook is the request of gragas archive: this rulebook, archived in
// favour of the one that takes its place (S11, S28). Nothing takes an archive
// back (A9), so the command asks for this rulebook by name besides the yes.
type ArchiveRulebook struct {
	// Successor is the name of the rulebook that takes this one's place: one
	// rulebook.json pins and rulemap/<successor>.json maps to.
	Successor string
}
