package plugin_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

const dig = model.Digest("sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")

func (s *session) PluginApproval(context.Context, string) (model.PluginApproval, error) {
	return s.shown, s.err
}

func (s *session) PluginApprove(_ context.Context, _ string, d model.Digest) (model.PluginApproval, error) {
	s.given = append(s.given, d)
	got := s.shown
	got.Approved, got.Recorded = s.err == nil, s.err == nil
	return got, s.err
}

func shownPlugin() model.PluginApproval {
	return model.PluginApproval{
		Name: "alpha", Version: "1.0.0", Digest: dig, GrantsDigest: dig, Tool: "alpha", ToolVersions: ">=1.0.0 <2.0.0",
		Grants: []model.PluginGrant{
			{ID: "alpha", Where: "path", Path: "bin/alpha", Versions: ">=1", VersionArgv: []string{"--version"}, WholeLine: true},
			{ID: "node", Where: "script", Manifest: "package.json", ScriptAt: "/scripts/alpha", Interpreter: "node", Versions: ">=20"},
		},
	}
}

// TestApproveWithoutApplyShowsTheGrantsAndRecordsNothing: the dry run draws
// the digest and each grant, says a grant with no script hands the plugin the
// whole command line, never calls the record, and ends on the line to type
// with the digest in it. Risk: an approval on the screen alone.
func TestApproveWithoutApplyShowsTheGrantsAndRecordsNothing(t *testing.T) {
	t.Parallel()
	s := &session{shown: shownPlugin()}
	run(t, s, "approve", "alpha")
	if len(s.given) != 0 || s.ending == nil || s.ending.Word != model.Done {
		t.Fatalf("ending %+v, recorded %v; want done and nothing recorded", s.ending, s.given)
	}
	if want := fmt.Sprintf("gragas plugin approve alpha@1.0.0 --digest %s --apply", dig); s.ending.Next != want {
		t.Errorf("next = %q, want %q", s.ending.Next, want)
	}
	screen := fmt.Sprint(s.ending.Lead)
	for _, want := range []string{string(dig), "pinned places and bin/alpha", "script /scripts/alpha in package.json, run by node", "the plugin hands it the whole command line", "the script first"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the screen lacks %q: %s", want, screen)
		}
	}
}

// TestApproveShowsAGrantsCacheVars: a grant's cache_vars are
// drawn in its block before the yes, with what they mean, and a grant with
// none draws no such row. Planted failure: the row left out. Risk: a person
// approves a cache that steps share without seeing it.
func TestApproveShowsAGrantsCacheVars(t *testing.T) {
	t.Parallel()
	a := shownPlugin()
	a.Grants[0].CacheVars = []string{"GOCACHE", "GOMODCACHE"}
	s := &session{shown: a}
	run(t, s, "approve", "alpha")
	screen := fmt.Sprint(s.ending.Lead)
	if want := "cache vars    GOCACHE GOMODCACHE (each a folder gragas keeps for this grant and project, which its later steps read)"; !strings.Contains(screen, want) {
		t.Errorf("the screen lacks %q: %s", want, screen)
	}
	if n := strings.Count(screen, "cache vars"); n != 1 {
		t.Errorf("the screen draws %d cache vars rows, want 1, for the one grant that has them: %s", n, screen)
	}
}

// TestApproveSaysThatAPluginStartsNoProgram: a plugin with no grant is said to
// start no program before the yes, and one with grants has no such row. Planted
// failure: the row left out. Risk: a person approves an empty list and can't
// tell it from one that wasn't read.
func TestApproveSaysThatAPluginStartsNoProgram(t *testing.T) {
	t.Parallel()
	const want = "none: the plugin starts no program"
	a := shownPlugin()
	a.Grants = nil
	s, granted := &session{shown: a}, &session{shown: shownPlugin()}
	run(t, s, "approve", "alpha")
	run(t, granted, "approve", "alpha")
	if screen := fmt.Sprint(s.ending.Lead); !strings.Contains(screen, want) {
		t.Errorf("the screen lacks %q: %s", want, screen)
	}
	if screen := fmt.Sprint(granted.ending.Lead); strings.Contains(screen, want) {
		t.Errorf("the screen of a plugin with grants says %q: %s", want, screen)
	}
}

// TestApproveShowsWhereAToolIsInstalled: each path whose names gragas reads for
// the tool's version is a row before the yes, and a plugin that names none has
// no such row. Planted failure: the rows left out. Risk: a person approves a
// read of the project they were not shown.
func TestApproveShowsWhereAToolIsInstalled(t *testing.T) {
	t.Parallel()
	a := shownPlugin()
	a.InstalledAt = []string{"vendor/alpha-{version}", "tools/{version}/alpha"}
	a.InstalledLink, a.VersionEndsAt = "node_modules/alpha", "_"
	s := &session{shown: a}
	run(t, s, "approve", "alpha")
	screen := fmt.Sprint(s.ending.Lead)
	for _, p := range a.InstalledAt {
		if want := "installed at " + p + " (names read, nothing run)"; !strings.Contains(screen, want) {
			t.Errorf("the screen lacks %q: %s", want, screen)
		}
	}
	none := &session{shown: shownPlugin()}
	run(t, none, "approve", "alpha")
	for _, want := range []string{"installed link node_modules/alpha (where it leads picks the match)", "version ends at _"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the screen lacks %q: %s", want, screen)
		}
	}
	if screen := fmt.Sprint(none.ending.Lead); strings.Contains(screen, "installed at") {
		t.Errorf("the screen of a plugin that names no path says where its tool is installed: %s", screen)
	}
}

