package model_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestEachFieldOfARuleTellsTwoRulesApart: every field of a rule, and of what a
// rule holds, is changed one at a time, so a field added to model.Rule and not
// compared is red here.
func TestEachFieldOfARuleTellsTwoRulesApart(t *testing.T) {
	t.Parallel()
	// these are for showing, or mark what the release did with a binding
	alike := []string{".From", ".Bindings.Taken"}
	var whole model.Rule
	fill(reflect.ValueOf(&whole).Elem(), "", "")
	fields := fill(reflect.ValueOf(&model.Rule{}).Elem(), "", "")
	for _, at := range fields {
		var changed model.Rule
		fill(reflect.ValueOf(&changed).Elem(), "", at)
		if got := model.SameRule(whole, changed); got != slices.Contains(alike, at) {
			t.Errorf("two rules that differ in %s: one rule is %v", at, got)
		}
	}
	var again model.Rule
	fill(reflect.ValueOf(&again).Elem(), "", "")
	if !model.SameRule(whole, again) {
		t.Error("two rules filled alike are not one rule")
	}
}

// TestAValueIsTheSameOnlyWithItsType: a binding's values are compared with
// their types, and a value of a kind no rulebook holds is the same as nothing.
func TestAValueIsTheSameOnlyWithItsType(t *testing.T) {
	t.Parallel()
	of := func(v any) model.Rule {
		return model.Rule{Bindings: []model.Binding{{Value: v}}}
	}
	nested := func() any { return map[string]any{"a": []any{int64(2), "2", true, nil}} }
	if !model.SameRule(of(nested()), of(nested())) {
		t.Error("two values read alike are not the same")
	}
	for _, pair := range [][2]any{
		{int64(2), float64(2)}, {int64(2), "2"}, {nil, ""}, {[]any{int64(1)}, []any{int64(2)}},
		{map[string]any{"a": nil}, map[string]any{"b": nil}}, {struct{}{}, struct{}{}},
	} {
		if model.SameRule(of(pair[0]), of(pair[1])) {
			t.Errorf("%#v and %#v are the same value", pair[0], pair[1])
		}
	}
}

// fill gives each field of v a value, but the field at the path left out, and
// answers the paths it met.
func fill(v reflect.Value, path, left string) []string {
	switch v.Kind() {
	case reflect.Struct:
		var met []string
		for field, f := range v.Fields() {
			at := path + "." + field.Name
			met = append(met, at)
			if at != left {
				met = append(met, fill(f, at, left)...)
			}
		}
		return met
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		return fill(v.Elem(), path, left)
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		return fill(v.Index(0), path, left)
	case reflect.Map:
		v.Set(reflect.MakeMap(v.Type()))
		v.SetMapIndex(reflect.ValueOf("k"), reflect.ValueOf("x"))
	case reflect.Interface:
		v.Set(reflect.ValueOf("x"))
	case reflect.String:
		v.SetString("x")
	case reflect.Int:
		v.SetInt(1)
	case reflect.Bool:
		v.SetBool(true)
	default:
		panic("fill: a kind no rule held: " + v.Kind().String() + " at " + path)
	}
	return nil
}
