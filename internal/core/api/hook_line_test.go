package coreapi_test

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
)

// TestTheHookLineIsTheDeclaredWords: init prints the words the plugin declares
// with the standard saved query in their place. testdata/hook-line.txt holds
// the line, and cmd/gragas pipes an event into that same line.
// Risk: a printed line that nothing ever ran.
func TestTheHookLineIsTheDeclaredWords(t *testing.T) {
	t.Parallel()
	golden, err := os.ReadFile("../../testdata/hook-line.txt")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.TrimSpace(string(golden))
	argv := strings.Fields(strings.Replace(want, "rules-for-files", "{query}", 1))
	matcher := "Edit"
	hook := modelplugin.Hook{Argv: argv, Event: "PreToolUse", File: ".helper/settings.json", Matcher: &matcher}
	typed := func(words []string) (string, error) { return strings.Join(words, " "), nil }
	for _, line := range []coreapi.LineMaker{nil, typed} {
		got := coreapi.HookSetUp(hook, line)
		if want := "the before-edit hook in .helper/settings.json is not set up, and no hook is written for you. Everybody who works in this project needs the gragas that printed this line, or a later one: an older one ends it with an error, and a harness may then refuse the edit. Add one for the event PreToolUse, matching Edit, that runs: " + want; got != want {
			t.Errorf("said %q\nwant %q", got, want)
		}
	}
	hook.Matcher = nil
	words := func([]string) (string, error) { return "", model.ErrInWords }
	if got := coreapi.HookSetUp(hook, words); strings.Contains(got, "matching") || !strings.Contains(got, `"--file-at" "tool_input.file_path"`) {
		t.Errorf("with no matcher and no shell line: %q", got)
	}
}

// TestTheEngineAndTheQueryHoldOneKeyRule: a key the engine lets a hook's line
// name is one query reads, and two answer keys the engine refuses are two
// query refuses.
// Risk: a plugin approved whose printed line is a wrong call at every edit.
func TestTheEngineAndTheQueryHoldOneKeyRule(t *testing.T) {
	t.Parallel()
	judged := func(words ...string) error {
		argv, err := json.Marshal(append([]string{"gragas", "query", "{query}", "--hook"}, words...))
		if err != nil {
			t.Fatal(err)
		}
		module := []byte("harness module")
		manifest := []byte(`{"contract":3,"harness":{"file_pattern":{"field":"paths","form":"list"},"folder":".helper",` +
			`"hook":{"argv":` + string(argv) + `,"event":"BeforeEdit","file":".helper/settings.json"},` +
			`"index":"RULES.md"},"kind":"harness","name":"helper","needs":[],"version":"1.0.0","wasm":"` + digest.Prefixed(module) + `"}` + "\n")
		var listed strings.Builder
		for _, f := range []model.File{{Path: "manifest.json", Data: manifest}, {Path: "plugin.wasm", Data: module}} {
			fmt.Fprintf(&listed, "%d:%s%d:%s\n", len(f.Path), f.Path, len(f.Data), digest.Hex(f.Data))
		}
		sum := model.Digest(digest.Prefixed([]byte(listed.String())))
		_, err = pluginbundle.JudgeHarness(model.PluginRef{Name: "helper", Version: "1.0.0"},
			model.PluginBundle{Locked: sum, Read: sum, Manifest: manifest, Module: module})
		return err
	}
	for _, key := range []string{
		"a", "tool_input.file_path", "a-b.C_9", strings.Repeat("a.", 7) + "a", strings.Repeat("a", 64),
		"", ".", "a..b", "a.", "-a", "a b", "a/b", "é", strings.Repeat("a.", 8) + "a", strings.Repeat("a", 65),
	} {
		engine := judged("--file-at", key)
		_, query := coreapi.HookKey("--file-at", key)
		if (engine == nil) != (query == nil) {
			t.Errorf("the key %q: the engine says %v, query says %v", key, engine, query)
		}
	}
	for _, pair := range [][2]string{{"a", "b"}, {"a", "a"}, {"a", "a.b"}, {"a.b", "a"}, {"a.b", "a.c"}, {"a", "ab"}} {
		engine := judged("--file-at", "f", "--answer-at", pair[0], "--answer-with", pair[1]+"=BeforeEdit")
		_, query := coreapi.HookAnswer(strings.Split(pair[0], "."), []model.HookWord{{At: strings.Split(pair[1], "."), Word: "BeforeEdit"}}, "text")
		if (engine == nil) != (query == nil) {
			t.Errorf("the keys %v: the engine says %v, query says %v", pair, engine, query)
		}
	}
}
