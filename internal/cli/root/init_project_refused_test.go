package root

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// brokenMedium is a Medium whose releases cannot be fetched: the network
// broke midway.
type brokenMedium struct{ port.Medium }

func (brokenMedium) Release(context.Context, string, string) (model.Placed, error) {
	return model.Placed{}, errors.New("the connection was reset")
}

// TestInitOfAProjectEndsRefusedOverAReleaseRefused: a release that has not the
// content hash given, or not the one its own tag states, one that was not
// built, and one with a plugin that is refused, end init refused with exit code
// 5, in words and in the document, each with the next step that mends it. A
// fetch that broke is no refusal: it ends failed with exit code 1. None writes
// a pin.
func TestInitOfAProjectEndsRefusedOverAReleaseRefused(t *testing.T) {
	t.Parallel()
	zeros := "t2:" + strings.Repeat("0", 64)
	source := map[string]string{"rulebook.yaml": "format: 3\nname: demo\n"}
	unplaced := shippedPlugins(t, []string{"standin@1.0.0"}, false)
	delete(unplaced, "presets/standin/standin.conf")
	// the release holds an entry of the tool, so the file is one it should list
	const rules = `"rules": [`
	book := demoBundle(t)
	if !strings.Contains(book, rules) {
		t.Fatal("the stand-in bundle has another shape now: plant this again")
	}
	unplaced[rulebookFile] = releaseFile(strings.Replace(book, rules, rules+`{"id": "base.errors.9", "statement": "Hold it.", "strength": "must", "status": "active",
		"reasoning": {}, "origin": "authored", "scope": {"parts": ["base"]},
		"bindings": [{"tool": "standin", "target": "source", "key": "a", "value": true, "severity": "error", "rung": 1, "run_point": "commit"}]},`, 1))
	for name, c := range map[string]struct {
		args       []string
		tree       map[string]string
		seed       func(j *journalProcess)
		word       model.Word
		code       int
		says, next string
		unsaid     string
	}{
		"another hash given": {
			args: []string{"--content-hash", zeros},
			word: model.Refused, code: exit.Refused, says: "hash-mismatch",
			next: "ask the maintainer of demo for the content hash of release 1.0.0, and give that one with --content-hash",
		},
		"another hash stated": {
			seed: func(j *journalProcess) {
				j.sc.out.SeedTag(lineFrom, "v1.0.0", strings.Repeat("ab", 20), porttest.TagMessage("demo", "1.0.0", zeros))
			},
			word: model.Refused, code: exit.Refused, says: "hash-mismatch",
			next: "ask the maintainer of demo about release 1.0.0, or name another one with --version",
		},
		"not built": {
			seed: func(j *journalProcess) { j.sc.out.SeedAnnotatedRelease(lineFrom, "v1.0.0", "demo", source) },
			word: model.Refused, code: exit.Refused, says: "file-missing",
			next: "take a newer release of demo, or ask its maintainer for one (the release notes of gragas say how a project on an older one is moved)",
		},
		"a plugin that is not its own": {
			tree: map[string]string{"plugins/standin/1.0.0/plugin.json": "{}\n"},
			word: model.Refused, code: exit.Refused, says: "the plugin the release ships at plugins/standin/1.0.0 is refused",
			next: "ask the maintainer of demo to mend release 1.0.0, or name another one with --version",
		},
		"a plugin that is not its own, its tool named": {
			args: []string{"--tools", "standin"},
			tree: map[string]string{"plugins/standin/1.0.0/plugin.json": "{}\n"},
			word: model.Refused, code: exit.Refused, says: "the plugin the release ships at plugins/standin/1.0.0 is refused",
			next: "ask the maintainer of demo to mend release 1.0.0, or name another one with --version",
		},
		"two versions of one plugin": {
			tree: shippedPlugins(t, []string{"standin@1.0.0", "standin@1.1.0"}, false),
			word: model.Refused, code: exit.Refused, says: "two versions of the plugin of standin",
			next: "ask the maintainer of demo to mend release 1.0.0, or name another one with --version",
		},
		"two versions of one plugin, its tool named": {
			args: []string{"--tools", "standin"},
			tree: shippedPlugins(t, []string{"standin@1.0.0", "standin@1.1.0"}, false),
			word: model.Refused, code: exit.Refused, says: "two versions of the plugin of standin",
			next: "ask the maintainer of demo to mend release 1.0.0, or name another one with --version",
		},
		"a preset the release does not list": {
			tree: unplaced,
			word: model.Refused, code: exit.Refused, says: "standin.conf", unsaid: "--config",
			next: "ask the maintainer of demo to mend release 1.0.0, or name another one with --version",
		},
		"a preset the release does not list, its tool named": {
			args: []string{"--tools", "standin"},
			tree: unplaced,
			word: model.Refused, code: exit.Refused, says: "standin.conf", unsaid: "--config",
			next: "ask the maintainer of demo to mend release 1.0.0, or name another one with --version",
		},
		"a fetch that broke": {
			seed: func(j *journalProcess) {
				medium := j.p.Medium
				j.p.Medium = func(from string) (port.Medium, error) {
					m, err := medium(from)
					return brokenMedium{m}, err
				}
			},
			word: model.Failed, code: exit.Failed, says: "the connection was reset",
		},
		"another hash stated, and one given": {
			args: []string{"--content-hash", zeros},
			seed: func(j *journalProcess) {
				j.sc.out.SeedTag(lineFrom, "v1.0.0", strings.Repeat("ab", 20), porttest.TagMessage("demo", "1.0.0", zeros))
			},
			word: model.Refused, code: exit.Refused, says: "hash-mismatch",
			next: "ask the maintainer of demo about release 1.0.0, or name another one with --version",
		},
	} {
		for _, asJSON := range []bool{false, true} {
			args := append([]string{"--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base", "--apply"}, c.args...)
			title := name
			if asJSON {
				args, title = append(args, "--json"), name+" --json"
			}
			t.Run(title, func(t *testing.T) {
				t.Parallel()
				j, _ := releasedInit(t, c.tree, args...)
				if c.seed != nil {
					c.seed(j)
				}
				var out strings.Builder
				if asJSON {
					j.p.Stdout = &out
				}
				code := j.run()
				said := j.told() + sayOf(j) + out.String()
				if code != c.code || !strings.Contains(said, c.says) || j.has(pinPath) {
					t.Fatalf("exit %d, want %d, %q said and no pin\n%s", code, c.code, c.says, said)
				}
				if c.unsaid != "" && strings.Contains(said, c.unsaid) {
					t.Errorf("a line of the refused release's tool is said:\n%s", said)
				}
				if !asJSON {
					if j.sc.closing() != c.word || !strings.Contains(said, c.next) {
						t.Errorf("ends %q, want %q and %q\n%s", j.sc.closing(), c.word, c.next, said)
					}
					return
				}
				var r coreapi.Result
				if err := json.Unmarshal([]byte(out.String()), &r); err != nil {
					t.Fatalf("%v in:\n%s", err, said)
				}
				if r.Ended != string(c.word) || r.Error == nil || r.Error.Kind != string(c.word) || c.next != "" && r.Next != c.next {
					t.Errorf("the document ends %q, next %q, error %+v; want %q and next %q", r.Ended, r.Next, r.Error, c.word, c.next)
				}
			})
		}
	}
}

