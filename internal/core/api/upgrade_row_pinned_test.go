package coreapi_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// movedAfterATag is a source whose tag moves once it has answered for one.
type movedAfterATag struct {
	port.Medium
	move func()
}

func (m *movedAfterATag) Tag(ctx context.Context, from, version string) (model.TagInfo, error) {
	got, err := m.Medium.Tag(ctx, from, version)
	if m.move != nil {
		move := m.move
		m.move = nil
		move()
	}
	return got, err
}

// TestAnUpgradeOfTheRowAloneKeepsTheLocksRelease: the release the lock holds is
// read to the lock's fingerprint where only the gragas row moves, and only the
// row differs afterwards. A tag that names another commit with the same tree is
// said in the plan with both commits, and the lock keeps its own; a lock that
// names none takes the tag's. Risk: a tag moved between two asks puts another
// tree into the lock under the same version, or the one trace of a moved tag
// is gone from the lock and nobody was told.
func TestAnUpgradeOfTheRowAloneKeepsTheLocksRelease(t *testing.T) {
	t.Parallel()
	var sums strings.Builder
	for _, system := range []string{"darwin_arm64", "linux_amd64", "linux_arm64", "windows_amd64"} {
		sums.WriteString(strings.Repeat("a", 64) + "  gragas_9.0.0_" + system + ".tar.gz\n")
	}
	one, two := strings.Repeat("b", 40), strings.Repeat("c", 40)
	for name, c := range map[string]struct {
		held, tag, want string // the commits: the lock's, the tag's, the next lock's
		otherTree       bool
	}{
		"the tag stays":                       {held: one, tag: one, want: one},
		"the tag moves to a commit, one tree": {held: one, tag: two, want: one},
		"the lock names no commit":            {tag: two, want: two},
		"the tag moves to another tree":       {held: one, tag: one, otherTree: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := packageMoveOf(t, func(u *upProject) {
				u.lists, u.installed = []string{"1.0.0"}, ""
				r := u.release(t, "1.0.0")
				u.files = map[string]string{upLock: lockWith(t, upLockOf("1.0.0", porttest.TreeSum(r), r), func(l *model.LockRecord) { l.Head().Commit = c.held })}
			})
			m.SeedTag(upFrom, "v1.0.0", c.tag, porttest.TagMessage("fixture-parent", "1.0.0", porttest.TreeSum(m.u.release(t, "1.0.0"))))
			m.fill(t, "1.0.0")
			was := m.lock(t)
			p := m.Ports()
			if c.otherTree {
				other := m.u.release(t, "1.0.0")
				other["package.json"] += "\n"
				p.Medium = &movedAfterATag{Medium: p.Medium, move: func() {
					m.SeedAnnotatedRelease(upFrom, "v1.0.0", "fixture-parent", other)
				}}
			}
			ch, r, err := coreapi.Upgrade(t.Context(), p, model.ChangeAsk{Command: "gragas upgrade", Applies: "gragas upgrade --apply", Who: testWho, Run: "run-1"},
				coreapi.UpgradeAsk{Start: upRepo, PinFile: pinFile, Checksums: []byte(sums.String()), Build: "v9.0.0", Project: m.u.asked(m.World)})
			if err != nil {
				t.Fatal(err)
			}
			var plan model.Plan
			if r == nil {
				out, _ := ch.Preview(t.Context())
				plan = out.Plan
				r = ch.Apply(t.Context(), "").Refusal
			}
			now := m.lock(t)
			if c.otherTree {
				if r == nil || r.Word() != model.Refused || now.First().Fingerprint != was.First().Fingerprint || now.Gragas != was.Gragas {
					t.Errorf("a moved tag ended %+v, and the lock holds %s", r, now.First().Fingerprint)
				}
				return
			}
			if r != nil || now.Gragas.Version != "9.0.0" || now.First().Commit != c.want {
				t.Fatalf("got %s, the row %+v and the commit %q, want %q", said(r), now.Gragas, now.First().Commit, c.want)
			}
			warns := slices.ContainsFunc(plan.Sections, func(s model.Section) bool {
				return s.Title == "warning" && len(s.Lines) == 1 && strings.Contains(s.Lines[0], "the lock holds it at "+c.held+" and it names "+c.tag+" now")
			})
			if moved := c.held != "" && c.held != c.tag; warns != moved {
				t.Errorf("the plan warns of a moved tag: %t, want %t, in %+v", warns, moved, plan.Sections)
			}
			now.Gragas = was.Gragas
			if c.held == "" {
				now.Head().Commit = ""
			}
			if a, b := recordText(t, was), recordText(t, now); a != b {
				t.Errorf("more than the row differs:\n%s\n%s", a, b)
			}
		})
	}
}

func recordText(t *testing.T, l model.LockRecord) string {
	t.Helper()
	data, err := json.Marshal(l)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
