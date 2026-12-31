package main

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"

	"github.com/birdtable/gragas/internal/config"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/host/sandbox"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// TestTheSandboxSettingHoldsTheVersionRunBehindTheBlock: with the sandbox
// setting at netblock, the Steps adapter main fills asks a tool its version
// behind go-proc's own block, for a step at the isolated level: the tool here
// is this binary as the start check's probe, which dials a listener on
// loopback and reads a file outside its folders, and is denied both. With
// the setting not set it reaches both, as today. The grant's version_pattern
// reads what the probe met as the version, which is none, so the refusal
// quotes it. Where the machine gives no block, the version run is refused as
// the sandbox missing and nothing dials.
//
// Risk: a setting that stops at the adapter's door, or a run recorded as held
// that reaches what the block denies.
// Planted: Block left out of tools (red: the probe reaches both).
func TestTheSandboxSettingHoldsTheVersionRunBehindTheBlock(t *testing.T) {
	t.Parallel()
	bin, err := filepath.EvalSymlinks(self())
	if err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(filestest.Private(t), "outside")
	filestest.WriteFile(t, outside, []byte("x"))
	root := filepath.ToSlash(filestest.Private(t))
	cache := filestest.Private(t)
	asked := func(setting string) (met string, dialled bool, err error) {
		addr, dials := loopback(t)
		pattern := "dial=([a-z]+ read=[a-z]+)"
		grant := plugin.Tool{Tool: "lint-a", Programs: []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-a", Versions: ">=1.0.0 <2.0.0",
			VersionArgv:    []string{exit.ProbeWord, strings.Repeat("a", 32), addr, outside},
			VersionPattern: &pattern}}}}
		cfg := config.Config{CacheDir: cache, ChildPath: filepath.Dir(bin), Settings: config.Settings{Sandbox: setting,
			ToolPaths: map[string]map[string]string{root: {"lint-a@1.0.0": filepath.ToSlash(bin)}}}}
		_, err = tools(cfg, 0, nil, sandboxFor(cfg, nil), nil).Bind(t.Context(), plugin.Scope{Manifest: grant, Root: model.Root(root), Floor: plugin.LevelIsolated,
			Note:    func(context.Context, plugin.Noted) error { return nil },
			Scratch: model.Scratch{Dir: filepath.ToSlash(filestest.Private(t)), Level: model.Isolated, Seconds: 60}})
		if err == nil {
			t.Fatalf("%q: the probe was bound as a tool", setting)
		}
		for _, m := range []string{"denied read=denied", "reached read=reached"} {
			if strings.Contains(err.Error(), "'"+m+"'") {
				met = m
			}
		}
		return met, dials(), err
	}
	if met, dialled, err := asked(""); met != "reached read=reached" || !dialled {
		t.Errorf("with the setting not set: %v, dialled %v; want both reached", err, dialled)
	}
	met, dialled, err := asked(netblock)
	if dialled {
		t.Errorf("with netblock the listener was reached: %v", err)
	}
	if none := blockHere(t); none != nil {
		if !errors.Is(err, port.ErrStepNotReady) || !strings.Contains(err.Error(), "asked its version behind the block") {
			t.Errorf("with no block here (%v): %v; want the sandbox missing", none, err)
		}
		return
	}
	if met != "denied read=denied" {
		t.Errorf("with netblock: %v; want both denied", err)
	}
}

