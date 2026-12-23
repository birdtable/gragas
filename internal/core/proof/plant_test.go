package proof_test

import (
	"bytes"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// Parts of a token a secret scan flags, joined only here at run time, so this
// file holds no whole token. awsKey is the shape of an AWS access key id, the
// stand-in for a scanner's rule: CI's secrets scan holds the real rules over
// every tracked file, and the scanner pair's own prove run holds that its
// joined token is flagged.
var awsKey = regexp.MustCompile(`AKIA[0-9A-Z]{16}`)

func awsParts() []string { return []string{"AKIA", "IOSF", "ODNN", "7EXA", "MPLE"} }

func planted() proof.Pair {
	p := pairOne()
	p.Bad.Data = []byte("key = \"@@plant:" + strings.Join(awsParts(), "|") + "@@\"\n")
	return p
}

func TestAPlantedTokenIsJoinedInThePlacedCopyAlone(t *testing.T) {
	t.Parallel()
	p := planted()
	template := bytes.Clone(p.Bad.Data)
	if awsKey.Match(template) {
		t.Fatalf("the committed template %q matches the token's rule", template)
	}
	for _, part := range awsParts() {
		if awsKey.MatchString(part) {
			t.Fatalf("the part %q matches the token's rule alone", part)
		}
	}
	pl, err := proof.Place(nil, p, bind("k", 1, "src/x.go"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := pl.Bad[len(pl.Bad)-1].Data; !awsKey.Match(got) || string(got) != "key = \"AKIAIOSFODNN7EXAMPLE\"\n" {
		t.Errorf("the placed bad example is %q, want the token joined", got)
	}
	if got := pl.Good[len(pl.Good)-1].Data; string(got) != "package ok\n" {
		t.Errorf("the placed good example is %q, want it as it was", got)
	}
	if !bytes.Equal(p.Bad.Data, template) {
		t.Errorf("Place changed the pair's own bytes to %q", p.Bad.Data)
	}
}

func TestATemplateKeepsItsDigestAndItsBytesWhenLoaded(t *testing.T) {
	t.Parallel()
	tmpl := string(planted().Bad.Data)
	tree := treeOf(map[string]string{"pairs/a.b.1/1/good.go": "g", "pairs/a.b.1/1/bad.go": tmpl})
	got, err := proof.LoadPairs(nil, tree, fileNames(), "r", []model.Rule{rule("a.b.1", 1, bind("k", 1, "x.go"))})
	if err != nil || len(got.Findings) != 0 || len(got.Pairs) != 1 {
		t.Fatalf("LoadPairs = %+v, %v; want the one pair and no finding", got, err)
	}
	if string(got.Pairs[0].Bad.Data) != tmpl || awsKey.Match(got.Pairs[0].Bad.Data) {
		t.Errorf("a loaded pair holds %q, want the template as committed", got.Pairs[0].Bad.Data)
	}
	other := treeOf(map[string]string{"pairs/a.b.1/1/good.go": "g", "pairs/a.b.1/1/bad.go": strings.Replace(tmpl, "7EXA", "7EXB", 1)})
	again, _ := proof.LoadPairs(nil, other, fileNames(), "r", []model.Rule{rule("a.b.1", 1, bind("k", 1, "x.go"))})
	if len(again.Pairs) != 1 || again.Pairs[0].Digest == got.Pairs[0].Digest {
		t.Error("a changed part left the pair's digest as it was")
	}
}

func TestAnExampleWithNoMarkerIsPlacedAsItIs(t *testing.T) {
	t.Parallel()
	for _, data := range []string{"", "package ok\n", "a @@ b @@plan: c @ plant:x\n", "@@plan:x@@"} {
		p := pairOne()
		p.Good.Data, p.Bad.Data = []byte(data), []byte(data)
		pl, err := proof.Place(nil, p, bind("k", 1, "x.go"), nil)
		if err != nil || string(pl.Good[0].Data) != data || string(pl.Bad[0].Data) != data {
			t.Errorf("Place of %q = %+v, %v; want it as it is", data, pl, err)
		}
	}
}

func TestSeveralMarkersAreEachJoined(t *testing.T) {
	t.Parallel()
	p := pairOne()
	p.Bad.Data = []byte("a=@@plant:x|y@@ b=@@plant:z@@\n")
	pl, err := proof.Place(nil, p, bind("k", 1, "x.go"), nil)
	if err != nil || string(pl.Bad[0].Data) != "a=xy b=z\n" {
		t.Errorf("Place = %q, %v; want a=xy b=z", pl.Bad, err)
	}
}

// Each is a marker that does not parse: it is refused by Place and is a
// finding of LoadPairs that leaves the pair out, never passed through raw.
func malformed() map[string]string {
	return map[string]string{
		"unclosed":      "@@plant:ab|cd\n",
		"empty":         "@@plant:@@",
		"empty part":    "@@plant:ab||cd@@",
		"leading bar":   "@@plant:|ab@@",
		"trailing bar":  "@@plant:ab|@@",
		"three closing": "@@plant:ab@@@",
		"a lone at":     "@@plant:a@b@@",
		"a tab":         "@@plant:a\tb@@",
		"a newline":     "@@plant:ab\ncd@@",
		"non ascii":     "@@plant:é@@",
		"nested":        "@@plant:ab@@plant:cd@@@@",
		"a space a NUL": "@@plant:a b\x00c@@",
	}
}

func TestAMalformedMarkerIsRefusedByPlace(t *testing.T) {
	t.Parallel()
	for name, data := range malformed() {
		p := pairOne()
		p.Bad.Data = []byte(data)
		if _, err := proof.Place(nil, p, bind("k", 1, "x.go"), nil); !errors.Is(err, proof.ErrPlant) {
			t.Errorf("%s: Place err = %v, want ErrPlant", name, err)
		}
	}
}

func TestAMalformedMarkerIsAFindingAndThePairIsNotWhole(t *testing.T) {
	t.Parallel()
	for name, data := range malformed() {
		tree := treeOf(map[string]string{"pairs/a.b.1/1/good.go": "g", "pairs/a.b.1/1/bad.go": data})
		got, err := proof.LoadPairs(nil, tree, fileNames(), "r", []model.Rule{rule("a.b.1", 1, bind("k", 1, "x.go"))})
		if err != nil || len(got.Pairs) != 0 {
			t.Errorf("%s: LoadPairs = %+v, %v; want no pair", name, got, err)
			continue
		}
		found := strings.Join(msgs(got), "\n")
		if !strings.Contains(found, "bad.go") || !strings.Contains(found, "plant marker") {
			t.Errorf("%s: findings %q, want one naming bad.go and the plant marker", name, found)
		}
	}
}
