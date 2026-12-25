package coreapi

import (
	"bytes"
	"context"
	"strings"
	"sync"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// answers keeps, in memory and for one command, the good answers of plugins'
// plan and entries calls, so the same request to the same module is made once.
type answers struct {
	mu   sync.Mutex
	kept map[canon.Digest]*keptAnswer
}

// keptAnswer is one request's: mu is held over the call that makes it, so a second
// call of the same request waits for it, and body stays nil until one is good.
type keptAnswer struct {
	mu   sync.Mutex
	body []byte
}

// once is p with its plan and entries calls answered once a command.
func (r *Reads) once(p port.Plugin) port.Plugin {
	if r == nil || r.answers == nil {
		return p
	}
	return oncePlugin{Plugin: p, answers: r.answers}
}

type oncePlugin struct {
	port.Plugin
	answers *answers
}

func (p oncePlugin) Plan(ctx context.Context, in plugin.PlanRequest) (plugin.PlanResponse, error) {
	return onceAnswer[plugin.PlanResponse](ctx, p, "plan", in.ToCanon(), in.Scratch,
		func() (plugin.PlanResponse, error) { return p.Plugin.Plan(ctx, in) })
}

func (p oncePlugin) Entries(ctx context.Context, in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
	return onceAnswer[plugin.EntriesResponse](ctx, p, "entries", in.ToCanon(), in.Scratch,
		func() (plugin.EntriesResponse, error) { return p.Plugin.Entries(ctx, in) })
}

type wireAnswer[A any] interface {
	*A
	FromCanon(v canon.Value) error
	ToCanon() canon.Value
}

// onceAnswer is call's answer, or the one kept of the same manifest, operation
// and whole request: the manifest names the module, and the grants a plan is
// held to. The scratch folder is new for each read, so its path
// stands as one word in the key, and an answer that names it is not kept. An
// error is not kept. A request that cannot be keyed is asked.
func onceAnswer[A any, P wireAnswer[A]](ctx context.Context, p oncePlugin, op string, request canon.Value, scratch *string, call func() (A, error)) (A, error) {
	var none A
	whole, err := canon.Encode(canon.Array{p.Manifest().ToCanon(), canon.String(op), request}, canon.Canonical)
	if err != nil {
		return call()
	}
	// named is the folder's path as it stands inside an encoded string.
	var named []byte
	if scratch != nil && *scratch != "" {
		text, err := canon.Encode(canon.String(*scratch), canon.Canonical)
		if err != nil {
			return call()
		}
		named = []byte(strings.Trim(string(text), "\"\n"))
		whole = bytes.ReplaceAll(whole, named, []byte("\x00scratch"))
	}
	key, err := canon.DigestOf(canon.String(string(whole)))
	if err != nil {
		return call()
	}
	a := p.answers.at(key)
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return none, err
	}
	if a.body != nil {
		var got A
		v, err := canon.Decode(a.body)
		if err != nil {
			return none, err
		}
		return got, P(&got).FromCanon(v)
	}
	got, err := call()
	if err != nil {
		return got, err
	}
	body, err := canon.Encode(P(&got).ToCanon(), canon.Canonical)
	if err == nil && (named == nil || !bytes.Contains(body, named)) {
		a.body = body
	}
	return got, nil
}

func (s *answers) at(key canon.Digest) *keptAnswer {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.kept[key] == nil {
		s.kept[key] = &keptAnswer{}
	}
	return s.kept[key]
}
