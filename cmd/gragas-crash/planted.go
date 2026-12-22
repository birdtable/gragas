package main

import (
	"context"
	"fmt"

	"github.com/birdtable/gragas/internal/host/assets"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// noCopy is the -copy that leaves the program its own assets, as a test build
// holds them: the placeholder and no built explorer.
const noCopy = "none"

// explorerCopy is the program's assets with the stand-in explorer built for
// version, and the program's own assets for noCopy.
func explorerCopy(version string) port.Assets {
	if version == noCopy {
		return assets.New()
	}
	return withStandinCopy(assets.New(), version)
}

// brokenHistory is a history whose git cannot say where the repository stands.
type brokenHistory struct {
	port.History
	words string
}

func (h brokenHistory) Base(context.Context, model.Root, string, string) (string, error) {
	return "", fmt.Errorf("%s: %w", h.words, port.ErrUnavailable)
}

// breaking is open, its history broken with words; open itself for no words.
func breaking(open func(string) (port.History, error), words string) func(string) (port.History, error) {
	if words == "" {
		return open
	}
	return func(dir string) (port.History, error) {
		h, err := open(dir)
		return brokenHistory{History: h, words: words}, err
	}
}
