package model

// ProjectOwners is the places a project names as the owners of a binding's
// ban: .gragas/owners.json. A person writes it.
type ProjectOwners struct {
	Owners []PlacedOwner `json:"owners"`
	Format int           `json:"format"`
}

// PlacedOwner names the one file or folder a rule's binding of Key gives what
// it bans to.
type PlacedOwner struct {
	Rule string `json:"rule"`
	Key  string `json:"key"`
	At   string `json:"at"`
}
