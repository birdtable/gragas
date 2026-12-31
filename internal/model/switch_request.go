package model

// SwitchRulebook is the request of gragas switch: the release of another
// rulebook the project moves to, named as a pin names one, and the hash of its
// tree. A switch is hard to take back, so the command asks for the rulebook by
// name besides the yes (S43).
type SwitchRulebook struct {
	// Rulebook is the name of the rulebook, as its releases give it.
	Rulebook string
	// Version is the release, major.minor.patch.
	Version string
	// Source is the address or the versions folder its releases are read from.
	Source string
	// ContentHash is the hash the release's tree must have, t2:<64 hex digits>.
	ContentHash string
	// Same are the pairs of --same: an old rule's id and the new one's.
	Same []PinPair
	// Publishers are those whose checks in the release the project takes.
	Publishers []string
}
