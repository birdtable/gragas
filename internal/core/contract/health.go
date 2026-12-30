package contract

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
)

// EncodeHealth is the health.json of a release folder: the bundle's health
// numbers in the contract's health entity (S29), in canon's document layout,
// so the same numbers are always the same bytes. An absent number is written
// with its reason. Numbers that are not the seven are an error, as the bundle
// writer refuses them, so the two never differ.
func EncodeHealth(numbers []model.BundleNumber) ([]byte, error) {
	return encodeHealth(numbers, false, model.HealthReasons)
}

// EncodeResolvedHealth is EncodeHealth of the second set an overlay's release
// folder holds, the numbers of its resolved chain (S54). The set says it is
// that one, and holds the reasons such a set has: a number of the overlay's own
// set that is absent for want of the parent's history is refused, as one here
// that claims to have read it is.
func EncodeResolvedHealth(numbers []model.BundleNumber) ([]byte, error) {
	return encodeHealth(numbers, true, model.ResolvedHealthReasons)
}

// encodeHealth is a set's file, each number held to the reasons it may have.
func encodeHealth(numbers []model.BundleNumber, resolved bool, reasons func(name string) []string) ([]byte, error) {
	if faults := healthFaults(numbers, reasons, saidWord); len(faults) > 0 {
		return nil, fmt.Errorf("the contract has no place for %s", strings.Join(faults, "; "))
	}
	h := healthOf(numbers)
	h.Resolved = resolved
	out, err := canon.Encode(h.ToCanon(), canon.Document)
	if err != nil {
		return nil, fmt.Errorf("encode the health numbers: %w", err)
	}
	return out, nil
}

// ReadHealth is the numbers of a release's own health.json, held to what
// EncodeHealth writes: the seven, each with its value or a reason it has. The
// set of an overlay's resolved chain is another file and is refused here.
func ReadHealth(data []byte) ([]model.BundleNumber, error) {
	v, err := canon.Decode(data)
	if err != nil {
		return nil, fmt.Errorf("the health numbers are no JSON document: %w", err)
	}
	var h mc.Health
	if err := h.FromCanon(v); err != nil {
		return nil, fmt.Errorf("the health numbers fail their schema: %w", err)
	}
	if h.Resolved {
		return nil, errors.New("the health numbers are the resolved chain's, not the release's own")
	}
	out := make([]model.BundleNumber, 0, len(h.Numbers))
	for _, n := range h.Numbers {
		row := model.BundleNumber{Name: string(n.Name), Value: n.Value}
		if n.Reason != nil {
			row.Reason = string(*n.Reason)
		}
		out = append(out, row)
	}
	if faults := healthFaults(out, model.HealthReasons, saidWord); len(faults) > 0 {
		return nil, fmt.Errorf("the health numbers hold %s", strings.Join(faults, "; "))
	}
	return out, nil
}

// healthOf is numbers in the contract's shape.
func healthOf(numbers []model.BundleNumber) mc.Health {
	h := mc.Health{}
	for _, n := range numbers {
		row := mc.HealthNumbers{Name: mc.HealthNumbersName(n.Name), Value: n.Value}
		if n.Reason != "" {
			why := mc.HealthNumbersReason(n.Reason)
			row.Reason = &why
		}
		h.Numbers = append(h.Numbers, row)
	}
	return h
}

// healthFaults are what keeps numbers from being the seven health numbers of
// a release, in the order they stand, and none when nothing does: each of the
// seven names once and no other, and each number with its value or with one of
// the reasons that number is absent for, never both and never neither. The
// writer and the reader both hold a bundle to it. The schema holds the names,
// the reasons and the one of two, and cannot say that each name stands once
// or which reason is whose.
func healthFaults(numbers []model.BundleNumber, reasonsOf func(name string) []string, say func(string) string) []string {
	var out []string
	seen := map[string]bool{}
	for _, n := range numbers {
		reasons := reasonsOf(n.Name)
		switch {
		case reasons == nil:
			out = append(out, fmt.Sprintf("the health number %q, which is none of the seven", clip(say(n.Name))))
			continue
		case seen[n.Name]:
			out = append(out, fmt.Sprintf("the health number %s a second time", n.Name))
		case n.Value != nil && n.Reason != "":
			out = append(out, fmt.Sprintf("the health number %s, which has both a value and a reason", n.Name))
		case n.Value == nil && n.Reason == "":
			out = append(out, fmt.Sprintf("the health number %s, which has no value and no reason", n.Name))
		case n.Value == nil && !slices.Contains(reasons, n.Reason):
			out = append(out, fmt.Sprintf("the health number %s, whose reason %q is none it has", n.Name, clip(say(n.Reason))))
		}
		seen[n.Name] = true
	}
	var missing []string
	for _, name := range model.HealthNames() {
		if !seen[name] {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		out = append(out, "health numbers without "+strings.Join(missing, ", "))
	}
	return out
}
