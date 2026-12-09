package coreapi_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// TestCheckFindsAnEditedCopy: a preset copied into the project (S42) whose
// file sums to another digest than the lock holds for it is an edited-copy
// finding at the copy, naming both sums; one that is not there is one too; a
// copy as shipped, a lock that copies nothing and no lock at all are none. A
// copy reached through a link is not read: a row says it was not checked, and
// there is no finding. The copy's path is the lock's, under the folder that
// holds .gragas/.
//
// Risk: a project's copied preset edited by hand or deleted, and check silent
// about it, so the project runs a config the release never shipped while its
// report says nothing of it. Planted: the digest comparison taken out of
// copiedChecks gives "edited" no finding; the not-there case taken out gives
// "not there" none; the copy read at the lock's path alone, not under the
// folder, gives "under a folder" a not-there finding.
func TestCheckFindsAnEditedCopy(t *testing.T) {
	t.Parallel()
	const shipped = "rules:\n  k: on\n"
	for _, c := range []struct {
		name   string
		folder string            // "" is the harness's "."
		copied []string          // the lock's copied paths; nil is no lock
		files  map[string]string // written into the project, by its path from the root
		link   string            // a link planted at this path, leading out
		want   string            // the finding's words; "" when none
		row    string            // a not-checked row's words; "" when none
	}{
		{name: "as shipped", copied: []string{"presets/lint-a/a.yaml"}, files: map[string]string{"presets/lint-a/a.yaml": shipped}},
		{name: "edited", copied: []string{"presets/lint-a/a.yaml"}, files: map[string]string{"presets/lint-a/a.yaml": shipped + "  extra: on\n"},
			want: "the copied preset presets/lint-a/a.yaml is edited: it sums to " + digest.Prefixed([]byte(shipped+"  extra: on\n"))},
		{name: "not there", copied: []string{"presets/lint-a/a.yaml"}, want: "the copied preset presets/lint-a/a.yaml is not there"},
		{name: "a link", copied: []string{"presets/lint-a/a.yaml"}, link: "presets/lint-a/a.yaml", row: "copied preset presets/lint-a/a.yaml: not checked"},
		{name: "a lock that copies nothing", copied: []string{}},
		{name: "no lock"},
		{name: "under a folder", folder: "pkg", copied: []string{"presets/lint-a/a.yaml"}, files: map[string]string{"pkg/presets/lint-a/a.yaml": shipped}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w, l, a := releaseWorld(t, testedAt("0.1.0"), "2.5.0", "v1.0.0")
			if c.folder != "" {
				l.Folder = c.folder
			}
			if c.copied != nil {
				lock := &model.ProjectLock{Release: model.LockRelease{Rulebook: "example"}, Copied: []model.Digested{}}
				for _, p := range c.copied {
					lock.Copied = append(lock.Copied, model.Digested{Name: p, Digest: digest.Prefixed([]byte(shipped))})
				}
				l.Records.Lock = lock
			}
			for p, s := range c.files {
				if err := w.Ports().Writer.Replace(l.Root, p, []byte(s)); err != nil {
					t.Fatal(err)
				}
			}
			if c.link != "" {
				w.Link(l.Root, c.link, "../../../outside")
			}
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			f := ofKind(got, model.GateEditedCopy)
			if (c.want != "") != (len(f) == 1) || len(f) > 1 {
				t.Fatalf("findings = %+v, want one: %v", got.Findings, c.want != "")
			}
			if c.want != "" {
				want := c.copied[0]
				if c.folder != "" {
					want = c.folder + "/" + want
				}
				if f[0].File != want || !strings.Contains(f[0].Msg, c.want) || !strings.Contains(f[0].Msg, digest.Prefixed([]byte(shipped))) {
					t.Errorf("finding = %+v, want it at %s, saying %q and the lock's digest", f[0], want, c.want)
				}
			}
			rows := notCheckedWith(got, "copied preset ")
			if (c.row != "") != (len(rows) == 1) || len(rows) > 1 {
				t.Fatalf("rows = %+v, want one: %v", got.NotChecked, c.row != "")
			}
			if c.row != "" && (!strings.HasPrefix(rows[0].Msg, c.row) || rows[0].Tool != "") {
				t.Errorf("row = %+v, want it to start %q and name no tool", rows[0], c.row)
			}
		})
	}
}
