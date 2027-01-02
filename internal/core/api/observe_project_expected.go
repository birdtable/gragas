package coreapi

import (
	"context"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// presetNames are the preset files the tool's entries are read from; as is the
// name each is read under, "" for its own.
func (r toolReader) presetNames() (names []string, as string) {
	if c := r.manifest.Config; c != nil && c.RuleFiles != nil {
		as = c.RuleFiles.As
		for _, n := range r.manifest.Place {
			if slices.Contains(c.RuleFiles.Ext, path.Ext(n)) {
				names = append(names, n)
			}
		}
	} else if n := r.placedName(); n != "" {
		names = []string{n}
	} else if s := r.manifest.Setting; s != nil && s.At != nil {
		names = []string{s.At.File}
	} else if len(r.manifest.Place) == 1 {
		names = r.manifest.Place
	} else if b := r.manifest.Build; len(r.manifest.Place) == 0 && b != nil {
		names = builtConfigs(b.Names, r.manifest.Config)
	}
	return names, as
}

// builtConfigs are the built names the tool is configured by: a build writes
// other files too. Where no built name is a config file, every one is read.
func builtConfigs(built []string, c *plugin.ToolConfig) []string {
	if c == nil {
		return built
	}
	other := func(n string) bool { return !slices.Contains(c.Files, n) }
	if own := slices.DeleteFunc(slices.Clone(built), other); len(own) > 0 {
		return own
	}
	return built
}

// expected is what the release's own preset files of the tool read back as:
// presets, by the name each is placed under. It is read by the same plugin as
// the project's config, so that a tool's defaults and spellings are the same on
// both sides, and no file of the project's is in it.
func (r toolReader) expected(ctx context.Context, target plugin.Target, presets map[string][]byte) (toolConfig, error) {
	names, as := r.presetNames()
	if len(names) == 0 {
		return toolConfig{Uncompared: "the release holds no file " + r.manifest.Tool + " is read from"}, nil
	}
	var out toolConfig
	for _, n := range names {
		data, there := presets[n]
		if why := r.unlisted[n]; why != "" && !there {
			return toolConfig{Uncompared: why}, nil
		}
		if !there {
			return toolConfig{Uncompared: "the release holds no preset " + n + " of " + r.manifest.Tool}, nil
		}
		name := as
		if name == "" {
			name = n
		}
		got, err := r.ask(ctx, target, name, data)
		if err != nil || got.Uncompared != "" {
			return got, err
		}
		out.Files, out.Entries = append(out.Files, n), append(out.Entries, got.Entries...)
	}
	return out, nil
}
