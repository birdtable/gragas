package porttest

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// WithdrawnFile is the file a source lists what is withdrawn in, the one the
// fake's Withdrawn reads where CommitTip put it.
const WithdrawnFile = "withdrawn.json"

// OldWithdrawnFile is the name that file had as YAML, which no read answers.
const OldWithdrawnFile = "withdrawn.yaml"

type mediumPort struct{ w *World }

var _ port.Medium = mediumPort{}

// Versions answers the versions of a seeded source, sorted by number, each a
// seeded tag v<version>; a tag that is no version is left out with a note, as
// the git medium notes a folder or a git tag. A source at a URL is listed as
// one at a path is, as the git medium lists its host's tags.
func (x mediumPort) Versions(_ context.Context, from string) ([]string, []string, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	if err := x.w.unreadyRemote("Medium.Versions"); err != nil {
		return nil, nil, err
	}
	tags, ok := x.w.releases[from]
	if !ok {
		if err := sourceForm(from); err != nil {
			return nil, nil, err
		}
		return nil, nil, x.w.unseeded("Medium.Versions", "the source %q has no seeded release; call SeedRelease or SeedFolderRelease", from)
	}
	var versions, notes []string
	for _, t := range slices.Sorted(mapKeys(tags)) {
		v := strings.TrimPrefix(t, "v")
		if model.Newest([]string{v}) == "" || v == t {
			if x.w.tagInfos[from][t].Folder {
				notes = append(notes, strconv.Quote(t)+" is no version folder (a folder named major.minor.patch) and is left out")
			} else {
				notes = append(notes, "the tag "+strconv.Quote(t)+" is no version tag (v and major.minor.patch) and is left out")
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

// filledFolder is the folder of the world's releases cache that Fill places in.
const filledFolder = releasesFolder + "filled/"

// filledAt is the root of the copy filled for hash. A hash that is no
// fingerprint names none, as the git medium answers.
func filledAt(hash string) (model.Root, error) {
	sum, ok := strings.CutPrefix(hash, "t2:")
	if !ok || len(sum) != 64 || strings.Trim(sum, "0123456789abcdef") != "" {
		return "", errors.New(strconv.Quote(hash) + " is no release's fingerprint")
	}
	return model.Root(filledFolder + sum), nil
}

// Filled answers the root Fill placed for hash while the world holds it, and
// port.ErrNotFetched when none did, which a world nothing was filled in
// answers too.
func (x mediumPort) Filled(_ context.Context, hash string) (model.Root, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	if err := x.w.unreadyRemote("Medium.Filled"); err != nil {
		return "", err
	}
	root, err := filledAt(hash)
	if err != nil {
		return "", err
	}
	if x.w.roots[root] == nil {
		return "", fmt.Errorf("%w: no copy of a release with the fingerprint %s was filled", port.ErrNotFetched, hash)
	}
	return root, nil
}

// Fill places the files handed to put once TreeSum of them is hash. The world
// is not held while files runs, since files reads the package through it.
func (x mediumPort) Fill(ctx context.Context, hash string, files func(put func(path string, data []byte) error) error) (model.Root, error) {
	if held, err := x.Filled(ctx, hash); !errors.Is(err, port.ErrNotFetched) {
		return held, err
	}
	root, err := filledAt(hash)
	if err != nil {
		return "", err
	}
	got := map[string]string{}
	if err := files(func(at string, data []byte) error {
		if !fs.ValidPath(at) || at == "." || at == ".git" || strings.HasPrefix(at, ".git/") {
			return errors.New(strconv.Quote(at) + " is not a clean name inside a release")
		}
		got[at] = string(data)
		return nil
	}); err != nil {
		return "", err
	}
	if sum := TreeSum(got); sum != hash {
		return "", fmt.Errorf("%w: the files have the fingerprint %s, and %s was asked for", port.ErrOtherFiles, sum, hash)
	}
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	x.w.seed(string(root), got)
	x.w.unopened[root] = true
	return root, nil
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

// Tag answers what the seeded tag of the version says, whether or not a
// release was placed, and places nothing.
func (x mediumPort) Tag(_ context.Context, from, version string) (model.TagInfo, error) {
	if version == "" {
		return model.TagInfo{}, errors.New("Medium.Tag is named by a source and a version")
	}
	if err := x.seeded("Medium.Tag", from); err != nil {
		return model.TagInfo{}, err
	}
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	if err := x.w.unreadyRemote("Medium.Tag"); err != nil {
		return model.TagInfo{}, err
	}
	if _, ok := x.w.releases[from]["v"+version]; !ok {
		return model.TagInfo{}, fmt.Errorf("the source %q holds no release %s", from, version)
	}
	return x.w.tagSays(from, "v"+version), nil
}

// Withdrawn answers the file withdrawn.json as CommitTip put it for the source,
// and port.ErrOldList where the tip holds withdrawn.yaml alone.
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
	f, err := remotePort(x).TipFile(ctx, from, WithdrawnFile)
	if !errors.Is(err, fs.ErrNotExist) {
		return f, err
	}
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	if _, old := x.w.tips[from].kept.files[OldWithdrawnFile]; old {
		return model.TipFile{}, port.ErrOldList
	}
	return f, err
}

// seeded fails the test, naming call, when from has no seeded release.
func (x mediumPort) seeded(call, from string) error {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	if err := x.w.unreadyRemote(call); err != nil {
		return err
	}
	if _, ok := x.w.releases[from]; !ok && from != "" {
		if err := sourceForm(from); err != nil {
			return err
		}
		return x.w.unseeded(call, "the source %q has no seeded release; call SeedRelease", from)
	}
	return nil
}

// sourceForm is port.ErrSourceForm for a source nothing was seeded at that is
// neither an https:// or ssh:// URL with a path nor an absolute path of this
// system's or of the world's own. It quotes no source, which may hold a secret.
func sourceForm(from string) error {
	rest, secure := strings.CutPrefix(from, "https://")
	if !secure {
		rest, secure = strings.CutPrefix(from, "ssh://")
	}
	if from == "" || secure && strings.Contains(rest, "/") || !secure && absolute(from) {
		return nil
	}
	return fmt.Errorf("%w: a release is fetched from an absolute path or an https:// or ssh:// URL", port.ErrSourceForm)
}
