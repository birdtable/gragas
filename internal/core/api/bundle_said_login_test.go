package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// saysAWord is a Schema whose one problem of a parsed document is a login,
// said as it is told to.
type saysAWord struct{ port.Schema }

func (saysAWord) CheckParsed(_ string, _ any, say func(string) string) []model.Problem {
	word := "https://bob:zq@example.com/x"
	if say != nil {
		word = say(word)
	}
	return []model.Problem{{Msg: word}}
}

// TestABadBundlesErrorDoesNotSayALogin: the finding a refused bundle hands on
// says no login of it, over the parsed way.
func TestABadBundlesErrorDoesNotSayALogin(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.SeedAssets(map[string]string{contract.SchemaDir + "/v2/document-bundle.schema.json": `{}`})
	data := []byte("{\n  \"contract\": \"" + contract.Current().String() + "\"\n}\n")
	parsed, err := ordered.ParseStrict(data)
	if err != nil {
		t.Fatal(err)
	}
	_, err = contract.ReadBundle(data, contract.Schemas{Check: saysAWord{}, Files: w.Ports().Assets, Parsed: parsed})
	if err == nil {
		t.Fatal("the bundle is read")
	}
	said := pinned{role: "parent", rulebook: "r", version: "1.0.0"}.badBundle(err).Error()
	if strings.Contains(said, "bob") || !strings.Contains(said, "not shown") {
		t.Errorf("badBundle = %s", said)
	}
}
