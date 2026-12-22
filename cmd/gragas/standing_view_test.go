package main

import (
	"bytes"
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/host/term"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// plantedView is a store whose rule_standing calls every rule enforced.
type plantedView struct {
	port.Store
	planted *bool
}

func (s plantedView) Load(ctx context.Context, tables []contract.Table, checks []port.TableCheck, definitions []port.Definition, files []model.StoreFile) (port.Rulebook, error) {
	definitions = slices.Clone(definitions)
	for i, d := range definitions {
		if d.Name == "rule_standing" {
			definitions[i].Query = "SELECT rule_id, status, strength, 'enforced' AS standing, is_trial, is_blocked, is_unproven FROM (" +
				strings.TrimSuffix(strings.TrimSpace(d.Query), ";") + ") AS planted"
			*s.planted = true
		}
	}
	return s.Store.Load(ctx, tables, checks, definitions, files)
}

// TestTheReleaseReadsStandingFromTheViewAlone: a release over a rulebook kept
// as tables gives its one rule, which nothing binds, no hold; with the view
// planted to call it enforced, the release and its coverage say so. Risk: a
// second judge of standing, which the planted view would not move.
func TestTheReleaseReadsStandingFromTheViewAlone(t *testing.T) {
	t.Parallel()
	cfg, dir, _, _ := tablesProject(t)
	release := func(planted *bool) model.Bundle {
		t.Helper()
		w := world(term.New(term.Options{Out: &bytes.Buffer{}}), cfg)
		host := w.Tree.(*hostfs.Tree)
		t.Cleanup(func() { _ = host.Close() })
		w.Tree = inFolder{Tree: w.Tree, dir: dir}
		store := hoststore.New(contract.TableFiles(), nil)
		t.Cleanup(func() {
			if c, ok := store.(io.Closer); ok {
				if err := c.Close(); err != nil {
					t.Error(err)
				}
			}
		})
		w.Store = store
		if planted != nil {
			w.Store = plantedView{Store: store, planted: planted}
		}
		root, err := w.Tree.Open(".")
		if err != nil {
			t.Fatal(err)
		}
		b, err := coreapi.AssembleBundle(t.Context(), w, coreapi.BundleAsk{Root: root, Engine: "0.1.0", Release: model.BundleRelease{Version: "1.0.0", Date: "2026-12-22"}, Released: true})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	plain := release(nil)
	planted := false
	moved := release(&planted)
	if !planted {
		t.Fatal("the release loaded no rule_standing to plant in")
	}
	if len(plain.Held) != 1 || plain.Held[0].Standing == model.StandingEnforced || plain.Coverage.RulesHeld() != 0 {
		t.Fatalf("plain: %v, %d held", plain.Held, plain.Coverage.RulesHeld())
	}
	if len(moved.Held) != 1 || moved.Held[0].Standing != model.StandingEnforced || moved.Coverage.RulesHeld() != 1 {
		t.Fatalf("the planted view moved nothing: %v, %d held", moved.Held, moved.Coverage.RulesHeld())
	}
}
