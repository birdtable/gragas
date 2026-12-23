package format

import (
	"bytes"
	"slices"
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

// textHeld are the text files of a rulebook beside its tables that gragas
// reads or compares by their bytes, so a checkout must not write them with
// CR LF.
func textHeld() []string { return []string{"/proof/grid.json", "/LICENSE"} }

// asIsHeld are the folders of a rulebook whose files are compared by their
// bytes and may be binary, or end their lines in CR LF on purpose, so git
// must convert none of them, on the way in or out.
func asIsHeld() []string {
	return []string{"/pairs/**", "/checkers/**", "/presets/**", "/upstream/**", "/plugins/**"}
}

// WithByteHeld is attrs with a line added for each file of a rulebook read by
// its bytes, text eol=lf for a table and each other text file and -text for
// a folder of files kept as they are, every line it held kept as it was. A
// pattern that a held line gives eol=crlf gets none, and is returned in
// contrary. It reads only lines with the same pattern, anchored or not.
func WithByteHeld(attrs []byte, tables []string) (out []byte, contrary []string) {
	text := make([]string, 0, len(tables)+len(textHeld()))
	for _, t := range tables {
		text = append(text, "/"+t)
	}
	slices.Sort(text)
	text = append(text, textHeld()...)
	out = bytes.Clone(attrs)
	add := func(pattern, set string) {
		if len(out) > 0 && out[len(out)-1] != '\n' {
			out = append(out, '\n')
		}
		out = append(out, pattern+set+"\n"...)
	}
	for _, p := range text {
		switch lineEndHeld(attrs, p) {
		case "eol=lf", "-text", "binary":
		case "eol=crlf":
			contrary = append(contrary, p)
		default:
			add(p, " text eol=lf")
		}
	}
	for _, p := range asIsHeld() {
		switch lineEndHeld(attrs, p) {
		case "-text", "binary":
		case "eol=crlf":
			contrary = append(contrary, p)
		default:
			add(p, " -text")
		}
	}
	return out, contrary
}

// lineEndHeld is the last word attrs says on the line ends of pattern, "" when
// it says none.
func lineEndHeld(attrs []byte, pattern string) string {
	held := ""
	for line := range strings.SplitSeq(string(attrs), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || strings.TrimPrefix(fields[0], "/") != strings.TrimPrefix(pattern, "/") {
			continue
		}
		for _, a := range fields[1:] {
			if a == "eol=lf" || a == "eol=crlf" || a == "-text" || a == "binary" {
				held = a
			}
		}
	}
	return held
}
