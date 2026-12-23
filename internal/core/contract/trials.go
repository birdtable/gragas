package contract

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
)

// EncodeTrials is Encode of trials.json: each release that shipped a rule on
// trial, by rule and then release, from the releases of each rule by its id.
// A release with no such rule writes an empty list.
func EncodeTrials(trials map[model.RuleID][]string) ([]byte, error) {
	doc := mc.TrialsDocument{Trials: []mc.TrialsDocumentTrials{}}
	ids := make([]model.RuleID, 0, len(trials))
	for id := range trials {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		for _, v := range slices.SortedFunc(slices.Values(trials[id]), model.CompareVersions) {
			doc.Trials = append(doc.Trials, mc.TrialsDocumentTrials{RuleID: mc.ID(id), Release: mc.Semver(v)})
		}
	}
	return Encode(Trials, doc)
}

// ReadTrials reads data, the trials.json of a release folder, into the
// releases that shipped each rule on trial, by its id and in release order.
func ReadTrials(data []byte, s Schemas) (map[model.RuleID][]string, error) {
	var doc mc.TrialsDocument
	obj, err := readCurrent(Trials, data, s)
	if err != nil {
		return nil, err
	}
	if err := strict(Trials, obj, &doc, s.say); err != nil {
		return nil, err
	}
	out := map[model.RuleID][]string{}
	for _, t := range doc.Trials {
		id := model.RuleID(t.RuleID)
		out[id] = append(out[id], string(t.Release))
	}
	return out, nil
}
