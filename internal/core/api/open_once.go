package coreapi

import (
	"context"
	"sync"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// OpenOnce is plugins for one command: a plugin that opened is handed out again
// to every later Open of the same root and ref, so it is read, held to its lock
// and approval, and compiled once, and a file changed on disk afterwards is not
// picked up in that command. A refusal is not kept. Each call of a plugin still
// runs an instance of its own. No plugins are still none.
func OpenOnce(plugins port.Plugins) port.Plugins {
	if plugins == nil {
		return nil
	}
	return &openOnce{Plugins: plugins, kept: map[openKey]*keptOpen{}}
}

type openOnce struct {
	port.Plugins
	mu   sync.Mutex
	kept map[openKey]*keptOpen
}

type openKey struct {
	root string
	ref  model.PluginRef
}

// keptOpen is one plugin's: mu is held over the Open that makes it, so a second
// Open of the same plugin waits for it.
type keptOpen struct {
	mu     sync.Mutex
	plugin port.Plugin
}

func (o *openOnce) Open(ctx context.Context, root string, ref model.PluginRef) (port.Plugin, error) {
	k := o.at(openKey{root, ref})
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.plugin == nil {
		p, err := o.Plugins.Open(ctx, root, ref)
		if err != nil {
			return nil, err
		}
		k.plugin = p
	}
	return sharedPlugin{k.plugin}, nil
}

func (o *openOnce) at(key openKey) *keptOpen {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.kept[key] == nil {
		o.kept[key] = &keptOpen{}
	}
	return o.kept[key]
}

// sharedPlugin is one holder's of a plugin others hold too: its Close closes
// nothing, and the host frees what it compiled when it is closed.
type sharedPlugin struct{ port.Plugin }

func (sharedPlugin) Close() error { return nil }
