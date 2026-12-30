package coreapi

import (
	"context"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// copyAsked is the key of the settings a call hands to the loads it makes: the
// threshold of the speed copy is wanted before a store is loaded, so no query
// of the store answers it.
type copyAsked struct{}

// copySettings are what sets the threshold over the rulebook's own row.
type copySettings struct{ project, flags map[string]int }

// askedCopy is ctx for the loads of a call that gives flags in the project at
// folder of root, whose settings file is read. A file that cannot be read or
// held sets nothing here: the call reads it again for its answer, and refuses.
func askedCopy(ctx context.Context, tree port.Tree, root model.Root, folder string, flags map[string]int) context.Context {
	set := copySettings{flags: flags}
	if own, err := projectFS(tree, root, folder); err == nil {
		if values, _, refused, err := projectSettings(own, unmasked); err == nil && len(refused) == 0 {
			set.project = values
		}
	}
	return context.WithValue(ctx, copyAsked{}, set)
}

// unmasked leaves a finding's text as it is: askedCopy shows none of them.
func unmasked(text string) string { return text }

// CopyThreshold is the number of rows at which a load of files keeps a speed
// copy: gragas's own, then what the row of the rulebook in files sets, then
// what the call ctx is of sets, its project's file and its flag. A row that
// cannot be read sets nothing, and the load refuses it.
func CopyThreshold(ctx context.Context, files []model.StoreFile) int {
	set, given := ctx.Value(copyAsked{}).(copySettings)
	if !given {
		set = copySettings{}
	}
	return project.ResolveSettings(bookCopy(files), set.project, set.flags).CopyThreshold.Value
}

// bookCopy is the threshold the rulebook's own row sets, from the file that
// holds the row; none where it sets none.
func bookCopy(files []model.StoreFile) map[string]int {
	for _, f := range files {
		if f.Name != format.RulebookRowFile {
			continue
		}
		v, err := jsonValue(string(f.Data))
		row, object := v.(map[string]any)
		if err != nil || !object {
			continue
		}
		if n, whole := row[model.SettingCopyThreshold].(int64); whole {
			return map[string]int{model.SettingCopyThreshold: int(n)}
		}
	}
	return nil
}