// shippedPlugins is a release's files with the plugin of each tool@version, as a
// built release ships it, and the preset file it places. loads is the
// manifest's config_loads_code.
func shippedPlugins(t *testing.T, plugins []string, loads bool) map[string]string {
	t.Helper()
	files := map[string]string{}
	for _, p := range plugins {
		tool, version, ok := strings.Cut(p, "@")
		if !ok {
			t.Fatalf("%q is not tool@version", p)
		}
		at := "plugins/" + tool + "/" + version
		mod := "\x00asm\x01\x00\x00\x00" + tool + version
		files[at+"/plugin.wasm"] = mod
		files[at+"/plugin.json"] = `{"contract": 4, "needs": [], "kind": "tool", "name": "` + tool + `", "version": "` + version + `", "tool": "` + tool +
			`", "tool_versions": ">=1.0.0 <2.0.0", "targets": ["source"], "provides": ["entries"], "delivery": "place", "extends": false, "place": ["standin.conf"], ` +
			`"setting": {"file": "standin.conf", "argv": ["--config", "{file}"]}, "warning": false, "config_loads_code": ` + strconv.FormatBool(loads) + `, ` +
			`"programs": [{"id": "` + tool + `", "path": "bin/x", "version_argv": ["--version"], "versions": ">=1.0.0 <2.0.0"}], "wasm": "` + digest.Prefixed([]byte(mod)) + "\"}\n"
		files["presets/"+tool+"/standin.conf"] = "lines\n"
	}
	return files
}
