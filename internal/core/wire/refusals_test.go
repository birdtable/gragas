package wire

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// listed is a refused response at path /entries/0 saying m, holding the items
// written in items.
func listed(code, items string) []byte {
	return []byte(`{"error":{"code":"` + code + `","message":"m","path":"/entries/0","refusals":[` + items + `]}}`)
}

func item(path, message string) string {
	return fmt.Sprintf(`{"path":%q,"message":%q}`, path, message)
}

// TestARefusalListReachesTheCallerAsItWasSent: every refusal of a preset, in
// the plugin's own order.
func TestARefusalListReachesTheCallerAsItWasSent(t *testing.T) {
	t.Parallel()
	_, err := codec(t).DecodePreset(listed("refused", item("/entries/0", "m")+","+item("/mark", "b")+","+item("/entries/2", "a")), "")
	var r *plugin.CallError
	want := []plugin.Refusal{{Path: "/entries/0", Message: "m"}, {Path: "/mark", Message: "b"}, {Path: "/entries/2", Message: "a"}}
	if !errors.As(err, &r) || !slices.Equal(r.Refusals, want) || r.Path != "/entries/0" || r.Message != "m" {
		t.Fatalf("got %T %v", err, err)
	}
}

// TestABrokenRefusalListIsABrokenAnswer (fail closed).
func TestABrokenRefusalListIsABrokenAnswer(t *testing.T) {
	t.Parallel()
	first := item("/entries/0", "m")
	for name, data := range map[string][]byte{
		"no item":                   listed("refused", ""),
		"another message first":     listed("refused", item("/entries/0", "n")),
		"another path first":        listed("refused", item("/entries/1", "m")),
		"a code that is no refusal": listed("bug", first),
		"101 items":                 listed("refused", first+strings.Repeat(","+first, 100)),
		"a path that is none":       listed("refused", first+","+item("entries", "a")),
		"an empty message":          listed("refused", first+","+item("/mark", "")),
		"a message too long":        listed("refused", first+","+item("/mark", strings.Repeat("a", 2049))),
		"an item with no path":      listed("refused", first+`,{"message":"a"}`),
	} {
		_, err := codec(t).DecodePreset(data, "")
		if _, ok := errors.AsType[*plugin.AnswerError](err); !ok {
			t.Errorf("%s: %T %v, want an *plugin.AnswerError", name, err, err)
		}
	}
	// only a preset answers a list
	_, err := codec(t).DecodePlan(listed("refused", first), 0, grantsOf())
	if _, ok := errors.AsType[*plugin.AnswerError](err); !ok {
		t.Errorf("a plan's list: %T %v, want an *plugin.AnswerError", err, err)
	}
}
