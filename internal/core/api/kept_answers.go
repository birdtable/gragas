package coreapi

// The plugins' answers one check keeps for the next: port.Answers over
// project.Cache, and what an answer is keyed by. Only check is given one. Every
// other command asks the module.

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// keptAnswers is one check's store of plugin answers. It keeps and finds
// nothing until the check has found its project (bind).
type keptAnswers struct {
	// build is all that the toolchain wrote into the program.
	build string

	mu    sync.Mutex
	cache project.Cache
	root  model.Root
	reads *Reads
	bound bool
	wrote bool
	// before is the modules, by moduleOf, that an earlier check of the project
	// kept an answer of. It has a lock of its own, since mu is held over the
	// write of an answer.
	beforeMu sync.Mutex
	before   map[string]bool
}

// moduleDigits is how many digits of an answer's key say which module gave it,
// the rest saying what it was asked. The whole is as long as one digest, the
// name config.CachePath takes.
const moduleDigits = 16

// NewKeptAnswers is the store for a gragas of build, nil for "", a build that
// does not say what it was made from: an answer it kept could be read by another.
func NewKeptAnswers(build string) port.Answers {
	if build == "" {
		return nil
	}
	return &keptAnswers{build: build}
}

// KeepingPlugins is plugins whose opened ones answer from answers. It goes
// beneath OpenOnce, which hands out a plugin that cannot be told to.
func KeepingPlugins(plugins port.Plugins, answers port.Answers) port.Plugins {
	if plugins == nil {
		return nil
	}
	return keepingPlugins{plugins, answers}
}

type keepingPlugins struct {
	port.Plugins
	answers port.Answers
}

func (k keepingPlugins) Open(ctx context.Context, root string, ref model.PluginRef) (port.Plugin, error) {
	return k.keeping(k.Plugins.Open(ctx, root, ref))
}

func (k keepingPlugins) OpenFrom(ctx context.Context, from port.Bundles, root string, ref model.PluginRef) (port.Plugin, error) {
	return k.keeping(k.Plugins.OpenFrom(ctx, from, root, ref))
}

// keeping is an opened plugin told to answer from the store. An open that was
// refused stays refused: nothing is looked up for it.
func (k keepingPlugins) keeping(p port.Plugin, err error) (port.Plugin, error) {
	if err != nil {
		return nil, err
	}
	if kept, ok := p.(port.Keeper); ok {
		return kept.Keeping(k.answers), nil
	}
	return p, nil
}

// bind gives s the project's root and the place of the files. reads says which
// folders the check made.
func (s *keptAnswers) bind(p port.Ports, k Kept, root model.Root, reads *Reads) {
	c, ok, err := k.cache(p)
	if !ok || err != nil {
		return // kept nowhere: every module is asked
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cache, s.root, s.reads, s.bound = c, root, reads, true
	before := map[string]bool{}
	for _, key := range c.AnswerKeys(root) {
		before[key[:min(moduleDigits, len(key))]] = true
	}
	s.beforeMu.Lock()
	defer s.beforeMu.Unlock()
	s.before = before
}

// Answered is whether a check before this one kept an answer of m's module, by
// the same manifest and build (port.Answers).
func (s *keptAnswers) Answered(m plugin.Tool) bool {
	module, _, err := s.moduleOf(m)
	s.beforeMu.Lock()
	defer s.beforeMu.Unlock()
	return err == nil && s.before[module]
}

// moduleOf is the first digits of the key of every answer of m's module, and
// the manifest they are made of.
func (s *keptAnswers) moduleOf(m plugin.Tool) (string, []byte, error) {
	manifest, err := canon.Encode(m.ToCanon(), canon.Canonical)
	if err != nil {
		return "", nil, fmt.Errorf("the manifest of %s: %w", m.Name, err)
	}
	return digestOfParts(manifest, []byte(s.build))[:moduleDigits], manifest, nil
}

// digestOfParts is the digest of parts, each written after its length.
func digestOfParts(parts ...[]byte) string {
	var whole bytes.Buffer
	for _, part := range parts {
		fmt.Fprintf(&whole, "%d:", len(part))
		whole.Write(part)
	}
	return digest.Hex(whole.Bytes())
}

// trim holds the project's answers to their bounds, where this check added one.
func (s *keptAnswers) trim() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.wrote {
		return
	}
	// what cannot be trimmed now is no finding, and is tried by the next check
	// that keeps one; cache clear takes every file
	if err := s.cache.TrimAnswers(s.root, project.AnswersFiles, project.AnswersBytes); err != nil {
		s.bound = false // a store that cannot be held to its bounds takes no more
	}
}

// Kept is the answer kept of this request (port.Answers).
func (s *keptAnswers) Kept(m plugin.Tool, request []byte, scratch string) ([]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.bound {
		return nil, false
	}
	key, err := s.key(m, request, scratch)
	if err != nil {
		return nil, false
	}
	return s.cache.Answer(s.root, key)
}

// Keep keeps answer for this request, unless it names a folder of this run
// (port.Answers).
func (s *keptAnswers) Keep(m plugin.Tool, request []byte, scratch string, answer []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.bound {
		return
	}
	key, err := s.key(m, request, scratch)
	if err != nil || s.namesAFolder(answer, scratch) {
		return
	}
	if s.cache.KeepAnswer(s.root, key, answer) {
		s.wrote = true
	}
}

// key is the module's digits (moduleOf), then those of the digest of the
// manifest, the build and the request. The scratch folder is new for each read,
// so its path stands as one word.
func (s *keptAnswers) key(m plugin.Tool, request []byte, scratch string) (string, error) {
	module, manifest, err := s.moduleOf(m)
	if err != nil {
		return "", err
	}
	if scratch != "" {
		named, err := inString(scratch)
		if err != nil {
			return "", err
		}
		request = bytes.ReplaceAll(request, named, []byte("\x00scratch"))
	}
	return module + digestOfParts(manifest, []byte(s.build), request)[moduleDigits:], nil
}

// namesAFolder says answer names the scratch folder or a folder the check made,
// in whichever way its text writes the path; an answer that cannot be told is
// one that does.
func (s *keptAnswers) namesAFolder(answer []byte, scratch string) bool {
	v, err := canon.Decode(answer)
	if err != nil {
		return true
	}
	text, err := canon.Encode(v, canon.Canonical)
	if err != nil {
		return true
	}
	return slices.ContainsFunc(append(s.reads.madeFolders(), scratch), func(folder string) bool {
		if folder == "" {
			return false
		}
		named, err := inString(folder)
		return err != nil || strings.Contains(string(text), string(named))
	})
}
