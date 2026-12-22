package release

import (
	"strings"
)

// TagMessage is what a release's annotated tag says of the release it names:
// the rulebook and version of its first line, and the fingerprint of its tree.
type TagMessage struct {
	// Rulebook is the rulebook's name, from "release <name> <version>".
	Rulebook string
	// Version is the release, major.minor.patch with no v.
	Version string
	// Fingerprint is the value of the "fingerprint: " line, "" when the
	// message has none. It is the tree sum as the release writer prints it,
	// t2: and 64 lowercase hex digits.
	Fingerprint string
}

// fingerprintLine is the prefix of the line that states the fingerprint.
const fingerprintLine = "fingerprint: "

// WriteTagMessage is the message of a release's tag, the one form
// ParseTagMessage reads: the line "release <rulebook name> <version>", a
// blank line, and the line "fingerprint: <value>", each ended by a newline.
// It is the one writer of that form. A name that is empty or holds white
// space, a version that is not major.minor.patch, or a fingerprint that is
// no tree sum (t2: and 64 lowercase hex digits) is refused as TagMessageBad,
// so a message it answers is one ParseTagMessage answers m for.
func WriteTagMessage(m TagMessage) (string, error) {
	if m.Rulebook == "" || len(strings.Fields(m.Rulebook)) != 1 || strings.TrimSpace(m.Rulebook) != m.Rulebook {
		return "", refuse(TagMessageBad, "the rulebook's name %q is empty or holds white space, so no tag's first line can name it", clip(m.Rulebook))
	}
	if !semverRE.MatchString(m.Version) {
		return "", refuse(TagMessageBad, "the version %q is not major.minor.patch", clip(m.Version))
	}
	if rest, ok := strings.CutPrefix(m.Fingerprint, TreeHash); !ok || !isHex64(rest) {
		return "", refuse(TagMessageBad, "the fingerprint %q is no tree sum: it is %q and 64 lowercase hex digits", clip(m.Fingerprint), TreeHash)
	}
	return "release " + m.Rulebook + " " + m.Version + "\n\n" + fingerprintLine + m.Fingerprint + "\n", nil
}

// ParseTagMessage reads the message of a release's tag: a first line
// "release <rulebook name> <version>" and a line "fingerprint: <value>", the
// value exactly as the release writer prints it. Any other line is ignored.
// A first line of another shape, a version that is not major.minor.patch, or a
// fingerprint that is no tree sum (t2: and 64 lowercase hex digits), or one
// stated twice, is refused as TagMessageBad. A message with no fingerprint line is
// not refused here: it is answered with an empty Fingerprint, and Fetch refuses
// it unless the maintainer's content hash is given.
func ParseTagMessage(msg string) (TagMessage, error) {
	lines := strings.Split(strings.ReplaceAll(msg, "\r\n", "\n"), "\n")
	first := strings.Fields(lines[0])
	if len(first) != 3 || first[0] != "release" || !semverRE.MatchString(first[2]) {
		return TagMessage{}, notStated(TagMessageBad, "the tag's first line is %q, not \"release <rulebook name> <version>\" with the version major.minor.patch", clip(lines[0]))
	}
	out := TagMessage{Rulebook: first[1], Version: first[2]}
	for _, l := range lines[1:] {
		value, ok := strings.CutPrefix(l, fingerprintLine)
		if !ok {
			continue
		}
		if out.Fingerprint != "" {
			return TagMessage{}, refuse(TagMessageBad, "the tag states its fingerprint twice")
		}
		rest, ok := strings.CutPrefix(value, TreeHash)
		if !ok || !isHex64(rest) {
			return TagMessage{}, refuse(TagMessageBad, "the tag's fingerprint is %q, which is no tree sum: it is %q and 64 lowercase hex digits", clip(value), TreeHash)
		}
		out.Fingerprint = value
	}
	return out, nil
}
