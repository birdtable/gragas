package coreapi

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/go-files/jsonl"
	"github.com/birdtable/gragas/internal/model"
)

const (
	layerDimension     = "layer"
	ruleStoreRelations = "tag_relations.jsonl"
)

// layerOf is the layer the new rule's file goes under. The folders of the
// part's rule files say it; with none, the layers the part's tag implies; with
// none or several of those, --layer. A --layer the tags do not hold, or other
// than what the files or else the tag say, is refused.
func (b *ruleStoreBook) layerOf(req model.NewStoredRule) (string, error) {
	layers, err := b.tagsOf(layerDimension)
	if err != nil {
		return "", err
	}
	said := []string{}
	for _, p := range slices.Sorted(maps.Keys(b.rules)) {
		if steps := strings.Split(p, "/"); steps[1] == req.Part {
			said = append(said, steps[0])
		}
	}
	said = slices.Compact(said)
	inFiles := len(said) > 0
	if !inFiles {
		if said, err = b.impliedLayers(req.Part, layers); err != nil {
			return "", err
		}
	}
	names := b.names.Mask(sayNoLogin(strings.Join(slices.Sorted(maps.Keys(layers)), ", ")))
	switch {
	case req.Layer == "" && (inFiles || len(said) == 1):
		return said[0], nil
	case req.Layer == "":
		return "", &model.RuleRefused{
			Msg:  textSaid(b.names, fmt.Sprintf("the part %q has no rule file yet, and its tag does not say one layer", req.Part)),
			Hint: "the rulebook's layers are " + names + "; run, with one of them: ",
			Argv: newRuleArgv(req, "<layer>"),
		}
	case slices.Contains(said, req.Layer):
		return req.Layer, nil
	case !layers[req.Layer]:
		return "", &model.RuleRefused{
			Msg:  textSaid(b.names, fmt.Sprintf("the rulebook has no layer %q", req.Layer)),
			Hint: "give --layer a layer of tags.jsonl: " + names,
		}
	case len(said) > 0:
		return "", &model.RuleRefused{
			Msg:  textSaid(b.names, fmt.Sprintf("the part %q is in the layer %s, not %s", req.Part, strings.Join(said, ", "), req.Layer)),
			Hint: "leave --layer out, or give it the part's layer",
		}
	}
	return req.Layer, nil
}

// newRuleArgv is the command that asks for req, with --layer where layer says
// one.
func newRuleArgv(req model.NewStoredRule, layer string) []string {
	argv := []string{"gragas", "rule", "new", "--concern", req.Part + "." + req.Concern, "--statement", req.Statement, "--strength", string(req.Strength)}
	for _, ref := range req.Sources {
		argv = append(argv, "--source", ref)
	}
	if layer != "" {
		argv = append(argv, "--layer", layer)
	}
	return argv
}

// impliedLayers is the layers part's tag implies, in the order of their names.
func (b *ruleStoreBook) impliedLayers(part string, layers map[string]bool) ([]string, error) {
	out := []string{}
	r := jsonl.NewReader(bytes.NewReader(b.file(ruleStoreRelations)))
	for {
		row := map[string]any{}
		err := r.Next(&row)
		if errors.Is(err, io.EOF) {
			slices.Sort(out)
			return slices.Compact(out), nil
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", ruleStoreRelations, err)
		}
		if to, ok := row["related_tag_id"].(string); ok && row["tag_id"] == part && row["relation"] == "implies" && layers[to] {
			out = append(out, to)
		}
	}
}
