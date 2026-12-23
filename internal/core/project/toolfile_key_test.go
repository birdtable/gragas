package project_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model/plugin"
)

func TestAToolFilesRepeatedKeyIsNotSaid(t *testing.T) {
	t.Parallel()
	_, err := project.CountToolFile("tool.baseline", []byte(`{"a\nzorbquux":1,"a\nzorbquux":2}`), plugin.ToolBaseline{Format: plugin.BaselineFormatJSON})
	if err == nil {
		t.Fatal("counted")
	}
	if got := err.Error(); strings.Contains(got, "zorbquux") || !strings.Contains(got, "at byte") {
		t.Errorf("said %q; want the place and no key", got)
	}
}
