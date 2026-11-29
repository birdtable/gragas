package format

import (
	"bytes"
	"strings"
)

// AttributesFile is git's attributes file in the rulebook's folder, and
// HistoryUnion the line init writes in it: git merges history.jsonl, and only
// it, with its built-in union driver, so two branches that each append
// entries merge with both sides' lines and no conflict (A38). The pattern is
// anchored to the folder, so no other file of that name below it is held so;
// the guard and check judge the merged chain.
const (
	AttributesFile = ".gitattributes"
	HistoryUnion   = "/" + HistoryFile + " merge=union"
)

// HoldsHistoryUnion reports whether an attributes file gives the rulebook's
// history file git's union merge: a line whose pattern names history.jsonl in
// this folder, anchored or not, and which sets merge=union. A later line
// that names the file again with another merge setting takes it back, as git
// reads the lines. It reads only the patterns history.jsonl and
// /history.jsonl in this one file: a later line git would also apply, such
// as `* -merge`, `*.jsonl merge=text` or the binary macro, or a line in
// .git/info/attributes, leaves it answering true while git does not merge
// by union. It changes only a notice; the guard and check judge the merge
// either way.
func HoldsHistoryUnion(attrs []byte) bool {
	held := false
	for line := range strings.SplitSeq(string(attrs), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || (fields[0] != HistoryFile && fields[0] != "/"+HistoryFile) {
			continue
		}
		for _, a := range fields[1:] {
			switch {
			case a == "merge=union":
				held = true
			case a == "merge", a == "-merge", a == "!merge", strings.HasPrefix(a, "merge="):
				held = false
			}
		}
	}
	return held
}

// WithHistoryUnion is attrs with HistoryUnion added at its end, every line it
// held kept as it was; attrs itself where it already gives the history file
// the union merge.
func WithHistoryUnion(attrs []byte) []byte {
	if HoldsHistoryUnion(attrs) {
		return attrs
	}
	out := bytes.Clone(attrs)
	if len(out) > 0 && out[len(out)-1] != '\n' {
		out = append(out, '\n')
	}
	return append(out, HistoryUnion+"\n"...)
}
