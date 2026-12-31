package format

import (
	"bytes"
	"fmt"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
)

// readReplaces adds what each rule line says it replaces. The line is read, and
// no table: it is for a project's own folder, so the published tables, which a
// release holds, don't carry it.
func readReplaces(files []model.StoreFile, x *ruleIndex) error {
	for _, f := range files {
		if f.Name != ruleLinesFile {
			continue
		}
		for line := range bytes.Lines(f.Data) {
			v, err := canon.Decode(line)
			if err != nil {
				return fmt.Errorf("%w: a rule line is not read for replaces: %w", ErrBadTables, err)
			}
			said := memberAs[canon.Object](v, "replaces")
			if said == nil {
				continue
			}
			rule, err := x.rule(string(memberAs[canon.String](v, "id")), ruleLinesFile)
			if err != nil {
				return err
			}
			rule.Replaces = &model.Replaces{Rule: model.RuleID(memberAs[canon.String](said, "rule")), Reason: string(memberAs[canon.String](said, "reason"))}
		}
	}
	return nil
}

// memberAs is the member k of the object v, the zero T where v holds no such one.
func memberAs[T canon.Value](v canon.Value, k string) T {
	if o, ok := v.(canon.Object); ok {
		if m, ok := o[k].(T); ok {
			return m
		}
	}
	var none T
	return none
}
