package porttest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// WithdrawnFile is the file a source lists what is withdrawn in, the one the
// fake's Withdrawn reads where CommitTip put it.
const WithdrawnFile = "withdrawn.yaml"

type mediumPort struct{ w *World }

var _ port.Medium = mediumPort{}

// Versions answers the versions of a seeded folder source, sorted by number,
// each a seeded tag v<version>; a tag that is no version is left out with a
// note. A source seeded as a git remote is refused, as the git medium refuses
// one: its version is named.
func (x mediumPort) Versions(_ context.Context, from string) ([]string, []string, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	if err := x.w.unreadyRemote("Medium.Versions"); err != nil {
		return nil, nil, err
	}
	tags, ok := x.w.releases[from]
	if !ok {
		return nil, nil, x.w.unseeded("Medium.Versions", "the source %q has no seeded release; call SeedRelease or SeedFolderRelease", from)
	}
	var versions, notes []string
	for _, t := range slices.Sorted(mapKeys(tags)) {
		if !x.w.tagInfos[from][t].Folder {
			return nil, nil, fmt.Errorf("the versions of the git source %s are not listed: name the version, as gragas init --version 1.2.3 or gragas upgrade --version 1.2.3", from)
		}
		v := strings.TrimPrefix(t, "v")
		if model.Newest([]string{v}) == "" || v == t {
			notes = append(notes, t+" is no version folder (a folder named major.minor.patch) and is left out")
			continue
		}
		versions = append(versions, v)
	}
	slices.SortFunc(versions, func(a, b string) int {
		if model.Newest([]string{a, b}) == a && a != b {
			return 1
		}
		if a == b {
			return 0
		}
		return -1
	})
	return versions, notes, nil
}

func mapKeys[V any](m map[string]V) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// Release fetches the version as Remote.Fetch does and answers it with its
// TagInfo.
func (x mediumPort) Release(ctx context.Context, from, version string) (model.Placed, error) {
	if version == "" {
		return model.Placed{}, errors.New("a release is named by a source and a version")
	}
	r := remotePort{x.w}
	root, err := r.Fetch(ctx, from, "v"+version)
	if err != nil {
		return model.Placed{}, err
	}
	info, err := r.TagInfo(ctx, from, "v"+version)
	if err != nil {
		return model.Placed{}, err
	}
	return model.Placed{Root: root, Info: info}, nil
}

// Held answers what Release placed while the world holds it, and
// port.ErrNotFetched when none did.
func (x mediumPort) Held(ctx context.Context, from, version string) (model.Placed, error) {
	if version == "" {
		return model.Placed{}, errors.New("a fetched release is named by a source and a version")
	}
	r := remotePort{x.w}
	root, err := r.Fetched(ctx, from, "v"+version)
	if err != nil {
		return model.Placed{}, err
	}
	info, err := r.TagInfo(ctx, from, "v"+version)
	if err != nil {
		return model.Placed{}, err
	}
	return model.Placed{Root: root, Info: info}, nil
}

// Withdrawn answers the file withdrawn.yaml as CommitTip put it for the source.
func (x mediumPort) Withdrawn(ctx context.Context, from string) (model.TipFile, error) {
	return remotePort{x.w}.TipFile(ctx, from, WithdrawnFile)
}
