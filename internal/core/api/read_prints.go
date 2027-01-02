package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// keptPrints holds the prints of the config reads of one judgement of a
// project, so that a print asked for a read already made starts no tool. A
// judgement fetches nothing and writes nothing into the project before its
// reads are done, and what is kept ends with it: a command that writes or
// fetches between its reads holds no keptPrints.
type keptPrints struct {
	mu    sync.Mutex
	reads map[canon.Digest]*keptRead
}

// keptRead is one read by its key. taking holds back a second print of the
// same read while the first is made; the rest is under keptPrints.mu.
type keptRead struct {
	taking sync.Mutex
	made   *madeRead
}

// madeRead is what one read printed and what it read: its read steps in order,
// and the files they copied into its scratch folder.
type madeRead struct {
	ran    []plugin.Result
	reads  []readAnswer
	copied []copiedFile
}

// readAnswer is one read step and the digest of what it answered.
type readAnswer struct {
	round, step int
	asked       plugin.Step
	got         canon.Digest
}

type copiedFile struct {
	path string
	data canon.Digest
}

// judging is a for one judgement of a project, whose reads are kept.
func (a AuditPlugins) judging() AuditPlugins {
	a.prints = &keptPrints{reads: map[canon.Digest]*keptRead{}}
	return a
}

func (k *keptPrints) at(key canon.Digest) *keptRead {
	k.mu.Lock()
	defer k.mu.Unlock()
	r := k.reads[key]
	if r == nil {
		r = &keptRead{}
		k.reads[key] = r
	}
	return r
}

func (k *keptPrints) madeOf(r *keptRead) *madeRead {
	k.mu.Lock()
	defer k.mu.Unlock()
	return r.made
}

func (k *keptPrints) keep(r *keptRead, made *madeRead) {
	k.mu.Lock()
	defer k.mu.Unlock()
	r.made = made
}

// readKey is all that a read is made of, before any step of it.
type readKey struct {
	manifest plugin.Tool
	tool     model.Found
	// request is the first plan's, with no scratch folder: its path is the
	// one part of it that no two reads share.
	request            plugin.PlanRequest
	files              []model.File
	placed             []string
	level              model.Level
	floor              plugin.Level
	root, asked        model.Root
	name, dir          string
	project            bool
	linked             depLinks
	linkedIn, linkedUp []string
}

// digest is the key's, false where a part of it has no canon form.
func (k readKey) digest() (canon.Digest, bool) {
	files := canon.Array{}
	for _, f := range k.files {
		files = append(files, canon.Array{canon.String(f.Path), canon.String(string(f.Data))})
	}
	strs := func(s []string) canon.Array {
		out := canon.Array{}
		for _, one := range s {
			out = append(out, canon.String(one))
		}
		return out
	}
	links := canon.Array{canon.String(k.linked.resolve.Path), canon.String(k.linked.resolve.Dir), canon.String(k.linked.under), canon.String(k.linked.missing)}
	for _, l := range k.linked.above {
		links = append(links, canon.Array{canon.String(l.Path), canon.String(l.Dir)})
	}
	project := "the config"
	if k.project {
		project = "the project"
	}
	d, err := canon.DigestOf(canon.Array{
		k.manifest.ToCanon(),
		strs([]string{k.tool.Path, k.tool.Script, k.tool.Version, string(k.level), string(k.floor), string(k.root), string(k.asked), k.name, k.dir, project}),
		k.request.ToCanon(), files, strs(k.placed), links, strs(k.linkedIn), strs(k.linkedUp),
	})
	return d, err == nil
}

// keepsPrints reports whether a read of m's tool may be kept: one whose plugin is
// handed prints, whose grants keep no cache from one run to the next.
func keepsPrints(m plugin.Tool) bool {
	return slices.Contains(m.Needs, plugin.FeatureBuiltResults) &&
		!slices.ContainsFunc(m.Programs, func(p plugin.Program) bool { return len(p.CacheVars()) != 0 })
}

// leadsInPlace reports whether every folder linked into a read is a folder of
// the project reached through no link: where another one leads is not known.
func leadsInPlace(tree port.Tree, root model.Root, l depLinks) bool {
	for _, link := range append([]model.Link{l.resolve}, l.above...) {
		if link.Dir == "" {
			continue
		}
		rel, below := strings.CutPrefix(link.Dir, strings.TrimSuffix(string(root), "/")+"/")
		if !below || tree == nil {
			return false
		}
		for at := rel; at != "." && at != "/"; at = path.Dir(at) {
			e, err := tree.Stat(root, at)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil || e.Link {
				return false
			}
		}
	}
	return true
}

// recording is a read's runner that notes its read steps and their answers.
type recording struct {
	plugins.Runner
	into *madeRead
	// unknown is set where an answer has no digest.
	unknown *bool
}

func (r recording) Run(ctx context.Context, round, step int, s plugin.Step) (plugin.Result, error) {
	got, err := r.Runner.Run(ctx, round, step, s)
	if err != nil {
		return got, fmt.Errorf("%w", err) // the runner's own words, which the rounds judge
	}
	if s.Read == nil {
		return got, nil
	}
	d, derr := canon.DigestOf(got.ToCanon())
	if derr != nil || got.LeftOut != nil {
		*r.unknown = true
	}
	r.into.reads = append(r.into.reads, readAnswer{round: round, step: step, asked: s, got: d})
	return got, nil
}

// copying is a writer that notes the files a read's mirror writes.
type copying struct {
	port.Writer
	into    *madeRead
	unknown *bool
}

func (c copying) Replace(root model.Root, name string, data []byte) error {
	d, err := canon.DigestOf(canon.String(string(data)))
	if err != nil {
		*c.unknown = true
	}
	c.into.copied = append(c.into.copied, copiedFile{name, d})
	return c.Writer.Replace(root, name, data)
}

// stillReads runs made's read steps again through run, which mirrors the
// project as it is now, and reports whether each answers as it did and the
// same files were copied in. A file that has appeared since is one more copy,
// or one more line of an answer.
func stillReads(ctx context.Context, run plugins.Runner, made *madeRead, now *madeRead) bool {
	for _, s := range made.reads {
		if _, err := run.Run(ctx, s.round, s.step, s.asked); err != nil {
			return false
		}
	}
	same := func(a, b readAnswer) bool { return a.got == b.got }
	return slices.EqualFunc(made.reads, now.reads, same) && slices.Equal(made.copied, now.copied)
}

// good reports whether every run of ran ended well and gave all it printed.
func good(ran []plugin.Result) bool {
	return !slices.ContainsFunc(ran, func(r plugin.Result) bool {
		return r.Exit != nil && *r.Exit != 0 || r.Cut != nil && *r.Cut || r.LeftOut != nil
	})
}
