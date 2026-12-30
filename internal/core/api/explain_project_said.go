package coreapi

import (
	"fmt"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// sayMasked gives seen what it quotes of the config, its reason and its
// exceptions, each masked by the names list and then escaped.
func (r *projectRead) sayMasked(seen *model.ObservedEntry, tracked audit.TrackedFiles, base, key string, entries []plugin.Entry, sources []string) {
	show := maskedShown(r.names)
	seen.Reason = show(seen.Reason)
	seen.Except = exceptLines(tracked, base, key, entries, sources, show)
}

// hereOf is where the working folder start is below the repository's root,
// "" for the root itself.
func hereOf(tree port.Tree, root model.Root, start string) (string, error) {
	if start == string(root) {
		return "", nil
	}
	rel, err := tree.Within(root, start)
	if err != nil {
		return "", fmt.Errorf("place the working folder %s in the repository %s: %w", start, root, err)
	}
	return rel, nil
}
