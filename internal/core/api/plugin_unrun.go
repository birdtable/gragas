package coreapi

import (
	"context"
	"errors"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// unrunPlugin is a call of an installed plugin whose module did not compile,
// at its first call. It is not ready. It matches what the host said, and no
// older version of the plugin answers in its place.
type unrunPlugin struct {
	// several says other versions of the plugin are installed.
	several bool
	// err is the host's own error, which names the plugin and its version.
	err error
}

func (e *unrunPlugin) Error() string {
	if e.several {
		return e.err.Error() + "; no older version of it is used in its place"
	}
	return e.err.Error()
}

// Unwrap is ErrNotReady and the host's error.
func (e *unrunPlugin) Unwrap() []error { return []error{ErrNotReady, e.err} }

// isUnrunPlugin is whether err is a plugin whose module did not compile: the
// host's error, not ready.
func isUnrunPlugin(err error) bool {
	return errors.Is(err, port.ErrNotCompiled) && errors.Is(err, ErrNotReady)
}

// firstCall is an opened plugin whose calls say a module that did not compile
// as unrunPlugin. several is that other versions of it are installed.
type firstCall struct {
	port.Plugin
	several bool
}

func (f firstCall) said(err error) error {
	if errors.Is(err, port.ErrNotCompiled) {
		return &unrunPlugin{several: f.several, err: err}
	}
	return err
}

func (f firstCall) Plan(ctx context.Context, in plugin.PlanRequest) (plugin.PlanResponse, error) {
	out, err := f.Plugin.Plan(ctx, in)
	return out, f.said(err)
}

func (f firstCall) Entries(ctx context.Context, in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
	out, err := f.Plugin.Entries(ctx, in)
	return out, f.said(err)
}

func (f firstCall) Findings(ctx context.Context, in plugin.FindingsRequest) (plugin.FindingsResponse, error) {
	out, err := f.Plugin.Findings(ctx, in)
	return out, f.said(err)
}

func (f firstCall) Rank(ctx context.Context, in plugin.RankRequest) (plugin.RankResponse, error) {
	out, err := f.Plugin.Rank(ctx, in)
	return out, f.said(err)
}

func (f firstCall) Build(ctx context.Context, in plugin.BuildRequest) (plugin.BuildResponse, error) {
	out, err := f.Plugin.Build(ctx, in)
	return out, f.said(err)
}

func (f firstCall) Compare(ctx context.Context, in plugin.CompareRequest) (plugin.CompareResponse, error) {
	out, err := f.Plugin.Compare(ctx, in)
	return out, f.said(err)
}

func (f firstCall) Report(ctx context.Context, in plugin.ReportRequest) (plugin.ReportResponse, error) {
	out, err := f.Plugin.Report(ctx, in)
	return out, f.said(err)
}

func (f firstCall) Comments(ctx context.Context, in plugin.CommentsRequest) (plugin.CommentsResponse, error) {
	out, err := f.Plugin.Comments(ctx, in)
	return out, f.said(err)
}

// atFirstCall wraps the opened plugin ref, one of refs.
func atFirstCall(p port.Plugin, refs []model.PluginRef, ref model.PluginRef) port.Plugin {
	return firstCall{Plugin: p, several: len(versionsOf(refs, ref.Name)) > 1}
}
