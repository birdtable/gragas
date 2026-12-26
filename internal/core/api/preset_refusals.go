package coreapi

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// entryAt is the entry of asked that path, a pointer into a release's build
// request, points into, and false for one that points at none. asked is the
// entries of its one package, in order.
func entryAt(asked []link.Entry, path string) (link.Entry, bool) {
	rest, ok := strings.CutPrefix(path, "/packages/0/entries/")
	if !ok {
		return link.Entry{}, false
	}
	n, _, _ := strings.Cut(rest, "/")
	i, err := strconv.Atoi(n)
	if err != nil || i < 0 || i >= len(asked) {
		return link.Entry{}, false
	}
	return asked[i], true
}

// refusalsOf is each refusal ce holds, the list's or else its one, with the
// entry its path points into.
func refusalsOf(tool string, asked []link.Entry, ce *plugin.CallError) []link.PluginRefusal {
	list, listed := ce.Refusals, len(ce.Refusals) > 0
	if !listed {
		list = []plugin.Refusal{{Path: ce.Path, Message: ce.Message}}
	}
	out := make([]link.PluginRefusal, 0, len(list))
	for _, r := range list {
		entry, _ := entryAt(asked, r.Path)
		out = append(out, link.PluginRefusal{Tool: tool, Entry: entry, Path: plugin.Shown(r.Path), Says: plugin.Shown(r.Message), Listed: listed})
	}
	return out
}

// listedRefusals is a plugin's list of refusals as a run that ends on it says
// it: each with the rules of its entry.
type listedRefusals struct {
	says string
	err  error
}

func (e *listedRefusals) Error() string { return e.says }

// Unwrap is the plugin's own error.
func (e *listedRefusals) Unwrap() error { return e.err }

// presetFailed is err, the build of tool over asked, as a run says it.
func presetFailed(tool string, asked []link.Entry, err error) error {
	failed := fmt.Errorf("%s could not write its preset: %w", tool, err)
	ce, ok := errors.AsType[*plugin.CallError](err)
	if !ok || len(ce.Refusals) == 0 {
		return failed
	}
	return &listedRefusals{err: failed, says: tool + " could not write its preset: " + ce.Listed(func(path string) string {
		entry, _ := entryAt(asked, path)
		return ruleList(entry)
	})}
}

// ruleList is the rules of e, "" for none.
func ruleList(e link.Entry) string {
	ids := make([]string, len(e.Rules))
	for i, id := range e.Rules {
		ids[i] = string(id)
	}
	return strings.Join(ids, ", ")
}
