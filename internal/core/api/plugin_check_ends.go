package coreapi

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// nearby is the bound itself and the versions one patch (or, at patch 0, one
// minor or major) above and below it: the candidates a range may serve at that
// end, of which the caller keeps those the range holds.
func nearby(v string) []string {
	var n [3]int
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return []string{v}
	}
	for i, p := range parts {
		if _, err := fmt.Sscanf(p, "%d", &n[i]); err != nil {
			return []string{v}
		}
	}
	out := []string{v, fmt.Sprintf("%d.%d.%d", n[0], n[1], n[2]+1)}
	switch {
	case n[2] > 0:
		out = append(out, fmt.Sprintf("%d.%d.%d", n[0], n[1], n[2]-1))
	case n[1] > 0:
		out = append(out, fmt.Sprintf("%d.%d.999", n[0], n[1]-1))
	case n[0] > 0:
		out = append(out, fmt.Sprintf("%d.999.999", n[0]-1))
	}
	return out
}

// rangeEnds is, for a tool version range, the versions it serves at its ends
// and versions just outside it: the bound itself where the range leaves it
// out, else a version far below or above.
func rangeEnds(spec string) (served, outside []string, err error) {
	vr, err := link.ParseRange(spec)
	if err != nil {
		return nil, nil, fmt.Errorf("parse the version range: %w", err)
	}
	for _, s := range []struct {
		bound model.VersionBound
		far   string
	}{{vr.Lower, "0.0.0"}, {vr.Upper, "999999.0.0"}} {
		v := s.bound.Version
		if v == "" {
			continue
		}
		for _, c := range nearby(v) {
			if in, err := link.InRange(vr, c); err == nil && in && !slices.Contains(served, c) {
				served = append(served, c)
			}
		}
		if !s.bound.Included {
			outside = append(outside, v)
		}
		if in, err := link.InRange(vr, s.far); err == nil && !in {
			outside = append(outside, s.far)
		}
	}
	return served, outside, nil
}