// TestOneStartCheckServesEveryVersionRunAndTheSandboxedLevel: the Tool and the
// Sandbox of one run share one passed start check: two tools asked their
// versions and one sandboxed Prepare ask it once. A system that gives no
// block is answered before the check, which is then never asked.
// Planted: the Tool handed a Sandbox of its own (red: the versions asked none
// of this one).
func TestOneStartCheckServesEveryVersionRunAndTheSandboxedLevel(t *testing.T) {
	t.Parallel()
	bin, err := filepath.EvalSymlinks(self())
	if err != nil {
		t.Fatal(err)
	}
	root, checks := filepath.ToSlash(filestest.Private(t)), 0
	at := filepath.ToSlash(bin)
	cfg := config.Config{ChildPath: filepath.Dir(bin), Settings: config.Settings{Sandbox: netblock,
		ToolPaths: map[string]map[string]string{root: {"lint-a@1.0.0": at, "lint-b@1.0.0": at}}}}
	box := sandbox.New(sandbox.Config{Dir: filestest.Private(t), Block: true, StartCheck: func(context.Context, string) error { checks++; return nil }})
	steps := tools(cfg, 0, nil, box, nil)
	for _, id := range []string{"lint-a", "lint-b"} {
		grant := plugin.Tool{Tool: id, Programs: []plugin.Program{{Found: &plugin.ProgramFound{ID: id, Versions: ">=1.0.0 <2.0.0", VersionArgv: []string{exit.ProbeWord}}}}}
		if _, err := steps.Bind(t.Context(), plugin.Scope{Manifest: grant, Root: model.Root(root), Floor: plugin.LevelIsolated,
			Note:    func(context.Context, plugin.Noted) error { return nil },
			Scratch: model.Scratch{Dir: filepath.ToSlash(filestest.Private(t)), Level: model.Isolated, Seconds: 60}}); err == nil {
			t.Fatalf("%s: the probe was bound as a tool", id)
		}
	}
	versions := checks
	made, err := box.Prepare(t.Context(), model.Prepare{Level: model.Sandboxed})
	if err != nil {
		if none := blockHere(t); none == nil || checks != 0 {
			t.Errorf("Prepare = %v, the check asked %d times; want a folder where the machine gives a block", err, checks)
		}
		return
	}
	if err := box.Release(made); err != nil {
		t.Error(err)
	}
	if versions != 1 || checks != 1 {
		t.Errorf("the start check was asked %d times for the versions and %d in all, want once, for the first version", versions, checks)
	}
}

// blockHere is why this machine gives no block, as the start check of main's
// own Sandbox says, nil where it gives one. A hosted runner of a system that
// has a block must give it: there no block is a red, so a green run says the
// held half ran. sandbox.ErrNoSystem is a system that has none.
func blockHere(t *testing.T) error {
	t.Helper()
	box := sandboxFor(config.Config{CacheDir: filestest.Private(t), Settings: config.Settings{Sandbox: netblock}}, nil)
	made, err := box.Prepare(t.Context(), model.Prepare{Level: model.Sandboxed})
	if err != nil {
		if !errors.Is(err, port.ErrUnavailable) {
			t.Fatalf("Prepare at the sandboxed level = %v, want a folder or port.ErrUnavailable", err)
		}
		if os.Getenv("GITHUB_ACTIONS") == "true" && !errors.Is(err, sandbox.ErrNoSystem) {
			t.Fatalf("no block on a hosted runner of a system that has one: %v", err)
		}
		return err
	}
	if err := box.Release(made); err != nil {
		t.Error(err)
	}
	return nil
}

// loopback is a listener on this machine's loopback, its address, and a call
// that closes it and answers whether anything had dialled it.
func loopback(t *testing.T) (addr string, dialled func() bool) {
	t.Helper()
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	took := make(chan int, 1)
	go func() {
		n := 0
		for {
			c, err := ln.Accept()
			if err != nil {
				took <- n
				return
			}
			n++
			_ = c.Close()
		}
	}()
	return ln.Addr().String(), func() bool {
		// The mark is dialled last, so every connection made before it was taken.
		var d net.Dialer
		c, err := d.DialContext(t.Context(), "tcp", ln.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		_, _ = c.Read(make([]byte, 1))
		if err := errors.Join(c.Close(), ln.Close()); err != nil {
			t.Fatal(err)
		}
		return <-took > 1
	}
}
