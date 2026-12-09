package link_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

func verifyRules(tools ...string) []model.Rule {
	var bs []model.Binding
	for _, t := range tools {
		bs = append(bs, model.Binding{Tool: t, Target: model.TargetConfig, Pair: 1, PairPath: "src/a.txt"})
	}
	return []model.Rule{{ID: "r1", Bindings: bs}}
}

func vc(tool, path, data string) link.VerifyConfig {
	return link.VerifyConfig{Tool: tool, File: model.File{Path: path, Data: []byte(data)}}
}

func TestPlanVerifyKeepsTheProjectsOwnConfigInPathOrder(t *testing.T) {
	t.Parallel()
	got, err := link.PlanVerify(verifyRules("lint"), []link.VerifyConfig{vc("lint", "b/.lintrc", "2"), vc("lint", "a/.lintrc", "1")})
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{}
	for _, f := range got.Config["lint"] {
		paths = append(paths, f.Path)
	}
	if !slices.Equal(paths, []string{"a/.lintrc", "b/.lintrc"}) {
		t.Fatalf("config paths = %v", paths)
	}
	if len(got.NoConfig) != 0 {
		t.Fatalf("NoConfig = %v", got.NoConfig)
	}
}

func TestPlanVerifyNamesABoundToolWithNoConfigAndDropsAnUnboundOne(t *testing.T) {
	t.Parallel()
	got, err := link.PlanVerify(verifyRules("lint", "fmt"), []link.VerifyConfig{vc("lint", ".lintrc", "x"), vc("other", ".o", "y")})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.NoConfig, []string{"fmt"}) {
		t.Fatalf("NoConfig = %v", got.NoConfig)
	}
	if _, ok := got.Config["other"]; ok {
		t.Fatal("a tool no rule binds kept its config")
	}
}

func TestPlanVerifyRefusesOnePathTwice(t *testing.T) {
	t.Parallel()
	_, err := link.PlanVerify(verifyRules("lint"), []link.VerifyConfig{vc("lint", ".lintrc", "1"), vc("lint", ".lintrc", "2")})
	if !errors.Is(err, link.ErrVerifyConfigTwice) {
		t.Fatalf("err = %v", err)
	}
}

func TestPlanVerifyCopiesTheBytesItIsGiven(t *testing.T) {
	t.Parallel()
	in := vc("lint", ".lintrc", "abc")
	got, err := link.PlanVerify(verifyRules("lint"), []link.VerifyConfig{in})
	if err != nil {
		t.Fatal(err)
	}
	in.File.Data[0] = 'z'
	if string(got.Config["lint"][0].Data) != "abc" {
		t.Fatal("the plan shares the project's bytes")
	}
}
