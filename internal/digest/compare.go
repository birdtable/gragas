package digest

// The answers of Compare.
const (
	Current = "current"
	Stale   = "stale"
	Edited  = "edited"
	Missing = "missing"
)

// Compare says how a file gragas wrote stands now. source and written are the
// digests recorded when it was written, of what it was made from and of its
// bytes; sourceNow and writtenNow are the two as they are now, writtenNow ""
// for a file that is not there. An edit is told before a changed source: a
// file that is both must not be written over in silence.
func Compare(source, written, sourceNow, writtenNow string) string {
	switch {
	case writtenNow == "":
		return Missing
	case writtenNow != written:
		return Edited
	case sourceNow != source:
		return Stale
	}
	return Current
}
