package apply_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/model"
)

// The two histories of furtherSpec: the plan's own, and one of another project
// that the plan writes.
const (
	ownHistory = "history.jsonl"
	itsHistory = "state/history.jsonl"
)

// furtherSpec is a plan that edits a file and records its yes in two
// histories, the further one by further, or as recordAt has it where it is nil.
func furtherSpec(f *fixture, further apply.FurtherFunc) apply.Spec {
	tp := f.plan(edit{path: "rules/a.yaml", data: "status: retired\n"})
	tp.yes = true
	s := tp.spec()
	s.Further = further
	if further == nil {
		s.Further = func(y model.Yes) ([]model.Target, error) { return []model.Target{recordAt(tp, itsHistory, y)}, nil }
	}
	return s
}

// recordAt is a record of y, one line, added to the history at p.
func recordAt(tp testPlan, p string, y model.Yes) model.Target {
	return model.Target{Path: p, Before: tp.digest(p), Data: []byte(historyLines(1, y)[0]), Append: true}
}

// TestAYesIsRecordedInEachHistoryThePlanWrites: one yes, a line in each of two
// histories, both naming the digest of the one plan, the plan's own written
// last.
func TestAYesIsRecordedInEachHistoryThePlanWrites(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	o := f.run(furtherSpec(f, nil))
	wantDone(t, o)
	if want := []string{"rules/a.yaml", itsHistory, ownHistory}; !slices.Equal(o.Changes, want) {
		t.Errorf("wrote %v, want %v", o.Changes, want)
	}
	for _, p := range []string{ownHistory, itsHistory} {
		if got := f.content(p); !strings.Contains(got, string(o.Plan.Digest)) {
			t.Errorf("%s = %q, which does not name the plan %s", p, got, o.Plan.Digest)
		}
	}
}

// TestAFurtherRecordIsHeldToWhatARecordIs: a further record outside the
// command's files, at a path another file of the plan has, that moves between
// the two calls, whose written line is no record, or that cannot be made ends
// the run with nothing written.
func TestAFurtherRecordIsHeldToWhatARecordIs(t *testing.T) {
	t.Parallel()
	one := func(p string) func(testPlan, model.Yes) ([]model.Target, error) {
		return func(tp testPlan, y model.Yes) ([]model.Target, error) { return []model.Target{recordAt(tp, p, y)}, nil }
	}
	for name, c := range map[string]struct {
		further func(testPlan, model.Yes) ([]model.Target, error)
		word    model.Word
		says    string
	}{
		"outside the files": {one("elsewhere/history.jsonl"), model.Refused, "outside the files"},
		"no safe path":      {one("state/../rules/a.yaml"), model.Refused, "clean, relative"},
		"written twice":     {one(ownHistory), model.Refused, "written twice"},
		"moved between the calls": {func(tp testPlan, y model.Yes) ([]model.Target, error) {
			if y.Plan != "" {
				return one("state/other.jsonl")(tp, y)
			}
			return one(itsHistory)(tp, y)
		}, model.Failed, "moved the record"},
		"gone on the second call": {func(tp testPlan, y model.Yes) ([]model.Target, error) {
			if y.Plan != "" {
				return nil, nil
			}
			return one(itsHistory)(tp, y)
		}, model.Failed, "moved the record"},
		"forged on the second call": {func(tp testPlan, y model.Yes) ([]model.Target, error) {
			t := recordAt(tp, itsHistory, y)
			if y.Plan != "" {
				t.Data = append(t.Data, "\nan entry nobody made"...)
			}
			return []model.Target{t}, nil
		}, model.Refused, itsHistory},
		"not made": {func(testPlan, model.Yes) ([]model.Target, error) { return nil, errBoom }, model.Failed, "further record"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			tp := f.plan()
			before := f.snapshot(append(fixturePaths(), itsHistory)...)
			o := f.run(furtherSpec(f, func(y model.Yes) ([]model.Target, error) { return c.further(tp, y) }))
			said := ""
			if o.Refusal != nil {
				said = o.Refusal.Observed()
			}
			if o.Cause != nil {
				said += o.Cause.Error()
			}
			if o.Word != c.word || !strings.Contains(said, c.says) {
				t.Errorf("ended %q saying %q, want %q saying %q", o.Word, said, c.word, c.says)
			}
			if after := f.snapshot(append(fixturePaths(), itsHistory)...); !maps.Equal(after, before) {
				t.Errorf("the tree changed:\n%q\nwant\n%q", after, before)
			}
		})
	}
}

// TestALineAfterAFurtherRecordFailsTheGoal: once every file is written, a
// further record is read again as the plan's own is.
func TestALineAfterAFurtherRecordFailsTheGoal(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	done := false
	f.p.Tree = diverging{Tree: f.p.Tree, armed: &done, also: func() {
		f.change(itsHistory, f.content(itsHistory)+`{"n":"after"}`+"\n")
	}}
	o := f.run(furtherSpec(f, nil))
	if o.Word != model.Failed || o.Failure == nil || o.Failure.Kind() != apply.FailGoal || o.Cause == nil || !strings.Contains(o.Cause.Error(), itsHistory) {
		t.Errorf("ended %q %+v, cause %v, want failed, kind goal, naming %s", o.Word, o.Failure, o.Cause, itsHistory)
	}
}

// TestThePlanDigestCoversWhereAFurtherRecordGoes: its path, its mode and what
// it replaces move the digest, as its being there does, and its bytes, which
// hold the digest, do not.
func TestThePlanDigestCoversWhereAFurtherRecordGoes(t *testing.T) {
	t.Parallel()
	digest := func(edit func(*model.Target)) model.Digest {
		p := basePlan()
		if edit != nil {
			p.Further = []model.Target{{Path: itsHistory, Data: []byte(`{"plan":"later"}`), Append: true}}
			edit(&p.Further[0])
		}
		d, err := apply.Digest(p)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	base := digest(func(*model.Target) {})
	for name, got := range map[string]model.Digest{
		"none":   digest(nil),
		"path":   digest(func(r *model.Target) { r.Path = "state/other.jsonl" }),
		"before": digest(func(r *model.Target) { r.Before = "sha256:x" }),
		"mode":   digest(func(r *model.Target) { r.Append = false }),
	} {
		if got == base {
			t.Errorf("%s: the digest stays %s", name, base)
		}
	}
	if got := digest(func(r *model.Target) { r.Data = []byte("another line") }); got != base {
		t.Errorf("its bytes move the digest to %s", got)
	}
}
