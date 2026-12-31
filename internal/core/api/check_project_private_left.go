package coreapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// shortText is the length below which a text is too common to know a file by.
const shortText = 12

// writtenStill is a row for each file gragas wrote in l's project that holds a
// text the project is not shown now: the pin, the lock, the record of weaker
// lines, an agent file of the lock's list, or a file below .gragas/presets. A
// text is found where it stands word for word, or as JSON writes it.
// Nothing is deleted.
func writtenStill(repo fs.FS, l project.Loaded, texts map[model.RuleID][]string, show func(string) string) []model.NotChecked {
	if len(texts) == 0 {
		return nil
	}
	// the pin and the lock keep the words a change was made over
	at := []string{l.PinPath, path.Join(l.Folder, projectLockPath), path.Join(l.Folder, weakerRecordPath)}
	for _, w := range l.Records.Lock.WrittenFiles() {
		if file := path.Join(l.Folder, w.Path); !slices.Contains(at, file) {
			at = append(at, file)
		}
	}
	var out []model.NotChecked
	presets := path.Join(l.Folder, ".gragas/presets")
	err := fs.WalkDir(repo, presets, func(name string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			at = append(at, name)
		}
		return err
	})
	// a folder that is not there holds no file
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		out = append(out, model.NotChecked{Msg: show(presets + " was not looked through for texts of private rules: " + err.Error())})
	}
	ids := slices.Sorted(maps.Keys(texts))
	for _, name := range at {
		// a file that is gone or cannot be read is said by the check that
		// holds it
		data, err := fs.ReadFile(repo, name)
		if err != nil {
			continue
		}
		var held []string
		for _, id := range ids {
			if slices.ContainsFunc(texts[id], func(text string) bool { return holdsText(data, text) }) {
				held = append(held, string(id))
			}
		}
		if len(held) > 0 {
			out = append(out, model.NotChecked{Msg: show(name + " holds texts of private rules that " + l.PinPath + " does not let this project hold: " + strings.Join(held, ", ") +
				`; gragas deletes nothing: delete the file and commit that, or put "private": true in the pin. What was committed stays in the history until that is rewritten`)})
		}
	}
	return out
}

// holdsText is whether data holds text, as it is or as a JSON string writes it,
// with the angle brackets escaped or not.
func holdsText(data []byte, text string) bool {
	if len(text) < shortText {
		return false
	}
	if bytes.Contains(data, []byte(text)) {
		return true
	}
	for _, angles := range []bool{false, true} {
		var out bytes.Buffer
		enc := json.NewEncoder(&out)
		enc.SetEscapeHTML(angles)
		// the quotes of the string are cut off, not those of the text
		if enc.Encode(text) == nil && bytes.Contains(data, out.Bytes()[1:out.Len()-2]) {
			return true
		}
	}
	return false
}
