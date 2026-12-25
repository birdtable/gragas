package plugins

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// PresetPaths are the preset files m declares, in the manifest's order:
// preset.path, then each of preset.more. A manifest with no preset has none.
func PresetPaths(m plugin.Tool) []string {
	if m.Preset == nil {
		return nil
	}
	out := []string{m.Preset.Path}
	for _, x := range m.Preset.More {
		out = append(out, x.Path)
	}
	return out
}

// InputClash is the first input of m that is one name, on a disk that folds
// case, with a file build may answer or an input before it, or a folder of or
// under one, and that other name; ok is false where each is a file of its own.
func InputClash(m plugin.Tool) (input, other string, ok bool) {
	if m.Build == nil {
		return "", "", false
	}
	held := slices.Clone(m.Build.Names)
	for _, in := range m.Build.Inputs {
		for _, before := range held {
			if sameOrUnder(in, before) {
				return in, before, true
			}
		}
		held = append(held, in)
	}
	return "", "", false
}

// JudgePreset holds a plugin's preset answer to its manifest: the answer is
// exactly the files the manifest declares (PresetPaths), each once, each path
// alike byte for byte. A path that differs by case, by a leading ./,
// by a .. that resolves back to it, or that lands elsewhere is refused, as is
// an answer short of a file or with one more, and so is a manifest that names
// no preset. The refusal is an *plugin.AnswerError at the path, answered before
// anything is written: the host's writer stays confined to the root whatever
// it is handed, and this is the engine's own check of what the manifest
// promised.
func JudgePreset(m plugin.Tool, r plugin.PresetResponse) error {
	want := PresetPaths(m)
	if want == nil {
		return &plugin.AnswerError{Why: "the manifest names no preset, so there is no file to write"}
	}
	named := strings.Join(want, ", ")
	switch {
	case len(r.Files) == 0:
		return &plugin.AnswerError{Path: "/files", Why: "the answer holds no file, and the manifest declares " + named}
	case len(r.Files) > len(want):
		return &plugin.AnswerError{Path: fmt.Sprintf("/files/%d", len(want)), Why: fmt.Sprintf("the answer holds %d files, and the manifest declares %d: %s", len(r.Files), len(want), named)}
	}
	seen := map[string]bool{}
	for i, f := range r.Files {
		at := fmt.Sprintf("/files/%d/path", i)
		switch {
		case !slices.Contains(want, f.Path):
			return &plugin.AnswerError{Path: at, Why: fmt.Sprintf("the file is at %s, and the manifest declares %s: a path is alike byte for byte", f.Path, named)}
		case seen[f.Path]:
			return &plugin.AnswerError{Path: at, Why: fmt.Sprintf("the file %s is answered twice", f.Path)}
		}
		seen[f.Path] = true
	}
	for _, p := range want {
		if !seen[p] {
			return &plugin.AnswerError{Path: "/files", Why: fmt.Sprintf("the answer holds no file at %s, which the manifest declares", p)}
		}
	}
	return nil
}
