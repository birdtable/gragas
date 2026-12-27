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
		who := olderThanReads(err)
		if who == "" {
			continue
		}
		name, version, _ := strings.Cut(who, " ")
		if _, err := listedFile(tree, from.held, path.Join("plugins", name, version, "plugin.json"), "it is not read"); err == nil {
			return "; " + olderSaid(from.pin.version)
		}
	}
	return ""
}

// olderThanReads is the plugin err refuses for a contract older than this
// gragas reads, its name and version, else "".
func olderThanReads(err error) string {
	old, ok := errors.AsType[interface {
		error
		OlderThanReads() string
	}](err)
	if !ok {
		return ""
	}
	return old.OlderThanReads()
}

// olderSaid says what to do over the release at version, which this gragas is
// too new to open.
func olderSaid(version string) string {
	return "release " + version + " of the rulebook is older than this gragas can open: take a newer one with `gragas upgrade`"
}
