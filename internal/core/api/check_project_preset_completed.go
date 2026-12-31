package coreapi

// What a place filling says, and the preset completed with it.

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// say adds a row once. It names no tool, so it is said and ends no run: a
// project that names no place is right.
func (f *placeFill) say(msg string) {
	if !slices.ContainsFunc(f.rows, func(r model.NotChecked) bool { return r.Msg == msg }) {
		f.rows = append(f.rows, model.NotChecked{Msg: msg})
	}
}

// uncompared takes every preset of the tool out of the comparison, with why.
func (f *placeFill) uncompared(m plugin.Tool, presets map[string][]byte, unlisted map[string]string, err error) {
	why := "the release's preset of " + m.Tool + " could not be completed with the project's places, so it is not compared: " + err.Error()
	for _, name := range releaseNames(m) {
		delete(presets, name)
		unlisted[name] = why
	}
}

// completedPreset is the release's preset files as pl builds them of entries,
// as a release does: one package at the root, and no file of the project's.
func completedPreset(ctx context.Context, tree port.Tree, held release.Fetched, book model.Book, pl port.Plugin, entries []link.Entry) (map[string][]byte, error) {
	m := pl.Manifest()
	if !slices.Contains(m.Provides, plugin.OpBuild) {
		return nil, errors.New("its plugin builds nothing")
	}
	var inputs []plugin.File
	var err error
	if m.Build != nil {
		inputs, err = listedInputs(tree, held, m, "the preset of "+m.Tool+" cannot be completed")
	}
	if err != nil {
		return nil, err
	}
	req, _, err := releaseBuild(book, m.Tool, m, inputs, entries)
	if err != nil {
		return nil, err
	}
	got, err := pl.Build(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("the build failed: %w", err)
	}
	if err := judgeBuild(m, req.Packages, got); err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	for _, f := range got.Files {
		if f.Role == plugin.RoleBuilt {
			out[f.Path] = []byte(f.Text)
		}
	}
	return out, nil
}
