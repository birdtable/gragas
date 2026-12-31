package coreapi

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// verifyTools is what each tool the book binds is run with: its version as
// this machine finds it, the project's config files for the pin's folder, and
// the folder its plugin resolves from. A tool that cannot be run is left out
// and said in out.notReady; out.shown takes each file's path.
func verifyTools(ctx context.Context, read *projectRead, served map[string]port.Plugin, book model.Book, ask verifyAsk,
	out verifyPlanned,
) (map[string]verifyTool, []link.VerifyConfig, map[string]model.Link, error) {
	tools, links := map[string]verifyTool{}, map[string]model.Link{}
	var configs []link.VerifyConfig
	for _, name := range canon.SortedKeys(boundRules(book.Rules)) {
		if name == proof.Program {
			out.notReady[name] = verifyOwnJudging
			continue
		}
		pl, ok := served[name]
		if !ok {
			out.notReady[name] = "no plugin of the project serves it"
			continue
		}
		m := pl.Manifest()
		version, err := foundVersion(ctx, read.p, ProveAsk{Root: read.l.Root, Say: ask.Say, Command: "verify", Engine: ask.Engine, Level: model.Isolated}, name, pl)
		if errors.Is(err, port.ErrStepNotReady) || errors.Is(err, port.ErrUnavailable) {
			out.notReady[name] = err.Error()
			continue
		}
		if err != nil {
			return nil, nil, nil, err
		}
		linked, own, why, err := verifyPrepared(ctx, read, name, m, out.shown)
		if err != nil {
			return nil, nil, nil, err
		}
		if why != "" {
			out.notReady[name] = why
			continue
		}
		t := verifyTool{Version: version, Adapter: m.Version}
		if len(own) == 1 {
			t.ConfigPath = own[0].File.Path
		}
		tools[name], links[name] = t, linked
		configs = append(configs, own...)
	}
	return tools, configs, links, nil
}

// verifyPrepared is what a run of tool is given beside its pairs, the folder
// it loads from and its config files, or why the tool is not ready.
func verifyPrepared(ctx context.Context, read *projectRead, tool string, m plugin.Tool, shown map[string]string) (model.Link, []link.VerifyConfig, string, error) {
	linked, why, err := verifyLink(read.p.Tree, read.l, m)
	if err != nil || why != "" {
		return model.Link{}, nil, why, err
	}
	own, err := verifyConfigs(ctx, read, tool, shown)
	if err != nil && ctx.Err() == nil {
		return model.Link{}, nil, err.Error(), nil // the other tools go on, as explain says it of one
	}
	return linked, own, "", err
}

// verifyLink is the folder m's tool resolves from, below the pin's folder, the
// zero Link for a tool that names none, and why the tool is not ready where
// that folder holds nothing. One that is not there lists as empty.
func verifyLink(tree port.Tree, l project.Loaded, m plugin.Tool) (model.Link, string, error) {
	linked, ok := resolveLink(m, l.Root, l.Folder)
	if !ok {
		return model.Link{}, "", nil
	}
	rel := path.Join(l.Folder, linked.Path)
	entries, err := tree.List(l.Root, rel, model.Every)
	if err != nil {
		return model.Link{}, "", fmt.Errorf("list %s: %w", rel, err)
	}
	if len(entries) == 0 {
		return model.Link{}, "the folder it loads from, " + rel + ", is not there: install the project's dependencies", nil
	}
	return linked, "", nil
}

// verifyConfigs is the config files check reads for tool in the pin's folder,
// each at its path from that folder. One above the pin's folder is placed by
// its name, where the tool looks for it from there. shown takes, by the tool
// and that path, the file's path in the repository, as check names it.
func verifyConfigs(ctx context.Context, read *projectRead, tool string, shown map[string]string) ([]link.VerifyConfig, error) {
	files, err := read.configOf(ctx, tool, "")
	if err != nil {
		return nil, err
	}
	out := make([]link.VerifyConfig, 0, len(files))
	for _, f := range files {
		data, err := read.p.Tree.Read(read.l.Root, f.Path)
		if err != nil {
			return nil, fmt.Errorf("%s cannot be read: %w", f.Path, err)
		}
		rel := f.Path
		if read.l.Folder != "" {
			below, ok := strings.CutPrefix(f.Path, read.l.Folder+"/")
			if !ok {
				below = path.Base(f.Path)
			}
			rel = below
		}
		shown[tool+"\x00"+rel] = f.Path
		out = append(out, link.VerifyConfig{Tool: tool, File: model.File{Path: rel, Data: data}})
	}
	return out, nil
}

// verifyApart names, for each of tools, the packages below the pin's folder
// whose config of it is not the pin's folder's own, or cannot be told.
func verifyApart(ctx context.Context, read *projectRead, tools []string) (map[string]string, error) {
	if _, err := read.unitsFor(ctx, "", nil); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, tool := range tools {
		own, err := read.configOf(ctx, tool, "")
		if err != nil {
			return nil, err
		}
		var apart []string
		for _, dir := range read.units {
			if dir == "" {
				continue
			}
			files, err := read.configOf(ctx, tool, dir)
			if err != nil && ctx.Err() != nil {
				return nil, err
			}
			if err != nil || !slices.Equal(own, files) {
				apart = append(apart, dir)
			}
		}
		if len(apart) > 0 {
			out[tool] = strings.Join(apart, ", ")
		}
	}
	return out, nil
}
