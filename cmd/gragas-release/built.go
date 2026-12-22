package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// artifactsName is the file goreleaser writes beside the archives naming
// everything it made, each built binary with the path it was built to.
const artifactsName = "artifacts.json"

// artifact is one entry of artifacts.json, as much of it as the unpack step
// reads.
type artifact struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	GOOS   string `json:"goos"`
	GOARCH string `json:"goarch"`
	Type   string `json:"type"`
}

// builtBinaries reads artifacts.json and answers, for each system, the path
// of the binary goreleaser built for it. A system with no binary, or with
// two, is an error naming it, and so is a path that is not inside the
// release folder: the step reads the built binary from the build's own
// folder and never from anything an archive holds.
func builtBinaries(req request) (map[system]string, error) {
	raw, err := os.ReadFile(filepath.Join(req.dist, artifactsName))
	if err != nil {
		return nil, fmt.Errorf("the build's record of what it built could not be read, so no unpacked binary can be held to the built one: %w", err)
	}
	dist, err := filepath.Abs(req.dist)
	if err != nil {
		return nil, fmt.Errorf("resolve release folder: %w", err)
	}
	return readBuilt(raw, dist, req.repo, req.systems)
}

// readBuilt reads artifacts.json's bytes: for each of systems, the absolute
// path of its one built binary, inside dist, which is absolute; paths in the
// file are from repo. It answers the paths or an error, never both.
func readBuilt(raw []byte, dist, repo string, systems []system) (map[system]string, error) {
	var all []artifact
	if err := json.Unmarshal(raw, &all); err != nil {
		return nil, fmt.Errorf("%s: %w", artifactsName, err)
	}
	want := map[system]bool{}
	for _, s := range systems {
		want[s] = true
	}
	out := map[system]string{}
	for _, a := range all {
		s := system{OS: a.GOOS, Arch: a.GOARCH}
		if a.Type != "Binary" || !want[s] {
			continue
		}
		if _, twice := out[s]; twice {
			return nil, fmt.Errorf("%s names two binaries built for %s, so the unpacked one has no one binary to be held to", artifactsName, s)
		}
		p, err := inside(dist, repo, a.Path)
		if err != nil {
			return nil, fmt.Errorf("%s: the binary built for %s: %w", artifactsName, s, err)
		}
		out[s] = p
	}
	for _, s := range systems {
		if _, ok := out[s]; !ok {
			return nil, fmt.Errorf("%s names no binary built for %s, so its archive's binary cannot be held to the built one", artifactsName, s)
		}
	}
	return out, nil
}

// inside is rel, a path goreleaser wrote relative to the project folder repo,
// as an absolute path, when it names a file inside dist; anything else is an
// error. rel is held to the rule an archive's names are, so a Windows volume
// is refused on every system.
func inside(dist, repo, rel string) (string, error) {
	if !safeName(rel) {
		return "", fmt.Errorf("the path %q is not a relative path", rel)
	}
	p, err := filepath.Abs(filepath.Join(repo, filepath.FromSlash(rel)))
	if err != nil {
		return "", fmt.Errorf("resolve built path: %w", err)
	}
	r, err := filepath.Rel(dist, p)
	if err != nil || r == "." || !filepath.IsLocal(r) {
		return "", fmt.Errorf("%s is not inside the release folder %s", rel, dist)
	}
	return p, nil
}

// heldToBuilt holds the bytes an archive's binary unpacked to against the
// binary goreleaser built at path, by digest.
func heldToBuilt(unpacked []byte, path string) error {
	built, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("the built binary %s is gone, so the unpacked one cannot be held to it", path)
	}
	if err != nil {
		return fmt.Errorf("read built binary: %w", err)
	}
	if got, want := sum(unpacked), sum(built); got != want {
		return fmt.Errorf("the binary it unpacks to is not the one built: unpacked %s, built %s (%s)", got, want, path)
	}
	return nil
}

// heldToEngine holds the bytes an archive's binary unpacked to against the
// binary the engine built for s, the one file of <os>_<arch> in
// engine, by digest: an archive carries exactly the engine's build of its
// target, and no other binary in its place. With no engine folder it holds
// nothing.
func heldToEngine(unpacked []byte, engine string, s system) error {
	if engine == "" {
		return nil
	}
	path, err := engineBinary(filepath.Join(engine, s.OS+"_"+s.Arch))
	if err != nil {
		return fmt.Errorf("the engine's binary for %s could not be found, so the unpacked one cannot be held to it: %w", s, err)
	}
	built, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("the engine's binary for %s could not be read, so the unpacked one cannot be held to it: %w", s, err)
	}
	if got, want := sum(unpacked), sum(built); got != want {
		return fmt.Errorf("the binary it unpacks to is not the engine's build of %s: unpacked %s, engine %s (%s)", s, got, want, path)
	}
	return nil
}

// heldToBuild holds an archive's unpacked binary to the one goreleaser built at
// builtPath and, with an engine folder, to the engine's build of s.
func heldToBuild(unpacked []byte, builtPath, engine string, s system) error {
	if err := heldToBuilt(unpacked, builtPath); err != nil {
		return err
	}
	return heldToEngine(unpacked, engine, s)
}

// engineBinary is the one file in dir, the engine's build of one system; the
// system names its file, so nothing here does.
func engineBinary(dir string) (string, error) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return "", fmt.Errorf("read the engine folder: %w", err)
	}
	if len(files) != 1 || !files[0].Type().IsRegular() {
		return "", fmt.Errorf("%s holds %d entries, not the one binary", dir, len(files))
	}
	return filepath.Join(dir, files[0].Name()), nil
}
