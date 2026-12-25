package coreapi

import (
	"context"
	"errors"
	"slices"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// maskingPlugins is plugins with each plugin's own error masked as it arrives.
// CallError escapes its words where it says them, and Mask, which reads past an
// escape, can then only hide the said error whole. Masked here, over the words
// as they are, a pattern's match alone is hidden and the rest of the error
// stays. It is plugins as it is where there is no list, or nothing to open.
func maskingPlugins(plugins port.Plugins, names *format.Names) port.Plugins {
	if plugins == nil || names == nil {
		return plugins
	}
	return maskedPlugins{plugins, names}
}

type maskedPlugins struct {
	port.Plugins
	names *format.Names
}

func (m maskedPlugins) Open(ctx context.Context, root string, ref model.PluginRef) (port.Plugin, error) {
	p, err := m.Plugins.Open(ctx, root, ref)
	if err != nil {
		return nil, err
	}
	return maskedPlugin{p, m.names}, nil
}

func (m maskedPlugins) OpenFrom(ctx context.Context, from port.Bundles, root string, ref model.PluginRef) (port.Plugin, error) {
	p, err := m.Plugins.OpenFrom(ctx, from, root, ref)
	if err != nil {
		return nil, err
	}
	return maskedPlugin{p, m.names}, nil
}

// maskedFrom is maskCall of an error judged after a call of p, by the list p
// is masked by, where it is.
// A plugin that did not come through maskingPlugins has no list, and its
// error is left as it is. check, and explain and tools in a project, open
// theirs through it; every other command does not, and that is meant.
func maskedFrom(p port.Plugin, err error) error {
	if m, ok := p.(maskedPlugin); ok {
		return maskCall(m.names, err)
	}
	return err
}

type maskedPlugin struct {
	port.Plugin
	names *format.Names
}

// maskedGrant is a masked AnswerError that still matches port.ErrGrant, as the
// refusal of a step's grant does.
type maskedGrant struct{ *plugin.AnswerError }

func (e maskedGrant) Unwrap() []error { return []error{e.AnswerError, port.ErrGrant} }

// maskCall is err with the words of a plugin's error, or of the refusal of its
// answer, masked; any other error is err as it is. The code is one of the
// wire's four and holds no words.
func maskCall(names *format.Names, err error) error {
	if answer, ok := errors.AsType[*plugin.AnswerError](err); ok {
		masked := &plugin.AnswerError{Path: names.Mask(answer.Path), Why: names.Mask(answer.Why)}
		if errors.Is(err, port.ErrGrant) {
			return maskedGrant{masked}
		}
		return masked
	}
	said, ok := errors.AsType[*plugin.CallError](err)
	if !ok {
		return err
	}
	masked := *said
	masked.Message, masked.Path = names.Mask(said.Message), names.Mask(said.Path)
	masked.Refusals = slices.Clone(said.Refusals)
	for i, r := range masked.Refusals {
		masked.Refusals[i] = plugin.Refusal{Path: names.Mask(r.Path), Message: names.Mask(r.Message)}
	}
	return &masked
}

func (m maskedPlugin) Plan(ctx context.Context, in plugin.PlanRequest) (plugin.PlanResponse, error) {
	out, err := m.Plugin.Plan(ctx, in)
	return out, maskCall(m.names, err)
}

func (m maskedPlugin) Entries(ctx context.Context, in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
	out, err := m.Plugin.Entries(ctx, in)
	return out, maskCall(m.names, err)
}

func (m maskedPlugin) Findings(ctx context.Context, in plugin.FindingsRequest) (plugin.FindingsResponse, error) {
	out, err := m.Plugin.Findings(ctx, in)
	return out, maskCall(m.names, err)
}

func (m maskedPlugin) Rank(ctx context.Context, in plugin.RankRequest) (plugin.RankResponse, error) {
	out, err := m.Plugin.Rank(ctx, in)
	return out, maskCall(m.names, err)
}

func (m maskedPlugin) Preset(ctx context.Context, in plugin.PresetRequest) (plugin.PresetResponse, error) {
	out, err := m.Plugin.Preset(ctx, in)
	return out, maskCall(m.names, err)
}

func (m maskedPlugin) Merge(ctx context.Context, in plugin.MergeRequest) (plugin.MergeResponse, error) {
	out, err := m.Plugin.Merge(ctx, in)
	return out, maskCall(m.names, err)
}

func (m maskedPlugin) Build(ctx context.Context, in plugin.BuildRequest) (plugin.BuildResponse, error) {
	out, err := m.Plugin.Build(ctx, in)
	return out, maskCall(m.names, err)
}

func (m maskedPlugin) Compare(ctx context.Context, in plugin.CompareRequest) (plugin.CompareResponse, error) {
	out, err := m.Plugin.Compare(ctx, in)
	return out, maskCall(m.names, err)
}

func (m maskedPlugin) Report(ctx context.Context, in plugin.ReportRequest) (plugin.ReportResponse, error) {
	out, err := m.Plugin.Report(ctx, in)
	return out, maskCall(m.names, err)
}

func (m maskedPlugin) Comments(ctx context.Context, in plugin.CommentsRequest) (plugin.CommentsResponse, error) {
	out, err := m.Plugin.Comments(ctx, in)
	return out, maskCall(m.names, err)
}
