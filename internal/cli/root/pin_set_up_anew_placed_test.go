package root

import (
	"maps"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// placedAnew is a project set up on a release that places a file of its
// plugin's, with the pin, the placed file the lock names in tools and the lock
// then taken away, as step 2 of project.PinAnew says. It answers the lock init
// made, the release's fingerprint, and the placed file's path and text.
func placedAnew(t *testing.T) (j *journalProcess, lock, hash, placed, text string) {
	t.Helper()
	j, hash = releasedInit(t, presetShipped(), "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base", "--apply")
	j.sc.out.ShipsBuilds(string(j.root), presetShipped())
	if code := j.run(); code != exit.Done {
		t.Fatalf("init ends %d\n%s", code, j.told())
	}
	lock, placed = j.file(agentLockPath), ".gragas/presets/"+presetNamed+"/standin.conf"
	if !j.has(placed) || !strings.Contains(lock, placed) {
		t.Fatalf("no file was placed, or the lock lists none:\n%s", lock)
	}
	text = j.file(placed)
	files := folderFiles(t, j)
	files[".git"] = "gitdir: x\n"
	delete(files, pinPath)
	delete(files, placed)
	delete(files, agentLockPath)
	j.sc.out.Seed(".", files)
	j.sc.out.Seed(filepath.FromSlash("/"), map[string]string{})
	j.sc.out.SeedRepo(j.root, porttest.Repo{Who: &model.Identity{Name: "A Person", Email: "a@example.test"}, Bases: noBaseRef()})
	return j, lock, hash, placed, text
}

// TestTheWayOutOverAReleaseThatPlacesFilesEndsInAGreenCheck: the
// init of project.PinAnew places the file anew as it was, ends in the lock the
// first setup had, and check ends done.
//
// Risk: the way out ends with a placed file gone or no lock listing it.
func TestTheWayOutOverAReleaseThatPlacesFilesEndsInAGreenCheck(t *testing.T) {
	t.Parallel()
	j, lock, hash, placed, text := placedAnew(t)
	runs(t, j, exit.Done, anewInit(hash)...)
	if got := j.file(agentLockPath); got != lock || j.file(placed) != text {
		t.Errorf("the lock is\n%s\nwant\n%s\nand the placed file %q, want %q", got, lock, j.file(placed), text)
	}
	runs(t, j, exit.Done, "check")
}

// TestTheWayOutTakesAnApprovalForItsOwnDigestAlone: where this machine
// has approved the plugin's digest, the init asks for no new approval. Where the
// approval that stands is of another digest under the same name and version, it
// ends not ready on the approval and writes nothing.
//
// Risk: an approval is taken by the plugin's name.
func TestTheWayOutTakesAnApprovalForItsOwnDigestAlone(t *testing.T) {
	t.Parallel()
	for name, same := range map[string]bool{"the same digest": true, "another digest": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j, hash := releasedInit(t, presetShipped())
			if same {
				j.sc.out.ShipsBuilds(string(j.root), presetShipped())
			} else {
				j.sc.out.SeedApproval(model.Approval{Digest: model.Digest("sha256:" + strings.Repeat("0", 64)), Ref: presetNamed + "@1.0.0"})
			}
			j.sc.out.Seed(".", map[string]string{".git": "gitdir: x\n"})
			was := folderFiles(t, j)
			if same {
				if said := runs(t, j, exit.Done, anewInit(hash)...); strings.Contains(said, "not approved") {
					t.Errorf("an approval is asked for:\n%s", said)
				}
				return
			}
			said := runs(t, j, exit.NotReady, anewInit(hash)...)
			if !strings.Contains(said, "has 1 plugin not approved on this machine") {
				t.Errorf("want the approval asked for:\n%s", said)
			}
			if now := folderFiles(t, j); !maps.Equal(now, was) {
				t.Errorf("the folder holds\n%v\nwant what it held\n%v", now, was)
			}
		})
	}
}

// TestAnEditedHarnessFileIsAskedForAfterTheWayOut: the harness's index
// was edited, and the pin and the lock went. After the init of
// project.PinAnew, init --agents names the file as one gragas did not write and
// leaves it until the yes.
//
// Risk: a person's edit is lost since the lock that listed the file is gone.
func TestAnEditedHarnessFileIsAskedForAfterTheWayOut(t *testing.T) {
	t.Parallel()
	const index, edited = ".helper/RULES.md", "a person's edit\n"
	j := withHarnessOver(t, harnessManifest, helperFiles(), nil)
	fromTheRelease(j)
	runs(t, j, exit.Done, "init", "--agents", "helper", "--apply")
	_, after, ok := strings.Cut(j.file(agentLockPath), `"fingerprint":"`)
	hash, _, closed := strings.Cut(after, `"`)
	if !ok || !closed || !j.has(index) {
		t.Fatalf("no index was written, or the lock holds no fingerprint:\n%s", j.file(agentLockPath))
	}
	files := folderFiles(t, j)
	files[index] = edited
	j.sc.out.Seed(".", files)
	takenAway(t, j)
	runs(t, j, exit.Done, anewInit(hash)...)
	said := runs(t, j, exit.Declined, "init", "--agents", "helper")
	if !strings.Contains(said, "replace "+index+", which gragas did not write") || j.file(index) != edited {
		t.Errorf("the index holds %q; want it named and left:\n%s", j.file(index), said)
	}
}
