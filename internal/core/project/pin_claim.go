package project

// A line of change with by in place of value: a claim that a tool gragas has no
// plugin for holds the rule.

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// filePlace is what try holds in the place of an example's file.
const filePlace = "{file}"

// claim reads by, files and try of a line into k. A line with no by has none of
// the three.
func (r pinReader) claim(m *ordered.Map, entry pinReader, k *model.PinChange) error {
	raw, claims := m.Get("by")
	if !claims {
		for _, key := range []string{"files", "try"} {
			if _, has := m.Get(key); has {
				return r.refuse(entry.lines[key], "a line of change holds %s only beside by, which names the tool and its rule", key)
			}
		}
		return nil
	}
	at := entry.lines["by"]
	by, ok := raw.(*ordered.Map)
	if !ok {
		return r.refuse(at, "a line of change's by must be an object that holds tool and rule")
	}
	k.By = &model.ClaimBy{}
	for _, key := range by.Keys() {
		text, ok := by.Val(key).(string)
		switch {
		case key != "tool" && key != "rule":
			return r.refuse(at, "a line of change's by holds tool and rule, and no other member")
		case !ok || strings.TrimSpace(text) == "" || hasControl(text):
			return r.refuse(at, "a line of change's by.%s must be a string with a name in it", key)
		case key == "tool":
			k.By.Tool = text
		default:
			k.By.Rule = text
		}
	}
	if k.By.Tool == "" || k.By.Rule == "" {
		return r.refuse(at, "a line of change's by holds both tool and rule")
	}
	var err error
	if k.Files, err = r.claimFiles(m, entry); err != nil {
		return err
	}
	k.Try, err = r.claimTry(m, entry)
	return err
}

// claimFiles are the files a claim says its tool reads, nil for a line with no
// files. Whether each is there is ClaimsHeld's to say.
func (r pinReader) claimFiles(m *ordered.Map, entry pinReader) ([]string, error) {
	raw, ok := m.Get("files")
	if !ok {
		return nil, nil
	}
	at := entry.lines["files"]
	list, ok := raw.([]any)
	if !ok || len(list) == 0 {
		return nil, r.refuse(at, "a line of change's files must be a list, at least one file: take it out where the tool reads none")
	}
	out := make([]string, 0, len(list))
	for i, v := range list {
		file, ok := v.(string)
		switch {
		case !ok || !skipIn(file):
			return nil, r.refuse(at, "entry %d of a line of change's files is not a file of the project: relative and slash-separated, no pattern, with no . or .. step", i+1)
		case slices.Contains(strings.Split(strings.ToLower(file), "/"), ".gragas"):
			return nil, r.refuse(at, "entry %d of a line of change's files is under .gragas, which holds gragas's own records", i+1)
		case slices.Contains(out, file):
			return nil, r.refuse(at, "a line of change's files names file %d twice", i+1)
		}
		out = append(out, file)
	}
	return out, nil
}

// claimTry is the command a claim is tried with, a list of its words, nil for a
// line with no try.
func (r pinReader) claimTry(m *ordered.Map, entry pinReader) ([]string, error) {
	raw, ok := m.Get("try")
	if !ok {
		return nil, nil
	}
	at := entry.lines["try"]
	list, ok := raw.([]any)
	if !ok || len(list) == 0 {
		return nil, r.refuse(at, "a line of change's try must be a list, the program and then each argument")
	}
	out := make([]string, len(list))
	places := 0
	for i, v := range list {
		word, ok := v.(string)
		if !ok || word == "" || hasControl(word) {
			return nil, r.refuse(at, "word %d of a line of change's try must be a string that is not empty and holds no control character", i+1)
		}
		out[i] = word
		places += strings.Count(word, filePlace)
	}
	switch {
	case strings.ContainsAny(out[0], `/\`) || strings.Contains(out[0], filePlace):
		return nil, r.refuse(at, "the first word of a line of change's try is a program's name, found on this machine: no path and no %s", filePlace)
	case places != 1:
		return nil, r.refuse(at, "a line of change's try holds %s exactly once, where the example's file goes", filePlace)
	}
	return out, nil
}

// claimTree sets on m, a line of the pin, what a claim holds.
func claimTree(m *ordered.Map, k model.PinChange) {
	by := ordered.NewMap(0)
	by.Set("tool", k.By.Tool, 0)
	by.Set("rule", k.By.Rule, 0)
	m.Set("by", by, 0)
	if len(k.Files) > 0 {
		m.Set("files", texts(k.Files), 0)
	}
	if len(k.Try) > 0 {
		m.Set("try", texts(k.Try), 0)
	}
}
