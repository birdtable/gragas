package project

import (
	"fmt"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/pinedit"
)

// AddSkip is the pin was with s as the last line of skip, spliced in: every
// other byte stays. A pin with no skip member gets one.
func AddSkip(was []byte, s model.Skip) ([]byte, error) {
	el := ordered.NewMap(0)
	el.Set("rule", s.Rule, 0)
	if len(s.In) > 0 {
		el.Set("in", texts(s.In), 0)
	}
	for _, f := range [][2]string{
		{"reason", s.Reason}, {"until", s.Until}, {"owner", s.Owner},
		{"approved_by", s.ApprovedBy}, {"review_by", s.ReviewBy},
	} {
		if f[1] != "" {
			el.Set(f[0], f[1], 0)
		}
	}
	line := []byte(ordered.JSON(el, -1))
	doc, _, err := ordered.ParseJSON(was)
	if err != nil {
		return nil, fmt.Errorf("read the pin: %w", err)
	}
	if m, ok := doc.(*ordered.Map); ok {
		if _, has := m.Get("skip"); has {
			out, err := pinedit.Append(was, "/skip", line, readsAsJSON)
			if err != nil {
				return nil, fmt.Errorf("add the skip: %w", err)
			}
			return pinFits(out)
		}
	}
	out, err := pinedit.Set(was, "", "skip", append(append([]byte("["), line...), ']'), readsAsJSON)
	if err != nil {
		return nil, fmt.Errorf("add the skip: %w", err)
	}
	return pinFits(out)
}
