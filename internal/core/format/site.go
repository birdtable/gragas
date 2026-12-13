package format

import (
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/markdown"
	"github.com/birdtable/gragas/internal/model"
)

// Site is where an entity is written.
type Site struct {
	File string
	Line int
}

// gragasBlocks are the closed fenced blocks of a guide whose info string is
// gragas. The loader finds a guide's blocks here, so every reader agrees
// about where a block is.
func gragasBlocks(doc *markdown.Doc) []markdown.Block {
	var out []markdown.Block
	for _, b := range doc.Find(markdown.GragasInfo) {
		if b.Closed {
			out = append(out, b)
		}
	}
	return out
}

// StatementDigest is the digest the prose lint compares a statement with:
// Hex of internal/digest over the text as the rule holds it, in the prefixed
// form the history stores every digest in.
func StatementDigest(text string) model.Digest {
	return model.Digest(digest.Prefix + digest.Hex([]byte(text)))
}
