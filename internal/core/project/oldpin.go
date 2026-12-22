package project

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/port"
)

// OldPin is the PinError for a pin left as gragas 0.1 wrote it, in YAML.
// Init is the words of the gragas init line filled from it, nil when it gives
// no whole line.
//
// This file is the one place gragas reads that pin, and it reads it for the
// line alone: it goes when the YAML reader does.
type OldPin struct {
	PinError
	Init []string
}

// Unwrap is the PinError, so a reader that knows only a pin refused finds it.
func (e *OldPin) Unwrap() error { return &e.PinError }

// oldPinKeys are the keys a YAML pin held that the init line says, or that
// init answers by itself: format, and the version and content_hash of the
// newest release.
func oldPinKeys() []string {
	return []string{"format", "rulebook", "source", "version", "content_hash", "parts", "kinds"}
}

// oldPin refuses the YAML pin at old, of the project in folder dir, and says
// how the project is moved on: the files of the old form are taken out and it
// is set up again, with the line the pin fills.
func oldPin(tree port.Tree, names port.FileNames, root model.Root, old, dir string) error {
	argv, msg := oldPinInit(tree, names, root, old, dir)
	return &OldPin{PinError: PinError{Finding{Path: old, Msg: "is the pin in YAML, which this gragas does not read: " + msg}}, Init: argv}
}

// oldPinInit is the init line's words for the YAML pin at old, and how the
// refusal says the project is moved on. A pin that does not give a pin this
// gragas would take makes no line, and none of its values is said, as a
// source can hold a secret. The line names no version and no content hash:
// the version such a pin names was made before gragas release and holds no
// bundle, so init would refuse it.
func oldPinInit(tree port.Tree, names port.FileNames, root model.Root, old, dir string) ([]string, string) {
	again := fmt.Sprintf("take it out, and lock.yaml and state.yaml beside it, then set the project up again with gragas init --kind project in %s", shown(dir))
	unread := again + ": no line is filled from this file, so answer init's questions from it"
	data, err := tree.Read(root, old)
	if err != nil {
		return nil, unread
	}
	v, err := ordered.ParseStrict(data)
	doc, isMap := v.(*ordered.Map)
	if err != nil || !isMap {
		return nil, unread
	}
	if _, ok := doc.Get("version"); !ok {
		return nil, "it names no version, so it follows a folder of the repository, which gragas init does not write: write it as pin.json, one JSON line, and take this file out"
	}
	parts, kinds := ordered.Strings(doc.List("parts")), ordered.Strings(doc.List("kinds"))
	pin := model.Pin{Rulebook: doc.Str("rulebook"), Source: doc.Str("source"), Tags: model.DeclaredTags(parts, kinds), Version: doc.Str("version"), ContentHash: doc.Str("content_hash")}
	if len(parts) != len(doc.List("parts")) || len(kinds) != len(doc.List("kinds")) || !pinTakes(names, pin) {
		return nil, unread
	}
	argv := []string{"gragas", "init", "--kind", "project", "--rulebook", pin.Rulebook, "--from", pin.Source, "--parts", strings.Join(parts, ",")}
	if len(kinds) > 0 {
		argv = append(argv, "--kinds", strings.Join(kinds, ","))
	}
	again += "; the version it names was made before gragas release, so init plans the newest one"
	var lost []string
	for _, k := range doc.Keys() {
		if !slices.Contains(oldPinKeys(), k) {
			lost = append(lost, k)
		}
	}
	if len(lost) > 0 {
		return argv, again + fmt.Sprintf("; init has no flag for %s, which the line does not carry", strings.Join(lost, ", "))
	}
	return argv, again
}

// pinTakes is whether pin, written, is read as a pin.
func pinTakes(names port.FileNames, pin model.Pin) bool {
	data, err := RenderPin(pin)
	if err != nil {
		return false
	}
	_, err = ParsePin(names, path.Join(".gragas", "pin.json"), data)
	return err == nil
}
