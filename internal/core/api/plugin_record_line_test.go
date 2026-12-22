package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// wordsLine is a line maker that marks each word of argv, so a test sees what
// was handed to it as one word.
func wordsLine(argv []string) (string, error) { return "<" + strings.Join(argv, "><") + ">", nil }

// TestARecordingsLinesKeepTheFolderOneWord: the line that records and the line
// that installs hand the folder to the line maker as one word, a space or a ;
// in its name included. Risk: a printed line that pastes as other words.
func TestARecordingsLinesKeepTheFolderOneWord(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"a b", "a;b"} {
		dir := "/repo/" + name + "/p/1.0.0"
		for _, c := range []struct{ module, want string }{
			{"MODULE", "<gragas><plugin><record><" + dir + "><--op><entries><--apply>"},
			{"OTHER", "<gragas><plugin><add><" + dir + "><--apply>"},
		} {
			w, root := recordWorld(t, func(plugin.PlanRequest) (plugin.PlanResponse, error) {
				return plugin.PlanResponse{Final: true, Steps: []plugin.Step{{Run: &plugin.Run{Program: "other", Argv: []string{"--list"}}}}}, nil
			})
			w.Seed(dir, map[string]string{"plugin.wasm": c.module})
			ask := coreapi.PluginRecordAsk{Ask: changeAsk(root, "gragas plugin record author/p/1.0.0"), Dir: dir, Op: "entries", Apply: true, Line: wordsLine}
			_, ref, err := coreapi.PluginRecord(t.Context(), w.Ports(), ask)
			if err != nil || ref == nil {
				t.Fatalf("%q, %s: PluginRecord: %v, %+v, want a refusal", name, c.module, err, ref)
			}
			if ref.Hint() != c.want {
				t.Errorf("%q: the hint is %q, want %q", name, ref.Hint(), c.want)
			}
		}
	}
}

// TestARecordingsLineKeepsTheCaseItWasAskedFor: the line that records says
// --case when a whole number was given, and leaves out one that is none.
// Risk: the pasted line records into another case, or repeats the mistake.
func TestARecordingsLineKeepsTheCaseItWasAskedFor(t *testing.T) {
	t.Parallel()
	const dir = "/repo/author/p/1.0.0"
	for _, c := range []struct{ name, asked, want string }{
		{"a whole number is kept", "3", "<gragas><plugin><record><" + dir + "><--op><entries><--case><3><--apply>"},
		{"a word is left out", "x", "<gragas><plugin><record><" + dir + "><--op><entries><--apply>"},
	} {
		w, root := recordWorld(t, func(plugin.PlanRequest) (plugin.PlanResponse, error) {
			return plugin.PlanResponse{Final: true, Steps: []plugin.Step{{Run: &plugin.Run{Program: "other", Argv: []string{"--list"}}}}}, nil
		})
		w.Seed(dir, map[string]string{"plugin.wasm": "MODULE"})
		ask := coreapi.PluginRecordAsk{Ask: changeAsk(root, "gragas plugin record author/p/1.0.0"), Dir: dir, Op: "entries", Case: c.asked, Apply: true, Line: wordsLine}
		_, ref, err := coreapi.PluginRecord(t.Context(), w.Ports(), ask)
		if err != nil || ref == nil {
			t.Fatalf("--case %s: PluginRecord: %v, %+v, want a refusal", c.asked, err, ref)
		}
		if ref.Hint() != c.want {
			t.Errorf("--case %s: the hint is %q, want %q", c.asked, ref.Hint(), c.want)
		}
	}
}

// TestARecordingsApproveLineKeepsThePluginOneWord: the line that approves hands
// the name and version, both read from the folder, to the line maker as one
// word. Risk: a printed line that pastes as other words.
func TestARecordingsApproveLineKeepsThePluginOneWord(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"a b", "a;b"} {
		dir := "/repo/author/" + name + "/1.0.0"
		w, root := recordWorld(t, nil)
		w.Seed(dir, map[string]string{"plugin.wasm": "MODULE"})
		ask := coreapi.PluginRecordAsk{Ask: changeAsk(root, "gragas plugin record author/p/1.0.0"), Dir: dir, Op: "entries", Apply: true, Line: wordsLine}
		_, ref, err := coreapi.PluginRecord(t.Context(), w.Ports(), ask)
		if err != nil || ref == nil {
			t.Fatalf("%q: PluginRecord: %v, %+v, want a refusal", name, err, ref)
		}
		if want := "<gragas><plugin><approve><" + name + "@1.0.0>"; ref.Hint() != want {
			t.Errorf("%q: the hint is %q, want %q", name, ref.Hint(), want)
		}
	}
}
