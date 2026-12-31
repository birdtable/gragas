package coreapi

import (
	"github.com/birdtable/gragas/internal/model"
)

// sayReplacing adds to section the lines of the pin init writes over.
func (f ProjectInit) sayReplacing(section *model.Section) {
	// the true lines are raw, so the plan is one plan under every list;
	// the pin's line has a drawn form too, said before its source is cut
	at := len(section.Lines)
	raw := f.replacing(nil)
	section.Lines = append(section.Lines, raw...)
	if f.say == nil {
		return
	}
	shown := make([]string, at+len(raw))
	for i, line := range f.replacing(f.say) {
		if i == 0 || line != raw[i] {
			shown[at+i] = line
		}
	}
	section.Shown = &model.Section{Lines: shown}
}
