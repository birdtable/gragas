package coreapi

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// noPlace begins each row that says the lock names no installed package.
const noPlace = "the lock names no place of the release's installed package"

// placeLost is the row for a lock that names no place where the merge base's
// named was. It is said with nothing installed too, since the base's lock alone
// shows the loss. No rule is judged otherwise by it, so it is a row and no
// finding.
func placeLost(list NameList, file, was, now string) []model.NotChecked {
	if was == "" || now != "" {
		return nil
	}
	return []model.NotChecked{{Msg: maskName(list, noPlace+", and at the merge base it named "+copyPath(was)+
		": put the package line of "+file+" back as it is at the merge base")}}
}

// placeUnnamed is the row for a lock that names no place while builds of its
// release are installed at the paths at. It names no command: only an upgrade
// to a newer release writes the place into a lock that has none.
func placeUnnamed(lock *model.LockRecord, at []string) []model.NotChecked {
	if lock.First().Package != "" || len(at) == 0 {
		return nil
	}
	return []model.NotChecked{{Msg: noPlace + ", and one is installed at " + copyPath(at[0]) +
		": the release is not read from there, and an upgrade to a newer release writes the place"}}
}

// placeSaidOnce is rows without the one on the lock's place where said has one:
// the merge base's says what to put back, so it is the one kept.
func placeSaidOnce(said, rows []model.NotChecked) []model.NotChecked {
	about := func(n model.NotChecked) bool { return strings.HasPrefix(n.Msg, noPlace) }
	if !slices.ContainsFunc(said, about) {
		return rows
	}
	return slices.DeleteFunc(slices.Clone(rows), about)
}
