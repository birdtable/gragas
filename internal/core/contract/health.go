package contract

import (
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
	if faults := healthFaults(numbers, saidWord); len(faults) > 0 {
		return nil, fmt.Errorf("the contract has no place for %s", strings.Join(faults, "; "))
	}
	out, err := canon.Encode(healthOf(numbers).ToCanon(), canon.Document)
	if err != nil {
		return nil, fmt.Errorf("encode the health numbers: %w", err)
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
func healthFaults(numbers []model.BundleNumber, say func(string) string) []string {
	var out []string
	seen := map[string]bool{}
	for _, n := range numbers {
		reasons := model.HealthReasons(n.Name)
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

// readHealthFault is what keeps the health a bundle was read with from being
// the seven numbers, "" when nothing does. An empty reason is no reason, and
// is refused beside a value too.
func readHealthFault(h mc.Health, say func(string) string) string {
	var numbers []model.BundleNumber
	for _, n := range h.Numbers {
		row := model.BundleNumber{Name: string(n.Name), Value: n.Value}
		if n.Reason != nil {
			row.Reason = string(*n.Reason)
			if row.Reason == "" {
				return fmt.Sprintf("the health number %q, whose reason is empty", clip(say(row.Name)))
			}
		}
		numbers = append(numbers, row)
	}
	return strings.Join(healthFaults(numbers, say), "; ")
}
