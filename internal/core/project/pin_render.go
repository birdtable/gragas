package project

import "github.com/birdtable/gragas/internal/model"

// RenderPin writes p as the pin's bytes, in the order ParsePin reads: the four
// keys every pin holds, then the release, then what format 3 adds. An empty
// Format is the lowest format that holds the keys p uses: 1 for a folder of the
// repository, 2 for a release, 3 for kinds or a key. A key left out is one p
// leaves empty, so a pin parsed and rendered again is the pin.
func RenderPin(p model.Pin) []byte {
	format := p.Format
	if format == 0 {
		switch {
		case len(p.Kinds) > 0 || p.KeyFingerprint != "":
			format = 3
		case p.Version != "":
			format = 2
		default:
			format = 1
		}
	}
	return newDoc().put("rulebook", p.Rulebook).put("source", p.Source).
		put("parts", anyOf(p.Parts)).put("format", int64(format)).
		opt("version", p.Version).opt("content_hash", p.ContentHash).
		list("kinds", p.Kinds).opt("key", p.KeyFingerprint).yaml()
}
