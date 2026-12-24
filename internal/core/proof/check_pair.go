package proof

import (
	"fmt"
	"io/fs"
	"strconv"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// CheckPair is why LoadPairs would not load files as the pair n of the rule id,
// "" when it would. The path of a file is what follows pairs/<id>/<n>/. It
// reads no disk: a pair is judged before it is written, by the loader's own
// rules.
func CheckPair(say Say, names port.FileNames, id model.RuleID, n int, target model.TargetType, files []model.File) (string, error) {
	held := heldFiles{data: map[string][]byte{}}
	at := PairsDir + "/" + string(id) + "/" + strconv.Itoa(n) + "/"
	entries := make([]model.Entry, len(files))
	for i, f := range files {
		entries[i] = model.Entry{Path: at + f.Path, Size: int64(len(f.Data))}
		held.data[at+f.Path] = f.Data
	}
	found, out := gather(say, entries, map[model.RuleID]bool{id: true}, names)
	if len(out.Findings) > 0 {
		return out.Findings[0].Msg, nil
	}
	if found[id][n] == nil {
		return "a pair holds one good.* and one bad.*", nil
	}
	_, why, err := pairOf(held, "", id, n, found[id][n], map[int]model.TargetType{n: target})
	return why, err
}

// heldFiles is the part of a Tree pairOf reads by, over files held in memory.
type heldFiles struct {
	port.Tree
	data map[string][]byte
}

func (h heldFiles) ReadWithin(_ model.Root, p string, max int64, _ port.Names) ([]byte, error) {
	data, ok := h.data[p]
	switch {
	case !ok:
		return nil, &fs.PathError{Op: "read", Path: p, Err: fs.ErrNotExist}
	case int64(len(data)) > max:
		return nil, fmt.Errorf("read %s: it is over %d bytes", p, max)
	}
	return data, nil
}
