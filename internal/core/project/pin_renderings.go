package project

import (
	"errors"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// renderingsKey is the pin's list of folders whose exports check leaves out.
const renderingsKey = "not_our_renderings"

// PinNotOurRenderings is the folders the pin in data leaves out, for a pin that
// is not the run's own, as the merge base's. The other members are not judged.
func PinNotOurRenderings(data []byte) ([]model.NotOurRendering, error) {
	v, _, err := pinJSON(data)
	doc, ok := plainPin(v).(map[string]any)
	if err != nil || !ok {
		return nil, errors.New("does not read as a pin")
	}
	raw, ok := doc[renderingsKey]
	if !ok {
		return nil, nil
	}
	left, err := pinReader{}.notOurRenderings(raw)
	if pe, ok := errors.AsType[*PinError](err); ok {
		return nil, errors.New(pe.Msg)
	}
	return left, err
}

// notOurRenderings is v, the pin's folders left out of the check of exports:
// each an object with a folder, named as a skip's in names one, so never the
// project's root, a way out of it or a pattern, and a reason it may have.
func (r pinReader) notOurRenderings(v any) ([]model.NotOurRendering, error) {
	list, ok := v.([]any)
	if !ok {
		return nil, r.refuse(r.at, "%s must be a list of folders, and it is %s", renderingsKey, kindOf(v))
	}
	var out []model.NotOurRendering
	for i, el := range list {
		entry, err := r.notOurRendering(i+1, el)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(out, func(e model.NotOurRendering) bool { return e.Folder == entry.Folder }) {
			return nil, r.refuse(r.at, "%s names the folder of entry %d twice", renderingsKey, i+1)
		}
		out = append(out, entry)
	}
	return out, nil
}

// notOurRendering is el, entry n of the folders left out.
func (r pinReader) notOurRendering(n int, el any) (model.NotOurRendering, error) {
	var none model.NotOurRendering
	m, ok := el.(map[string]any)
	if !ok {
		return none, r.refuse(r.at, "entry %d of %s must be an object that holds folder, and may hold reason, and it is %s", n, renderingsKey, kindOf(el))
	}
	unknown := ""
	for k := range m {
		if k != "folder" && k != "reason" && (unknown == "" || k < unknown) {
			unknown = k
		}
	}
	if unknown != "" {
		return none, r.refuse(r.at, "%s is not a member of an entry of %s, which holds folder, and may hold reason", memberWord(unknown), renderingsKey)
	}
	folder, ok := m["folder"].(string)
	if !ok || !skipIn(folder) {
		return none, r.refuse(r.at, "the folder of entry %d of %s is not a folder of the project below its root: name it whole, relative and slash-separated, with no pattern, no . or .. step, no space at either end and no control character", n, renderingsKey)
	}
	why, has := m["reason"]
	if !has {
		return model.NotOurRendering{Folder: folder}, nil
	}
	text, ok := why.(string)
	if !ok || strings.TrimSpace(text) == "" || hasControl(text) {
		return none, r.refuse(r.at, "the reason of entry %d of %s is not one line of text: write it, or take it out", n, renderingsKey)
	}
	return model.NotOurRendering{Folder: folder, Reason: text}, nil
}
