package coreapi_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
)

// TestExplainAnswersSeveralRulesAsItAnswersEachAlone: each row of one call for
// several ids is the row the id gets alone, in the order asked, and one id no
// rule holds refuses the whole call by name.
func TestExplainAnswersSeveralRulesAsItAnswersEachAlone(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w, root := completed(t)
	alone, err := coreapi.ExplainRule(ctx, w.Ports(), root, "go.errors.1", coreapi.ExplainAsk{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := coreapi.ExplainRules(ctx, w.Ports(), root, []string{"go.errors.1", "go.errors.1"}, coreapi.ExplainAsk{})
	if err != nil {
		t.Fatal(err)
	}
	want := alone.Rules[0]
	want.Asked = "go.errors.1"
	if got.Asked != "go.errors.1 go.errors.1" || len(got.Rules) != 2 || !reflect.DeepEqual(got.Rules[0], want) || !reflect.DeepEqual(got.Rules[1], want) {
		t.Errorf("explained %+v, want two rows of %+v", got, want)
	}
	got, err = coreapi.ExplainRules(ctx, w.Ports(), root, []string{"go.errors.1", "go.nothing.9"}, coreapi.ExplainAsk{})
	unknown, ok := errors.AsType[*coreapi.UnknownRule](err)
	if !ok || unknown.Asked != "go.nothing.9" || len(got.Rules) != 0 {
		t.Errorf("got %+v, err %v, want an UnknownRule of go.nothing.9 and no row", got, err)
	}
}
