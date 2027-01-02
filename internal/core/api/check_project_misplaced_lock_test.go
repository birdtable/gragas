package coreapi_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// TestALockRowBelowPresetsInNoToolsFolderIsAFinding: a file the lock names
// below .gragas/presets/ that is in no tool's folder is one finding, whatever
// its bytes, and under a folder pin or --try-rulebook too.
//
// Risk: a file no release can place is held by the lock and passes.
func TestALockRowBelowPresetsInNoToolsFolderIsAFinding(t *testing.T) {
	t.Parallel()
	const direct, held = ".gragas/presets/x.sh", "by hand\n"
	for name, c := range map[string]struct {
		row, have   string // the lock's row, "" for none, and the file there
		folder, try bool
	}{
		"no such row":                     {},
		"directly in the folder":          {row: direct, have: held},
		"below a step named .git":         {row: ".gragas/presets/eslint/.git/x.sh", have: held},
		"below a step named .gragas":      {row: ".gragas/presets/eslint/.gragas/x.sh", have: held},
		"below a step git reads as .git":  {row: ".gragas/presets/eslint/.GIT/x.sh", have: held},
		"below a step Windows reads so":   {row: ".gragas/presets/eslint/.git./x.sh", have: held},
		"its bytes are not the lock's":    {row: direct, have: "changed\n"},
		"a pin that names a folder":       {row: direct, have: held, folder: true},
		"a rulebook folder that is tried": {row: direct, have: held, folder: true, try: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := below(installedAt, installedFiles("1.0.0"))
			if c.row != "" {
				files[c.row] = c.have
			}
			w, l, a := installedWorld(t, true, files)
			if c.row != "" {
				l.Records.Lock.Tools = append(l.Records.Lock.Tools, model.LockFile{Path: c.row, Digest: digest.Prefixed([]byte(held))})
			}
			if c.folder {
				onFolder(w, &l)
			}
			if c.try {
				a.Unreleased, l.Tried = string(w.book), "the rulebook folder"
			}
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			var at []model.GateFinding
			for _, f := range got.Findings {
				if c.row != "" && f.File == c.row {
					at = append(at, f)
				}
			}
			if c.row == "" {
				if got.Word() != model.Done {
					t.Fatalf("without the row it ends %q: findings %+v, rows %+v", got.Word(), got.Findings, got.NotChecked)
				}
				return
			}
			if len(at) != 1 || at[0].Kind != model.GateInstalledFileDiffers || !at[0].Fails() {
				t.Fatalf("want one failing installed-file-differs at %s: %+v", c.row, got.Findings)
			}
			if got.Word() == model.Done {
				t.Errorf("ends done over %s", c.row)
			}
		})
	}
}
