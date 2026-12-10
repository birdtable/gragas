package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/birdtable/gragas/internal/dev/say"
)

// The tests that mount a disk of their own skip in the first user namespace, so on Linux the
// shards that run them run them again, a package at a time, in a user and mount namespace that
// maps this account, not root, and keeps its capabilities. A package's rerun is its tests named
// DiskIs. Each package runs in a namespace of its own: trusttest.Bind has one entry, /mnt or /srv,
// and a Bind mount another package's process left there holds it while the namespace lasts, so
// two packages that shared one would skip in the second. The skips the rerun passes are excused in
// the shard's verdict; a rerun that fails, or a search that finds no package, is red.

// mountSearch is what finds the packages whose tests call Bind.
const mountSearch = "trusttest.Bind("

// mountPackages is the folders of found, the folders of the tests that call Bind, that the shard
// reruns: base every one but the root internal and the journeys, internal-b the root internal
// alone, and no other shard any.
func mountPackages(shard string, found []string) []string {
	var out []string
	for _, dir := range found {
		switch shard {
		case shardBase:
			if dir == "internal" || dir == "internal/journeys" {
				continue
			}
		case shardInternalB:
			if dir != "internal" {
				continue
			}
		default:
			return nil
		}
		out = append(out, dir)
	}
	return out
}

// mountDirs is the folders of the test files that call Bind, sorted, once each.
func mountDirs(grepOut string) []string {
	seen := map[string]bool{}
	var dirs []string
	for f := range strings.FieldsSeq(grepOut) {
		d := filepath.ToSlash(filepath.Dir(f))
		if !seen[d] {
			seen[d] = true
			dirs = append(dirs, d)
		}
	}
	sort.Strings(dirs)
	return dirs
}

// shardMounts reruns the Bind tests of o's shard in mount namespaces and reads their events back,
// which it also leaves under o.out. A shard that reruns none, or a system that is not Linux,
// answers no run.
func shardMounts(ctx context.Context, environ []string, o shardOptions, stderr io.Writer) (*shardRun, error) {
	if !strings.EqualFold(o.system, "linux") || (o.shard != shardBase && o.shard != shardInternalB) {
		return nil, nil
	}
	var found bytes.Buffer
	res, err := progRun{name: "git", dir: o.dir, args: []string{"grep", "-l", "-F", mountSearch, "--", "*_test.go"}, env: environ, timeout: readTimeout, stdout: &found}.do(ctx)
	if err != nil && res.Code != 1 {
		return nil, err
	}
	dirs := mountDirs(found.String())
	if len(dirs) == 0 {
		return nil, errors.New("no test file calls " + mountSearch + ", so no test runs in a mount namespace: the search is stale")
	}
	var all bytes.Buffer
	ok := true
	for _, dir := range mountPackages(o.shard, dirs) {
		(&say.Speaker{W: stderr}).Text("mount namespace: ./" + dir + "\n")
		args := []string{"--user", "--map-current-user", "--keep-caps", "--mount", "go", "test", "-json"}
		if o.short {
			args = append(args, "-short")
		}
		args = append(args, "-count=1", "-timeout", o.timeout.String(), "-run", "DiskIs", "./"+dir)
		r, err := progRun{name: "unshare", dir: o.dir, args: args, env: environ, timeout: shardRunLimit, stdout: &all, stderr: stderr}.do(ctx)
		if err != nil {
			return nil, err
		}
		if r.Code != 0 {
			ok = false
		}
	}
	if err := os.WriteFile(filepath.Join(o.out, "go-test-mounts.json"), all.Bytes(), 0o600); err != nil {
		return nil, fmt.Errorf("write go-test-mounts.json: %w", err)
	}
	return &shardRun{events: readShardEvents(bytes.NewReader(all.Bytes())), ok: ok}, nil
}

// mountRerun is how many of the skips of plain the mount namespaces' run passed, so are excused,
// and how many tests of that run failed (one when it ended with none of its own).
func mountRerun(plain []shardEvent, mounts *shardRun) (excused, failed int) {
	if mounts == nil {
		return 0, 0
	}
	passed := map[string]bool{}
	for _, e := range mounts.events {
		if e.Test != "" && e.Action == "pass" {
			passed[e.Package+" "+e.Test] = true
		}
	}
	for _, e := range plain {
		if e.Test != "" && e.Action == "skip" && passed[e.Package+" "+e.Test] {
			excused++
		}
	}
	return excused, mounts.failures(countShard(mounts.events, ""))
}
