package proof

import "github.com/birdtable/gragas/internal/model"

// supplyItems is what a run writes of a project's dependencies and of its pages' speed in the field.
func supplyItems() []itemRow {
	withGo := func(f recordKey) recordKey { f.only = &keyValue{"ecosystem", "go"}; return f }
	return []itemRow{
		{"manifest", true, "path", "test", map[string]recordKey{"path": textKey(), "file": digestKey()}},
		{"dependency", false, "", "test", map[string]recordKey{
			"path": textKey(), "ecosystem": wordKey("go", "npm"), "name": textKey(), "released": mayKey(dateKey()),
			"pushed": withGo(mayKey(dateKey())), "archived": withGo(flagKey()),
		}},
		// A module's path may be private, so the record holds its digest.
		{"module", false, "", "test", map[string]recordKey{
			"path": textKey(), "module": digestKey(), "required": textKey(), "latest": textKey(), "latest_date": dateKey(),
			"behind": wholeKey(),
		}},
		// The p75 of cls is the value times 1000, that of the two others is milliseconds.
		{"vital", false, "", "test", map[string]recordKey{
			"metric": wordKey(vitalMetrics()...), "factor": wordKey(model.RecordedFactors()...), "p75": wholeKey(), "to": dateKey(),
			"source": wordKey(model.RecordedSources()...),
		}},
	}
}
