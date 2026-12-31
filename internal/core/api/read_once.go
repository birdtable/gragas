package coreapi

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// answers keeps, in memory and for one command, the good answers of plugins'
// plan, entries and compare calls, so the same request to the same module is made once.
type answers struct {
	mu   sync.Mutex
	kept map[canon.Digest]*keptAnswer
	// made are the folders the command's reads made.
	made []string
}

// keptAnswer is one request's: mu is held over the call that makes it, so a second
// call of the same request waits for it, and body stays nil until one is good.
type keptAnswer struct {
	mu   sync.Mutex
	body []byte
}

// once is p with its plan, entries and compare calls answered once a command.
func (r *Reads) once(p port.Plugin) port.Plugin {
	if r == nil || r.answers == nil {
		return p
	}
	return oncePlugin{Plugin: boundedPlugin{Plugin: p, calls: r.calls}, answers: r.answers}
}

type oncePlugin struct {
	port.Plugin
	answers *answers
	// made is the folder the read made, where the request's scratch folder
	// is one inside it: "" where they are the same.
	made string
}

// madeIn is p knowing the folder its read made, so that an answer naming any
// part of that folder is not kept.
func madeIn(p port.Plugin, made string) port.Plugin {
	if o, ok := p.(oncePlugin); ok {
		o.made = made
		o.answers.mu.Lock()
		defer o.answers.mu.Unlock()
		o.answers.made = append(o.answers.made, made)
		return o
	}
	return p
}

func (p oncePlugin) Plan(ctx context.Context, in plugin.PlanRequest) (plugin.PlanResponse, error) {
	return onceAnswer(ctx, p, "plan", in, in.Scratch, p.Plugin.Plan)
}

func (p oncePlugin) Entries(ctx context.Context, in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
	return onceAnswer(ctx, p, "entries", in, in.Scratch, p.Plugin.Entries)
}

func (p oncePlugin) Compare(ctx context.Context, in plugin.CompareRequest) (plugin.CompareResponse, error) {
	return onceAnswer(ctx, p, "compare", in, nil, p.Plugin.Compare)
}

// wireRequest is a request as its canonical value, the part of it a key holds.
type wireRequest interface{ ToCanon() canon.Value }

type wireAnswer[A any] interface {
	*A
	FromCanon(v canon.Value) error
	ToCanon() canon.Value
}

// onceAnswer is call's answer, or the one kept of the same manifest, operation
// and whole request: the manifest names the module, and the grants a plan is
// held to. The scratch folder is new for each read, so its path
// stands as one word in the key, and an answer that names it, or the folder it
// was made in, is not kept. An error is not kept. A request that cannot be
// keyed is asked.
func onceAnswer[R wireRequest, A any, P wireAnswer[A]](ctx context.Context, p oncePlugin, op string, in R, scratch *string, call func(context.Context, R) (A, error)) (A, error) {
	var none A
	whole, err := canon.Encode(canon.Array{p.Manifest().ToCanon(), canon.String(op), in.ToCanon()}, canon.Canonical)
	if err != nil {
		return call(ctx, in)
	}
	// named is the folder's path as it stands inside an encoded string.
	var named, made []byte
	if scratch != nil && *scratch != "" {
		if named, err = inString(*scratch); err != nil {
			return call(ctx, in)
		}
		whole = bytes.ReplaceAll(whole, named, []byte("\x00scratch"))
		made = named
		if p.made != "" {
			if made, err = inString(p.made); err != nil {
				return call(ctx, in)
			}
		}
	}
	key, err := canon.DigestOf(canon.String(string(whole)))
	if err != nil {
		return call(ctx, in)
	}
	a := p.answers.at(key)
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return none, err
	}
	if a.body != nil {
		return keptOf[A, P](a.body)
	}
	got, err := call(ctx, in)
	if err != nil {
		return got, err
	}
	body, err := canon.Encode(P(&got).ToCanon(), canon.Canonical)
	if err == nil && (made == nil || !bytes.Contains(body, made)) {
		a.body = body
	}
	return got, nil
}

// keptOf is the answer a kept body holds.
func keptOf[A any, P wireAnswer[A]](body []byte) (A, error) {
	var got, none A
	v, err := canon.Decode(body)
	if err == nil {
		err = P(&got).FromCanon(v)
	}
	if err != nil {
		return none, fmt.Errorf("a plugin's kept answer: %w", err)
	}
	return got, nil
}

// inString is s as it stands inside an encoded string.
func inString(s string) ([]byte, error) {
	text, err := canon.Encode(canon.String(s), canon.Canonical)
	if err != nil {
		return nil, fmt.Errorf("a folder's path: %w", err)
	}
	return []byte(strings.Trim(string(text), "\"\n")), nil
}

func (s *answers) at(key canon.Digest) *keptAnswer {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.kept[key] == nil {
		s.kept[key] = &keptAnswer{}
	}
	return s.kept[key]
}

// madeFolders are the folders the command's reads have made so far.
func (r *Reads) madeFolders() []string {
	if r == nil || r.answers == nil {
		return nil
	}
	r.answers.mu.Lock()
	defer r.answers.mu.Unlock()
	return slices.Clone(r.answers.made)
}