// TestApproveWithApplyRecordsTheDigestGiven: --apply hands the digest given to
// the record, and a digest that is not the bundle's is refused with nothing
// recorded.
func TestApproveWithApplyRecordsTheDigestGiven(t *testing.T) {
	t.Parallel()
	s := &session{shown: shownPlugin()}
	run(t, s, "approve", "alpha", "--digest", string(dig), "--apply")
	if len(s.given) != 1 || s.given[0] != dig || s.ending.Word != model.Done || !strings.Contains(s.ending.What, "approved") {
		t.Errorf("given %v, ending %+v; want the digest recorded and done", s.given, s.ending)
	}
	r := &session{shown: shownPlugin(), err: fmt.Errorf("%w: it is x", coreapi.ErrDigestGiven)}
	run(t, r, "approve", "alpha", "--apply")
	if r.ending.Word != model.Refused {
		t.Errorf("ending = %+v, want refused for a digest not given", r.ending)
	}
}

// TestApproveEndsRefusedOrFailed: a plugin not meant, a digest not given,
// are refused; a record that cannot be read is failed.
func TestApproveEndsRefusedOrFailed(t *testing.T) {
	t.Parallel()
	for err, want := range map[error]model.Word{
		coreapi.ErrNoSuchPlugin: model.Refused, coreapi.ErrManyVersions: model.Refused,
		coreapi.ErrDigestGiven: model.Refused, errors.New("the record cannot be read"): model.Failed,
	} {
		s := &session{err: err}
		run(t, s, "approve", "alpha")
		if s.ending == nil || s.ending.Word != want {
			t.Errorf("%v: ending %+v, want %s", err, s.ending, want)
		}
	}
}

// TestApproveAlreadyApprovedSaysSoAndOffersNoLine: nothing to record.
func TestApproveAlreadyApprovedSaysSoAndOffersNoLine(t *testing.T) {
	t.Parallel()
	a := shownPlugin()
	a.Approved = true
	s := &session{shown: a}
	run(t, s, "approve", "alpha")
	if s.ending.Next != "" || !strings.Contains(s.ending.What, "already approved") {
		t.Errorf("ending = %+v, want already approved and no line", s.ending)
	}
}

// TestApproveUnderJSONIsOneDocument: the shown approval is the document.
func TestApproveUnderJSONIsOneDocument(t *testing.T) {
	t.Parallel()
	s := &session{shown: shownPlugin(), json: true}
	run(t, s, "approve", "alpha")
	if got, ok := s.doc.(model.PluginApproval); !ok || got.Digest != dig {
		t.Errorf("document = %#v, want the approval shown", s.doc)
	}
}

// TestApproveShowsEveryBuiltFile: each file the plugin may build is a row of the
// screen.
func TestApproveShowsEveryBuiltFile(t *testing.T) {
	t.Parallel()
	a := shownPlugin()
	a.Builds = []string{"a.conf", "conf/b.conf", "conf/c.conf"}
	s := &session{shown: a}
	run(t, s, "approve", "alpha")
	screen := fmt.Sprint(s.ending.Lead)
	for _, p := range a.Builds {
		if want := "builds       " + p; !strings.Contains(screen, want) {
			t.Errorf("the screen lacks %q: %s", want, screen)
		}
	}
}

// TestApproveShowsTheCILineAndTheBaseline: a row each, word for word, and
// none where the manifest gives none. Planted failure: a row left out. Risk:
// a person approves a line they never saw.
func TestApproveShowsTheCILineAndTheBaseline(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		set  func(*model.PluginApproval)
		want string
	}{
		{func(a *model.PluginApproval) { a.RunLineAll = "alpha check ." }, "CI line      alpha check . (printed, never run)"},
		{func(a *model.PluginApproval) { a.BaselineCommand = "alpha record" }, "baseline     alpha record (printed, never run)"},
		{func(a *model.PluginApproval) { a.BaselineAt, a.BaselineValue = "/issues/since", "HEAD" }, "baseline     set /issues/since to HEAD (printed, never written)"},
	} {
		a := shownPlugin()
		tc.set(&a)
		s := &session{shown: a}
		run(t, s, "approve", "alpha")
		if screen := fmt.Sprint(s.ending.Lead); !strings.Contains(screen, tc.want) {
			t.Errorf("the screen lacks %q: %s", tc.want, screen)
		}
	}
	s := &session{shown: shownPlugin()}
	run(t, s, "approve", "alpha")
	if screen := fmt.Sprint(s.ending.Lead); strings.Contains(screen, "CI line") || strings.Contains(screen, "baseline") {
		t.Errorf("a manifest with neither key draws a row: %s", screen)
	}
}
