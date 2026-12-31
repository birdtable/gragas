package proof_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// furtherCase is the rig's case with two more bad examples.
func furtherCase() proof.Case {
	one := theCase(3, "src/a.go")
	one.Pair.MoreBad = []proof.Example{
		{Name: "bad-2.go", Data: []byte("second")},
		{Name: "bad-3.go", Data: []byte("third")},
	}
	return one
}

// TestEveryFurtherBadExampleHasToBeReported: each bad example is run by
// itself, and the cell passes only when the tool reports all of them. Risk: a
// binding called proven while the tool misses one of the rule's faults.
func TestEveryFurtherBadExampleHasToBeReported(t *testing.T) {
	t.Parallel()
	const hit = "no-x src/a.go\n"
	for _, c := range []struct {
		name  string
		reads []string
		want  model.Truth
		named string
	}{
		{"all three are reported", []string{"", hit, hit, hit}, model.TruthPass, ""},
		{"the second is missed", []string{"", hit, ""}, model.TruthFail, "bad-2.go"},
		{"the third is missed", []string{"", hit, hit, ""}, model.TruthFail, "bad-3.go"},
		{"the first is missed", []string{"", ""}, model.TruthFail, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t)
			for i, out := range c.reads {
				r.say(i+1, out)
			}
			var named []string
			req := r.request(model.Isolated, furtherCase())
			req.Named = func(_ proof.Job, err error) { named = append(named, err.Error()) }
			got, err := proof.Run(context.Background(), r.w.Ports(), req)
			if err != nil || len(got) != 1 || got[0].Result != c.want {
				t.Fatalf("Run = %+v, %v, want one cell that reads %s", got, err, c.want)
			}
			if c.named == "" && len(named) > 0 || c.named != "" && (len(named) != 1 || !strings.Contains(named[0], c.named)) {
				t.Errorf("named %q, want %q", named, c.named)
			}
			r.released(t, len(c.reads))
		})
	}
}

// TestAFurtherBadExampleIsJudgedAsTheFirstIs: it is run with the option off
// where the tool reports under a code of its own, and a limit or a missing
// tool leaves the cell not run. Risk: the further examples held to less than
// the first.
func TestAFurtherBadExampleIsJudgedAsTheFirstIs(t *testing.T) {
	t.Parallel()
	const code = "TS1 src/a.go\n"
	t.Run("the option is switched off for it", func(t *testing.T) {
		t.Parallel()
		r := newRig(t)
		for i, out := range []string{"", code, "", code, ""} {
			r.say(i+1, out)
		}
		one := theCase(3, "src/a.go")
		one.Pair.MoreBad = furtherCase().Pair.MoreBad[:1]
		one.Binding.Key, one.Binding.Value = "strict", true
		var offs []string
		req := r.request(model.Isolated, one)
		req.Jobs[0].Switches = []string{"strict"}
		req.Switched = func(_ context.Context, _ proof.Job, off []string) ([]model.File, error) {
			offs = append(offs, off...)
			return nil, nil
		}
		got, err := proof.Run(context.Background(), r.w.Ports(), req)
		if err != nil || len(got) != 1 || got[0].Result != model.TruthPass || !slices.Equal(offs, []string{"strict", "strict"}) {
			t.Fatalf("Run = %+v, %v with %v off, want a pass with strict off twice", got, err, offs)
		}
		r.released(t, 5)
	})
	for _, c := range []struct {
		name   string
		spoil  func(*rig, *proof.Request)
		reason model.Reason
	}{
		{"a limit hit", func(_ *rig, req *proof.Request) {
			read, calls := req.Findings, 0
			over := limited(read, true)
			req.Findings = func(ctx context.Context, j proof.Job, sc model.Scratch, fixtures []string) (proof.Side, error) {
				if calls++; calls > 2 {
					return over(ctx, j, sc, fixtures)
				}
				return read(ctx, j, sc, fixtures)
			}
		}, model.ReasonLimitHit},
		{"output that cannot be trusted", func(r *rig, _ *proof.Request) { r.sayExit(3, 1, "") }, model.ReasonToolFailed},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t)
			r.say(1, "")
			r.say(2, "no-x src/a.go\n")
			req := r.request(model.Isolated, furtherCase())
			var failed []string
			var of []*proof.CaseError
			req.Failed = func(_ proof.Job, err error) {
				failed = append(failed, err.Error())
				if e, ok := errors.AsType[*proof.CaseError](err); ok {
					of = append(of, e)
				}
			}
			c.spoil(r, &req)
			got, err := proof.Run(context.Background(), r.w.Ports(), req)
			if err != nil || len(got) != 1 || got[0].Result != model.TruthNotRun || got[0].Reason != c.reason {
				t.Fatalf("Run = %+v, %v, want a cell not run: %s", got, err, c.reason)
			}
			if c.reason == model.ReasonToolFailed && (len(failed) != 1 || !strings.Contains(failed[0], "bad-2.go")) {
				t.Errorf("failed %q, want the file named", failed)
			}
			if c.reason == model.ReasonToolFailed && (len(of) != 1 || of[0].Rule != furtherCase().Rule || of[0].Pair != furtherCase().Pair.Number) {
				t.Errorf("the fault is told of %+v, want the rule and pair of the case", of)
			}
			r.free(t)
		})
	}
}

