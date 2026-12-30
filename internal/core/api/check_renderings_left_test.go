package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// leftCase is a check of a project with an export in each of three folders,
// none of which an export could have written, against a merge base.
type leftCase struct {
	left []model.NotOurRendering
	// base is the pin at the merge base, "" for none there, and ref the base
	// ref asked for, "" for none.
	base, ref string
}

func leftExports() []string {
	return []string{"contract/fixture-two/rendering-manifest.json", "contract/fixture/rendering-manifest.json", "docs/rendering-manifest.json"}
}

func (c leftCase) checked(t *testing.T) (judged, findings, rows []string) {
	t.Helper()
	files := map[string]string{"a.go": "package p\n"}
	for _, at := range leftExports() {
		files[at] = "nope\n"
	}
	w, l := projectOf(t, []model.Rule{rule("go.errors.1", "active", "golangci-lint", "errcheck")}, files, "go")
	l.Pin.NotOurRenderings = c.left
	at := map[string]string{}
	if c.base != "" {
		at[l.PinPath] = c.base
	}
	w.SeedRepo(l.Root, porttest.Repo{Index: files,
		Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
		Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: at}}})
	w.SeedOutside("/names", "zorbquux\n")
	a := asked()
	a.BaseRef = c.ref
	a.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range ofKind(got, model.GateRenderingEdited) {
		judged = append(judged, f.File)
	}
	for _, f := range ofKind(got, model.GateRenderingLeftOut) {
		if !f.Fails() {
			t.Errorf("%+v does not end the check", f)
		}
		findings = append(findings, f.Entity)
	}
	for _, n := range got.NotChecked {
		if strings.HasPrefix(n.Msg, "whether a folder of not_our_renderings") || strings.HasPrefix(n.Msg, "the exports below the folders") {
			rows = append(rows, n.Msg)
		}
	}
	slices.Sort(judged)
	return judged, findings, rows
}

// TestCheckLeavesOutTheRenderingsThePinSaysAreNotOurs: a named folder's
// export is not judged and one row says so; every other export stays judged,
// one in a folder that only begins alike among them.
// Risk: a stale export of the project's own is passed over.
func TestCheckLeavesOutTheRenderingsThePinSaysAreNotOurs(t *testing.T) {
	t.Parallel()
	judged, findings, rows := leftCase{}.checked(t)
	if !slices.Equal(judged, leftExports()) || len(findings)+len(rows) != 0 {
		t.Errorf("with no key: judged %q, findings %q, rows %q", judged, findings, rows)
	}
	pin := `{"not_our_renderings":[{"folder":"contract/fixture"},{"folder":"gone/export"}]}`
	judged, findings, rows = leftCase{left: []model.NotOurRendering{{Folder: "contract/fixture"}, {Folder: "gone/export"}}, base: pin, ref: "origin/main"}.checked(t)
	if want := []string{leftExports()[0], leftExports()[2]}; !slices.Equal(judged, want) || len(findings) != 0 {
		t.Errorf("judged %q, findings %q; want %q and none", judged, findings, want)
	}
	const row = "the exports below the folders the pin names in not_our_renderings were not judged: contract/fixture, gone/export (holds no manifest)"
	if !slices.Equal(rows, []string{row}) {
		t.Errorf("rows %q, want %q", rows, row)
	}
}

// TestAFolderLeftOutSinceTheMergeBaseWantsAReason: a folder the base did not
// leave out, nor one above it, is a finding with no reason and is said with
// one.
// Risk: a branch hides a stale export in the change that made it stale.
func TestAFolderLeftOutSinceTheMergeBaseWantsAReason(t *testing.T) {
	t.Parallel()
	const held = `{"not_our_renderings":[{"folder":"contract"}]}`
	for claim, c := range map[string]struct {
		base, folder, reason string
		finding              bool
		says                 string
	}{
		"new with no reason":           {`{}`, "contract/fixture", "", true, "contract/fixture"},
		"new with a reason":            {`{}`, "contract/fixture", "test data", false, "new since the merge base: test data"},
		"no pin at the base":           {"", "contract/fixture", "", true, "contract/fixture"},
		"there at the base":            {`{"not_our_renderings":[{"folder":"contract/fixture"}]}`, "contract/fixture", "test data", false, "contract/fixture"},
		"below one the base left out":  {held, "contract/fixture", "", false, "contract/fixture"},
		"above one the base left out":  {`{"not_our_renderings":[{"folder":"contract/fixture"}]}`, "contract", "", true, "contract"},
		"beside one that begins alike": {`{"not_our_renderings":[{"folder":"contract/fix"}]}`, "contract/fixture", "", true, "contract/fixture"},
		"the base's pin does not read": {`[]`, "contract/fixture", "", false, "was not checked"},
		"the base's key does not read": {`{"not_our_renderings":["contract"]}`, "contract/fixture", "", false, "was not checked"},
	} {
		_, findings, rows := leftCase{left: []model.NotOurRendering{{Folder: c.folder, Reason: c.reason}}, base: c.base, ref: "origin/main"}.checked(t)
		var want []string
		if c.finding {
			want = []string{"not_our_renderings " + c.folder}
		}
		if !slices.Equal(findings, want) || !strings.Contains(strings.Join(rows, "\n"), c.says) {
			t.Errorf("%s: findings %q, rows %q; want %q and a row that says %q", claim, findings, rows, want, c.says)
		}
		if said := strings.Contains(strings.Join(rows, "\n"), "new since the merge base: "); said != (c.reason != "" && c.base == `{}`) {
			t.Errorf("%s: rows %q", claim, rows)
		}
	}
	_, _, masked := leftCase{left: []model.NotOurRendering{{Folder: "contract/fixture", Reason: "data of zorbquux"}}, base: `{}`, ref: "origin/main"}.checked(t)
	if said := strings.Join(masked, "\n"); !strings.Contains(said, "new since the merge base: data of ") || strings.Contains(said, "zorbquux") {
		t.Errorf("a reason that holds a listed name: rows %q", masked)
	}
	_, findings, rows := leftCase{left: []model.NotOurRendering{{Folder: "contract/fixture"}}}.checked(t)
	if len(findings) != 0 || !strings.Contains(strings.Join(rows, "\n"), "was not checked: no base ref is named") {
		t.Errorf("with no base ref: findings %q, rows %q", findings, rows)
	}
}
