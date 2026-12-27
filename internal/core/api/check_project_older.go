package coreapi

import (
	"errors"
	"path"
	"strings"

	"github.com/birdtable/gragas/internal/port"
)

// olderRelease ends the reason of a plugin that did not open on what to do,
// where the pinned release ships it and its contract is one this gragas no
// longer reads; "" for any other failure.
func olderRelease(tree port.Tree, from *pinnedRelease, failed []error) string {
	if from == nil {
		return ""
	}
	for _, err := range failed {
		old, ok := errors.AsType[interface {
			error
			OlderThanReads() string
		}](err)
		if !ok {
			continue
		}
		name, version, _ := strings.Cut(old.OlderThanReads(), " ")
		if _, err := listedFile(tree, from.held, path.Join("plugins", name, version, "plugin.json"), "it is not read"); err == nil {
			return "; release " + from.pin.version + " of the rulebook is older than this gragas can open: take a newer one with `gragas upgrade`"
		}
	}
	return ""
}
