package plugin

import (
	"errors"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// shelf is an Answers of one answer at most. before names the plugins an
// earlier run kept an answer of.
type shelf struct {
	before []string
	has    []byte
	asked  []string
	kept   []string
}

func (s *shelf) Kept(_ plugin.Tool, request []byte, scratch string) ([]byte, bool) {
	s.asked = append(s.asked, string(request)+" in "+scratch)
	return s.has, s.has != nil
}

func (s *shelf) Keep(_ plugin.Tool, _ []byte, _ string, answer []byte) {
	s.kept = append(s.kept, string(answer))
}

func (s *shelf) Answered(m plugin.Tool) bool { return slices.Contains(s.before, m.Name) }

func keptRig(t *testing.T, s *shelf) (*rig, port.Plugin) {
	t.Helper()
	r := newRig(t, manifestOf(t, echo().bytes()), echo().bytes())
	p, err := r.host.Open(t.Context(), root, standinRef())
	if err != nil {
		t.Fatal(err)
	}
	k, ok := p.(port.Keeper)
	if !ok {
		t.Fatalf("Open answered %T, which keeps nothing", p)
	}
	return r, k.Keeping(s)
}

// TestAKeptAnswerIsDecodedAndCompilesNothing: each of the four operations
// takes a kept answer, hands it to the codec and compiles no module.
func TestAKeptAnswerIsDecodedAndCompilesNothing(t *testing.T) {
	t.Parallel()
	s := &shelf{has: []byte("kept")}
	r, p := keptRig(t, s)
	scratch := "/s"
	_, plan := p.Plan(t.Context(), plugin.PlanRequest{Scratch: &scratch})
	_, entries := p.Entries(t.Context(), plugin.EntriesRequest{})
	_, compare := p.Compare(t.Context(), plugin.CompareRequest{})
	_, build := p.Build(t.Context(), plugin.BuildRequest{})
	if err := errors.Join(plan, entries, compare, build); err != nil {
		t.Fatal(err)
	}
	if len(r.codec.answers) != 4 || r.host.compiles != 0 || len(s.kept) != 0 || s.asked[0] != "request of plan in /s" {
		t.Errorf("decoded %q, %d compiles, kept %q, asked %q", r.codec.answers, r.host.compiles, s.kept, s.asked)
	}
}

// TestFindingsRankReportAndCommentsAreNeverKept: each asks the module, with
// an answer kept.
func TestFindingsRankReportAndCommentsAreNeverKept(t *testing.T) {
	t.Parallel()
	s := &shelf{has: []byte("kept")}
	_, p := keptRig(t, s)
	_, findings := p.Findings(t.Context(), plugin.FindingsRequest{})
	_, rank := p.Rank(t.Context(), plugin.RankRequest{})
	_, report := p.Report(t.Context(), plugin.ReportRequest{})
	_, comments := p.Comments(t.Context(), plugin.CommentsRequest{})
	if err := errors.Join(findings, rank, report, comments); err != nil {
		t.Fatal(err)
	}
	if len(s.asked) != 0 || len(s.kept) != 0 {
		t.Errorf("asked %q, kept %q; want neither", s.asked, s.kept)
	}
}

// TestOnlyAGoodAnswerIsKept: the module's own bytes are kept when the codec
// passes them, and none when it refuses them or the answer asks past the
// manifest's needs.
func TestOnlyAGoodAnswerIsKept(t *testing.T) {
	t.Parallel()
	s := &shelf{}
	_, p := keptRig(t, s)
	if _, err := p.Entries(t.Context(), plugin.EntriesRequest{}); err != nil || len(s.kept) != 1 || s.kept[0] != "request of entries" {
		t.Fatalf("a good answer: %v, kept %q", err, s.kept)
	}
	r, p := keptRig(t, s)
	r.codec.refused = errors.New("planted")
	if _, err := p.Entries(t.Context(), plugin.EntriesRequest{}); err == nil || len(s.kept) != 1 {
		t.Errorf("a refused answer: %v, kept %q", err, s.kept)
	}
	r, p = keptRig(t, s)
	r.codec.compared = plugin.CompareResponse{Unseen: []plugin.Unread{}}
	if _, err := p.Compare(t.Context(), plugin.CompareRequest{}); err == nil || len(s.kept) != 1 {
		t.Errorf("an answer past the needs: %v, kept %q", err, s.kept)
	}
}

// TestAKeptAnswerIsNoWayPastApproval: with a good answer kept, a plugin whose
// approval is taken back, or whose module no longer fits its lock, does not
// open.
func TestAKeptAnswerIsNoWayPastApproval(t *testing.T) {
	t.Parallel()
	r, _ := keptRig(t, &shelf{has: []byte("kept")})
	r.trust.no = true
	if _, err := r.host.Open(t.Context(), root, standinRef()); !errors.Is(err, port.ErrNotApproved) {
		t.Errorf("approval taken back: %v", err)
	}
	r.trust.no = false
	if err := r.bundles.Change(root, standinRef(), echo().bytes()[1:]); err != nil {
		t.Fatal(err)
	}
	if _, err := r.host.Open(t.Context(), root, standinRef()); !errors.Is(err, port.ErrDigest) {
		t.Errorf("another module: %v", err)
	}
}
