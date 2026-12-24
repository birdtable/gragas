package coreapi_test

import (
	"context"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// unlinked is a sandbox that refuses a folder to link that is not there, as the
// host's does.
type unlinked struct{ *scriptedSandbox }

func (u unlinked) Prepare(ctx context.Context, p model.Prepare) (model.Scratch, error) {
	if _, err := u.scriptedSandbox.Prepare(ctx, p); err != nil {
		return model.Scratch{}, err
	}
	return model.Scratch{}, fmt.Errorf("refused: the folder %s to link: %w", p.Resolve.Dir, fs.ErrNotExist)
}

// TestAHoistedWorkspaceLinksTheRootsPackages: a workspace keeps its packages at
// the root alone, and a record of a config in a subfolder links them.
// Planted: the config's own folder alone.
func TestAHoistedWorkspaceLinksTheRootsPackages(t *testing.T) {
	t.Parallel()
	ask, ports, sb := hoistedRecord(t, map[string]string{"node_modules/a/i.js": ""})
	if _, ref, err := coreapi.PluginRecord(t.Context(), ports, ask); err != nil || ref != nil {
		t.Fatalf("PluginRecord: %+v, %v", ref, err)
	}
	if len(sb.prepared) != 1 || !slices.Equal(linksOf(sb.prepared[0]), []string{"node_modules=/repo/node_modules"}) {
		t.Errorf("prepared %+v, want the root's packages linked", sb.prepared)
	}
}

// TestPackagesInNoFolderAreSaidToBeNotInstalled: with none at the config's
// folder nor above it, a read and a record say the packages are not installed,
// naming the folder looked at first, and say nothing of linking.
// Planted: the sandbox's refusal passed on.
func TestPackagesInNoFolderAreSaidToBeNotInstalled(t *testing.T) {
	t.Parallel()
	said := func(t *testing.T, got string) {
		t.Helper()
		if !strings.Contains(got, "packages not installed") || !strings.Contains(got, "pkg/node_modules") || strings.Contains(got, "to link") {
			t.Errorf("said %q", got)
		}
	}
	t.Run("a read", func(t *testing.T) {
		t.Parallel()
		_, a, p, sb := closureWorld(t, map[string]string{"pkg/x.js": "{}"}, nil, "*.none", model.Sandboxed)
		rf := "node_modules"
		p.Facts.ResolveFrom = &rf
		a.Writer, a.Sandbox = nil, unlinked{sb}
		call, _, why := coreapi.PluginAuditEntries(a, nil)("ast-grep")
		if call == nil {
			t.Fatalf("no call: %q", why)
		}
		text := "{}"
		_, err := call(context.Background(), plugin.PlanRequest{Config: []plugin.Config{{Path: "pkg/x.js", Data: &plugin.Bytes{Text: &text}}}, For: plugin.ForConfig})
		said(t, fmt.Sprint(err))
	})
	t.Run("a record", func(t *testing.T) {
		t.Parallel()
		ask, ports, sb := hoistedRecord(t, nil)
		ports.Sandbox = unlinked{sb}
		_, ref, err := coreapi.PluginRecord(t.Context(), ports, ask)
		said(t, fmt.Sprint(ref, err))
	})
}

// hoistedRecord is a record of a config in pkg of a project that holds files.
func hoistedRecord(t *testing.T, files map[string]string, more ...func(*plugin.Tool)) (coreapi.PluginRecordAsk, port.Ports, *scriptedSandbox) {
	t.Helper()
	w, root := recordWorld(t, listsT, func(m *plugin.Tool) {
		m.ConfigLoadsCode, m.ResolveFrom = new(false), new("node_modules")
		for _, f := range more {
			f(m)
		}
	})
	w.SeedStep("t", plugin.Result{Kind: plugin.KindRun, Exit: new(0), Cut: new(false), Files: []plugin.File{}, Stdout: &plugin.Bytes{Text: new("")}, Stderr: &plugin.Bytes{Text: new("")}})
	seeded := map[string]string{"pkg/a.json": "{}\n"}
	maps.Copy(seeded, files)
	w.Seed("/repo", seeded)
	ports, sb := w.Ports(), &scriptedSandbox{level: model.Sandboxed}
	ports.Sandbox = sb
	return coreapi.PluginRecordAsk{Ask: changeAsk(root, "gragas plugin record author/p/1.0.0"), Dir: "/repo/author/p/1.0.0", Op: "entries", Apply: true,
		Config: []string{"pkg/a.json"}}, ports, sb
}
