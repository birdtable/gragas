package audit_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
)

// TestEachFlagThatNamesAnotherIgnoreListIsFound. Risk: a hook or CI line
// hands a tool an ignore list that no check reads.
func TestEachFlagThatNamesAnotherIgnoreListIsFound(t *testing.T) {
	t.Parallel()
	flags := []string{"--ignore-path", "--baseline", "-i", "-b"}
	for name, c := range map[string]struct {
		text string
		want []audit.FlagLine
	}{
		"long, two words":   {"scan dir --ignore-path x", []audit.FlagLine{{Flag: "--ignore-path", Line: 1}}},
		"long, one word":    {"scan dir --ignore-path=x", []audit.FlagLine{{Flag: "--ignore-path", Line: 1}}},
		"baseline":          {"scan --baseline x", []audit.FlagLine{{Flag: "--baseline", Line: 1}}},
		"baseline, one":     {"scan --baseline=x", []audit.FlagLine{{Flag: "--baseline", Line: 1}}},
		"short, two words":  {"scan -i x", []audit.FlagLine{{Flag: "-i", Line: 1}}},
		"short, one word":   {"scan -i=x", []audit.FlagLine{{Flag: "-i", Line: 1}}},
		"short, joined":     {"scan -b.base.json", []audit.FlagLine{{Flag: "-b", Line: 1}}},
		"behind -v":         {"scan -vi x", []audit.FlagLine{{Flag: "-i", Line: 1}}},
		"a path, quoted":    {`run: ".tools/bin/scan{{exeExt}}" git "-i" x`, []audit.FlagLine{{Flag: "-i", Line: 1}}},
		"an image":          {"docker run org/scan:v1 -i x", []audit.FlagLine{{Flag: "-i", Line: 1}}},
		"a line carried on": {"a\nscan dir \\\n  -i x", []audit.FlagLine{{Flag: "-i", Line: 2}}},
		"another program":   {"grep -i scan && sed -i x", nil},
		"after the command": {"scan dir | grep -i x", nil},
		"a comment":         {"scan dir # -i x", nil},
		"a longer flag":     {"scan --baseline-other x", nil},
	} {
		if got := audit.FlagLines(c.text, "scan", flags, nil); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}
