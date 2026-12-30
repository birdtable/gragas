package kit

import "github.com/birdtable/gragas/internal/model"

// Tried are the two lines a --try-rulebook run's listing starts with, none without
// the flag: that what the pin names was not used, with the project's folder and
// the rulebook's, and what was not looked at for that reason.
func Tried(u *model.UnreleasedRulebook) []model.Block {
	return triedLines(u, "not looked at for that reason: the pin's version, the lock's digests, the installed copy and the withdrawn list")
}

// TriedQuery is Tried for query. release is the version the pin names, whose
// copy query read for the project's facts and held to the lock; "" is a pin
// that names a folder, of which no release is read.
func TriedQuery(u *model.UnreleasedRulebook, release string) []model.Block {
	if release == "" {
		return triedLines(u, "no release was read, and none was held to a lock")
	}
	return triedLines(u, "the copy of the release the lock names was read and held to the lock; the withdrawn list was not looked at")
}

func triedLines(u *model.UnreleasedRulebook, rest string) []model.Block {
	if u == nil {
		return nil
	}
	unused := "the pinned release was not used"
	if u.FolderPin {
		unused = "the folder the pin names was not used"
	}
	return []model.Block{
		model.Note{Text: unused + ": the project " + u.Project + " was read against the rulebook folder " + u.Folder},
		model.Note{Text: rest},
	}
}
