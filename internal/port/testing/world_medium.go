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

// Versions answers the versions of a seeded source, sorted by number, each a
// seeded tag v<version>; a tag that is no version is left out with a note, as
// the git medium notes a folder or a git tag. A source at a URL is refused,
// as the git medium refuses one: its version is named.
func (x mediumPort) Versions(_ context.Context, from string) ([]string, []string, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	if err := x.w.unreadyRemote("Medium.Versions"); err != nil {
		return nil, nil, err
	}
	if strings.HasPrefix(from, "https://") || strings.HasPrefix(from, "ssh://") {
		return nil, nil, fmt.Errorf("the versions of the git source %s are not listed: they wait for platform: a listing of a URL's tags over the transport pairs of its fetch; name the version, as gragas init --version 1.2.3 or gragas upgrade --version 1.2.3", from)
	}
	tags, ok := x.w.releases[from]
	if !ok {
		return nil, nil, x.w.unseeded("Medium.Versions", "the source %q has no seeded release; call SeedRelease or SeedFolderRelease", from)
	}
	var versions, notes []string
	for _, t := range slices.Sorted(mapKeys(tags)) {
		v := strings.TrimPrefix(t, "v")
		if model.Newest([]string{v}) == "" || v == t {
			if x.w.tagInfos[from][t].Folder {
				notes = append(notes, t+" is no version folder (a folder named major.minor.patch) and is left out")
			} else {
				notes = append(notes, "the tag "+t+" is no version tag (v and major.minor.patch) and is left out")
			}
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

// Release fetches the version as a fetch does and answers it with its
// TagInfo.
func (x mediumPort) Release(ctx context.Context, from, version string) (model.Placed, error) {
	return x.placed(ctx, "Medium.Release", from, version, remotePort(x).fetch)
}

// Held answers what Release placed while the world holds it, and
// port.ErrNotFetched when none did.
func (x mediumPort) Held(ctx context.Context, from, version string) (model.Placed, error) {
	return x.placed(ctx, "Medium.Held", from, version, remotePort(x).fetched)
}

// placed is the root get answers for the version's tag, with its TagInfo,
// once the call named a version and the source is seeded.
func (x mediumPort) placed(ctx context.Context, call, from, version string, get func(context.Context, string, string) (model.Root, error)) (model.Placed, error) {
	if version == "" {
		return model.Placed{}, errors.New(call + " is named by a source and a version")
	}
	if err := x.seeded(call, from); err != nil {
		return model.Placed{}, err
	}
	tag := "v" + version
	root, err := get(ctx, from, tag)
	if err != nil {
		return model.Placed{}, err
	}
	info, err := remotePort(x).tagInfo(ctx, from, tag)
	if err != nil {
		return model.Placed{}, err
	}
	return model.Placed{Root: root, Info: info}, nil
}

// Withdrawn answers the file withdrawn.yaml as CommitTip put it for the source.
func (x mediumPort) Withdrawn(ctx context.Context, from string) (model.TipFile, error) {
	x.w.mu.Lock()
	_, ok := x.w.tips[from]
	unready := x.w.unreadyRemote("Medium.Withdrawn")
	x.w.mu.Unlock()
	if unready != nil {
		return model.TipFile{}, unready
	}
	if !ok && from != "" {
		return model.TipFile{}, x.w.unseeded("Medium.Withdrawn", "the source %q has no default branch; call CommitTip", from)
	}
	return remotePort(x).TipFile(ctx, from, WithdrawnFile)
}

// seeded fails the test, naming call, when from has no seeded release.
func (x mediumPort) seeded(call, from string) error {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	if err := x.w.unreadyRemote(call); err != nil {
		return err
	}
	if _, ok := x.w.releases[from]; !ok && from != "" {
		return x.w.unseeded(call, "the source %q has no seeded release; call SeedRelease", from)
	}
	return nil
}
