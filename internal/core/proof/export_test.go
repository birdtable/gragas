package proof

import (
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// Within is within over bare paths, for the table test of the folder's
// containment, whose rows hold another system's spellings.
func Within(dir string, paths []string) ([]string, error) {
	fs := make([]plugin.Finding, 0, len(paths))
	for _, p := range paths {
		fs = append(fs, plugin.Finding{Key: "k", Path: &p})
	}
	got, err := within(nil, model.Scratch{Dir: dir}, fs)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(got))
	for _, f := range got {
		out = append(out, f.path)
	}
	return out, nil
}

// WithinScratch is what within says of one path in the folder sc.
func WithinScratch(sc model.Scratch, p string) error {
	_, err := within(nil, sc, []plugin.Finding{{Key: "k", Path: &p}})
	return err
}

// MaxRuns is maxRuns, for the test of the runs folder's bound.
const MaxRuns = maxRuns

// Clip is clip, for the row of where it cuts.
func Clip(s string) string { return clip(nil, s) }

// Quoted is quoted, for the row of bytes that are no UTF-8.
func Quoted(why string) string { return quoted(nil, why) }

// ClipSaid and QuotedSaid are the two cuts with a func that hides words.
func ClipSaid(say Say, s string) string { return clip(say, s) }

// QuotedSaid is quoted with the func.
func QuotedSaid(say Say, why string) string { return quoted(say, why) }
