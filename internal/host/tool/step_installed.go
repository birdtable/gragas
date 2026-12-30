package tool

import (
	"context"

	hosttrust "github.com/birdtable/gragas/internal/host/trust"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// toolOf is the program of the manifest's tool, found and asked its version;
// for a manifest that starts no program, the version of the installed package
// the scope holds, with nothing looked for, journalled or started.
func (b *bound) toolOf(ctx context.Context) (model.Found, error) {
	m := b.scope.Manifest
	if !m.NoProgram() {
		return b.program(ctx, 0, 0, m.Tool)
	}
	if err := ctx.Err(); err != nil {
		return model.Found{}, err
	}
	return installedTool(m, b.scope.Installed)
}

// installedTool holds the installed package to m's tool_versions. A version
// that is not known, or that is no version, is not ready like one outside.
func installedTool(m plugin.Tool, in plugin.Installed) (model.Found, error) {
	fix := "install a release at a version inside " + m.ToolVersions + " with the project's package manager"
	if in.Version == "" {
		return model.Found{}, notReady("the version of the installed package that "+hosttrust.Quote(m.Tool)+" is read by is not known", fix)
	}
	at := "the installed package " + hosttrust.Quote(in.Package) + " at " + hosttrust.Quote(in.At) + " is at version " + hosttrust.Quote(in.Version)
	r, err := model.ParseRange(m.ToolVersions)
	if err != nil {
		return model.Found{}, refused("tool_versions of "+hosttrust.Quote(m.Tool)+" is no range: "+err.Error(), "give the plugin's manifest a range of versions")
	}
	inside, err := model.InRange(r, in.Version)
	if err != nil {
		return model.Found{}, notReady(at+", which cannot be held to a range", fix)
	}
	if !inside {
		return model.Found{}, notReady(at+", outside "+m.ToolVersions, fix)
	}
	return model.Found{Version: in.Version}, nil
}
