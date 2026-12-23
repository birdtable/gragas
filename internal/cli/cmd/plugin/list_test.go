package plugin_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

func (s *session) PluginList(context.Context) (model.PluginsListing, error) { return s.list, s.err }

// TestListEndsDoneAndSaysWhichAreApproved: each row is a line of the table with
// its approval, the closing sentence counts them, and under --json the document
// is the listing itself. Risk: an unapproved bundle drawn as approved.
func TestListEndsDoneAndSaysWhichAreApproved(t *testing.T) {
	t.Parallel()
	l := model.PluginsListing{Rows: []model.PluginRow{
		{Name: "alpha", Version: "1.0.0", Tool: "alpha", Digest: "sha256:aa", Approved: true},
		{Name: "beta", Version: "2.0.0", Digest: "sha256:bb", Note: "the bundle changed since it was locked"},
	}}
	s := &session{list: l}
	run(t, s, "list")
	if s.ending == nil || s.ending.Word != model.Done || !strings.Contains(s.ending.What, "2 plugins, 1 approved") {
		t.Fatalf("ending = %+v, want done with 2 plugins, 1 approved", s.ending)
	}
	tab, ok := s.ending.Lead[0].(model.Table)
	if !ok || len(tab.Rows) != 2 || tab.Rows[0][2] != "yes" || tab.Rows[1][2] != "no" {
		t.Errorf("lead = %+v, want a table of alpha yes and beta no", s.ending.Lead)
	}
	j := &session{list: l, json: true}
	run(t, j, "list")
	if got, ok := j.doc.(model.PluginsListing); !ok || len(got.Rows) != 2 {
		t.Errorf("document = %#v, want the listing", j.doc)
	}
}

// TestListDrawsAHarnessInTheToolColumn: it has no tool, and an empty cell
// would read as a manifest unread.
func TestListDrawsAHarnessInTheToolColumn(t *testing.T) {
	t.Parallel()
	s := &session{list: model.PluginsListing{Rows: []model.PluginRow{{Name: "fixture", Version: "1.0.0", Harness: true, Digest: "sha256:aa"}}}}
	run(t, s, "list")
	if tab, ok := s.ending.Lead[0].(model.Table); !ok || tab.Rows[0][1] != "harness" {
		t.Errorf("lead = %+v, want harness in the tool column", s.ending.Lead)
	}
}

// TestListOfNoPluginsSaysSoAndAnErrorEndsFailed: none locked is done with a
// note, and a lock or approvals it cannot read end failed, never done.
func TestListOfNoPluginsSaysSoAndAnErrorEndsFailed(t *testing.T) {
	t.Parallel()
	s := &session{}
	run(t, s, "list")
	if s.ending == nil || s.ending.Word != model.Done || len(s.ending.Lead) != 1 {
		t.Fatalf("ending = %+v, want done with the one note", s.ending)
	}
	f := &session{err: errors.New("the approvals could not be read")}
	run(t, f, "list")
	if f.ending == nil || f.ending.Word != model.Failed || !strings.Contains(f.ending.What, "approvals") {
		t.Errorf("ending = %+v, want failed naming the cause", f.ending)
	}
}

func (s *session) Encoded(doc []byte) { s.raw = append(s.raw, doc...) }

// TestListOfOneFieldPrintsItAlone: the digest of one locked plugin is the whole
// answer, one line a script reads without a table, and a name the lock does not
// hold, or holds twice, is refused with nothing printed. Risk: a release script
// that takes another bundle's digest, or a sentence, for the one it asked for.
func TestListOfOneFieldPrintsItAlone(t *testing.T) {
	t.Parallel()
	l := model.PluginsListing{Rows: []model.PluginRow{
		{Name: "alpha", Version: "1.0.0", Digest: "sha256:aa"},
		{Name: "beta", Version: "1.0.0", Digest: "sha256:bb"},
		{Name: "beta", Version: "2.0.0", Digest: "sha256:cc"},
		{Name: "delta", Version: "1.0.0", Digest: "sha256:dd", Note: "the bundle changed since it was locked"},
	}}
	for _, c := range []struct {
		name, want, why string
		args            []string
		json            bool
	}{
		{name: "by name", args: []string{"alpha", "--field", "digest"}, want: "sha256:aa\n"},
		{name: "by name and version", args: []string{"beta@2.0.0", "--field", "digest"}, want: "sha256:cc\n"},
		{name: "not locked", args: []string{"gamma", "--field", "digest"}, why: "gamma is not locked here"},
		{name: "an address", args: []string{"https://someone:made-up@host.example/r", "--field", "digest"}, why: "(not shown) is not locked here"},
		{name: "not as locked", args: []string{"delta", "--field", "digest"}, why: "delta: the bundle changed since it was locked"},
		{name: "locked twice", args: []string{"beta", "--field", "digest"}, why: "beta@1.0.0, beta@2.0.0"},
		{name: "another field", args: []string{"alpha", "--field", "tool"}, why: "digest"},
		{name: "no name", args: []string{"--field", "digest"}, why: "name"},
		{name: "no field", args: []string{"alpha"}, why: "--field"},
		{name: "as json", args: []string{"alpha", "--field", "digest"}, json: true, why: "--json"},
	} {
		s := &session{list: l, json: c.json}
		run(t, s, append([]string{"list"}, c.args...)...)
		if string(s.raw) != c.want {
			t.Errorf("%s: printed %q, want %q", c.name, s.raw, c.want)
		}
		if c.why == "" {
			if s.ending != nil {
				t.Errorf("%s: ending = %+v, want the value alone", c.name, s.ending)
			}
			continue
		}
		if s.ending == nil || s.ending.Word != model.Refused || !strings.Contains(s.ending.What, c.why) {
			t.Errorf("%s: ending = %+v, want refused saying %q", c.name, s.ending, c.why)
		}
	}
}