// TestFurtherBadFilesStandByNumberBesideOneBadFile: bad-<n>.* are read by n,
// from 2, with the extension of bad.*. Risk: an example that is skipped and
// never missed.
func TestFurtherBadFilesStandByNumberBesideOneBadFile(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		files []string
		want  []string
		why   string
	}{
		{"two more", []string{"bad-3.go", "bad-2.go"}, []string{"bad-2.go", "bad-3.go"}, ""},
		{"a gap", []string{"bad-3.go"}, nil, "without a gap"},
		{"another extension", []string{"bad-2.ts"}, nil, "needs the extension of"},
		{"number one", []string{"bad-1.go"}, nil, "is not pairs/"},
		{"a leading zero", []string{"bad-02.go"}, nil, "is not pairs/"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"pairs/a.b.1/1/good.go": "g", "pairs/a.b.1/1/bad.go": "b"}
			for _, name := range c.files {
				files["pairs/a.b.1/1/"+name] = name
			}
			got, err := proof.LoadPairs(nil, treeOf(files), fileNames(), "r", treeRules())
			if err != nil {
				t.Fatalf("LoadPairs: %v", err)
			}
			var more []string
			for _, p := range got.Pairs {
				for _, e := range p.MoreBad {
					more = append(more, e.Name)
				}
			}
			if !slices.Equal(more, c.want) {
				t.Errorf("further = %q, want %q; findings %q", more, c.want, msgs(got))
			}
			if c.why != "" && !strings.Contains(strings.Join(msgs(got), "\n"), c.why) {
				t.Errorf("findings %q, want one saying %q", msgs(got), c.why)
			}
		})
	}
}

// TestAPairTakesSixteenBadExamplesAndNoMore: each costs a run of the tool.
// Risk: a folder of examples that makes a proof run without end.
func TestAPairTakesSixteenBadExamplesAndNoMore(t *testing.T) {
	t.Parallel()
	for _, last := range []int{16, 17} {
		files := map[string]string{"pairs/a.b.1/1/good.go": "g", "pairs/a.b.1/1/bad.go": "b"}
		for n := 2; n <= last; n++ {
			files["pairs/a.b.1/1/bad-"+strconv.Itoa(n)+".go"] = "b"
		}
		got, err := proof.LoadPairs(nil, treeOf(files), fileNames(), "r", treeRules())
		if err != nil {
			t.Fatalf("LoadPairs: %v", err)
		}
		if taken := len(got.Pairs) == 1; taken != (last == proof.MostBadFiles) {
			t.Errorf("%d bad examples: taken %t, findings %q", last, taken, msgs(got))
		}
	}
}
