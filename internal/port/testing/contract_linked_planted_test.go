package porttest_test

import (
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/port/contracttest"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// linkedAsAny is the fake tree with ReadWithin of LinkedName reading as
// AnyName does, no link followed: an adapter that would call a package a
// package manager links into place gone. A planted adapter.
type linkedAsAny struct{ port.Tree }

func (l linkedAsAny) ReadWithin(root model.Root, p string, max int64, names port.Names) ([]byte, error) {
	if names == port.LinkedName {
		names = port.AnyName
	}
	return l.Tree.ReadWithin(root, p, max, names)
}

// linkedAnywhere is the fake tree with ReadWithin of LinkedName reading what
// a link that leads out of the root leads to: an adapter that follows a link
// by the host's own open. A planted adapter.
type linkedAnywhere struct{ port.Tree }

func (l linkedAnywhere) ReadWithin(root model.Root, p string, max int64, names port.Names) ([]byte, error) {
	data, err := l.Tree.ReadWithin(root, p, max, names)
	if names == port.LinkedName && errors.Is(err, port.ErrOutside) {
		return []byte("outside\n"), nil
	}
	return data, err
}

// TestAnAdapterWhoseLinkedNameIsWrongFailsTheLinksSuite: one plant follows no
// link under LinkedName, the other follows one out of the root. The control
// is the fake, which follows a link while it stays inside.
func TestAnAdapterWhoseLinkedNameIsWrongFailsTheLinksSuite(t *testing.T) {
	t.Parallel()
	build := func(plant func(port.Tree) port.Tree) contracttest.LinksMaker {
		return func(t *testing.T, files, links map[string]string) (port.Tree, port.Writer, string) {
			t.Helper()
			w := porttest.NewWorld(t)
			root := w.Seed("/work/tree", files)
			for p, target := range links {
				w.Link(root, p, target)
			}
			p := w.Ports()
			return plant(p.Tree), p.Writer, "/work/tree"
		}
	}
	for label, plant := range map[string]func(port.Tree) port.Tree{
		"LinkedName follows no link": func(tr port.Tree) port.Tree { return linkedAsAny{tr} },
		"LinkedName reads outside":   func(tr port.Tree) port.Tree { return linkedAnywhere{tr} },
	} {
		if passes(t, label, wants()[label], func(t *testing.T) {
			t.Helper()
			contracttest.Links(t, build(plant))
		}) {
			t.Errorf("an adapter whose %s passed the Links suite", label)
		}
	}
	if !passes(t, control, "", func(t *testing.T) {
		t.Helper()
		contracttest.Links(t, build(func(tr port.Tree) port.Tree { return tr }))
	}) {
		t.Error("the control, the fake that follows a link inside the root, failed the Links suite")
	}
}
