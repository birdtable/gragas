package contract

import (
	"fmt"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
)

// EncodeHealth is the health.json of a release folder: the bundle's health
// numbers in the contract's health entity (S29), in canon's document layout,
// so the same numbers are always the same bytes. Only numbers with a value
// are written. The bundle writer refuses a release whose number has none, so
// a release folder never holds one.
func EncodeHealth(numbers []model.BundleNumber) ([]byte, error) {
	h := mc.Health{Numbers: []mc.HealthNumbers{}}
	for _, n := range numbers {
		if n.Value != nil {
			h.Numbers = append(h.Numbers, mc.HealthNumbers{Name: mc.Slug(n.Name), Value: *n.Value})
		}
	}
	out, err := canon.Encode(h.ToCanon(), canon.Document)
	if err != nil {
		return nil, fmt.Errorf("encode the health numbers: %w", err)
	}
	return out, nil
}
