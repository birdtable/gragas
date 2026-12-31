package proof_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

func plantCorpus(plants int) string {
	return fmt.Sprintf(`{"item":"plant-corpus","path":"corpus","file":@a,"plants":%d}`, plants)
}

func corpusPlant(plant string, caught, instruction bool) string {
	return fmt.Sprintf(`{"item":"corpus-plant","plant":%q,"rule":"web.a","caught":%t,"instruction":%t}`,
		plant, caught, instruction)
}

func goodCorpus() []side {
	return []side{{judge: "planted-corpus", good: []string{
		plantCorpus(2), corpusPlant("one", true, false), corpusPlant("two", false, true),
	}}}
}

func TestPlantedCorpusRecords(t *testing.T) {
	t.Parallel()
	const fine, unchecked, refused = proof.RecordNothingFound, proof.RecordNotChecked, proof.RecordRefused
	set := func(at int, with string) func([]string) []string {
		return func(l []string) []string { l[at] = with; return l }
	}
	for name, c := range map[string]struct {
		with   func([]string) []string
		answer proof.RecordAnswer
		why    string
	}{
		"nothing catches a plant":      {set(1, corpusPlant("one", false, false)), finding, "nothing caught"},
		"caught, and an instruction":   {set(2, corpusPlant("two", true, true)), fine, ""},
		"an empty corpus":              {func([]string) []string { return []string{plantCorpus(0)} }, refused, "holds no plant"},
		"a plant twice":                {set(2, corpusPlant("one", true, false)), refused, "written twice"},
		"more plants than counted":     {set(0, plantCorpus(1)), refused, "more plants are written"},
		"fewer plants than counted":    {set(0, plantCorpus(3)), unchecked, "a needed item is missing"},
		"no corpus":                    {func(l []string) []string { return slices.Delete(l, 0, 1) }, unchecked, "a needed item is missing"},
		"a miss in a corpus cut short": {func([]string) []string { return []string{plantCorpus(2), corpusPlant("one", false, false)} }, finding, "nothing caught"},
	} {
		j := goodCorpus()[0]
		j.good = c.with(j.good)
		v := judge(t, j, "test", "pass", j.good)
		if v.Answer != c.answer || c.why != "" && !said(v, c.answer, c.why) {
			t.Errorf("%s: got %+v, want %d: %s", name, v, c.answer, c.why)
		}
	}
}
