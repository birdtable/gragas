package coreapi

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// approvals is a record of approvals held in memory: the digests a machine
// approved, or the error of a record that cannot be read.
type approvals struct {
	port.Trust
	yes map[model.Digest]bool
	err error
}

func (a approvals) Approved(_ context.Context, d model.Digest) (bool, error) {
	return a.yes[d] && a.err == nil, a.err
}

// opensNone is a reader of plugins that opens none, each for one reason.
type opensNone struct {
	port.Plugins
	why error
}

func (o opensNone) Open(context.Context, string, model.PluginRef) (port.Plugin, error) {
	return nil, o.why
}

// TestAPluginNotApprovedEndsOnTheOneStepOfItsProject: in a project that pins a
// release, the refusal of one plugin names each of the lock's that is not
// approved, and the line approves them all. In a folder whose plugins are its
// own it names the one, and its line. A refusal for another reason is said as
// it is, and a record that cannot be read is no approval.
//
// Risk: a person approves a release's plugins one after another, each run ending
// on the next. Planted: the refusal of the one plugin passed on in each folder.
func TestAPluginNotApprovedEndsOnTheOneStepOfItsProject(t *testing.T) {
	t.Parallel()
	const all, one = "gragas plugin approve --from-lock", "gragas plugin approve zed@1.0.0"
	pinned := bundlesAt{is: pluginsAt{pinned: true, loaded: project.Loaded{Records: project.Records{Lock: &model.LockRecord{Plugins: []model.LockPlugin{
		{Name: "fixture", Version: "1.0.0", Digest: "f"}, {Name: "yan", Version: "2.0.0", Digest: "y"}, {Name: "zed", Version: "1.0.0", Digest: "z"},
	}}}}}}
	unread, other := errors.New("the record is not whole"), errors.New("no such file")
	for name, c := range map[string]struct {
		b     port.Bundles
		trust approvals
		why   error
		next  string
		says  string
	}{
		"none approved":              {pinned, approvals{}, port.ErrNotApproved, all, "fixture 1.0.0, yan 2.0.0, zed 1.0.0"},
		"one approved":               {pinned, approvals{yes: map[model.Digest]bool{"y": true}}, port.ErrNotApproved, all, ": fixture 1.0.0, zed 1.0.0"},
		"a record not read":          {pinned, approvals{yes: map[model.Digest]bool{"f": true, "y": true, "z": true}, err: unread}, port.ErrNotApproved, all, unread.Error()},
		"a pinned folder":            {bundlesAt{is: pluginsAt{of: "book"}}, approvals{}, port.ErrNotApproved, one, "zed"},
		"no project":                 {bundlesAt{}, approvals{}, port.ErrNotApproved, one, "zed"},
		"a reader that knows no pin": {nil, approvals{}, port.ErrNotApproved, one, "zed"},
		"another reason":             {pinned, approvals{}, other, "", other.Error()},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ref := model.PluginRef{Name: "zed", Version: "1.0.0"}
			_, err := openChosen(t.Context(), LockedPlugins{Plugins: opensNone{why: c.why}, Bundles: c.b, Trust: c.trust}, "/proj", []model.PluginRef{ref}, ref)
			next, _ := PluginNext(err)
			if err == nil || next != c.next || !strings.Contains(err.Error(), c.says) {
				t.Errorf("ends on %q, saying %v; want %q, saying %q", next, err, c.next, c.says)
			}
			if !errors.Is(err, c.why) {
				t.Errorf("%v does not match %v", err, c.why)
			}
		})
	}
}

// TestAPinThatCannotBeReadApprovesNothing: where the pin cannot be read, whose
// plugins the folder's are is not known, so the refusal stays, with that error.
//
// Risk: a plugin is taken for an approved one. Planted: the error of the pin
// answered as no refusal.
func TestAPinThatCannotBeReadApprovesNothing(t *testing.T) {
	t.Parallel()
	broken := errors.New("the pin is not whole")
	_, err := LockedPlugins{Plugins: opensNone{why: port.ErrNotApproved}, Bundles: bundlesAt{err: broken}, Trust: approvals{}}.
		Open(t.Context(), "/proj", model.PluginRef{Name: "zed", Version: "1.0.0"})
	if !errors.Is(err, port.ErrNotApproved) || !errors.Is(err, broken) {
		t.Errorf("Open = %v, want not approved, with the pin's error", err)
	}
}
