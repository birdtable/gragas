package contract_test

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// Risk: the contract steps and the explorer goes on reading the number before,
// so it drops the fields the new one adds.
func TestTheExplorersContractNumberIsTheContractsOwn(t *testing.T) {
	t.Parallel()
	const src = "../../../explorer/packages/contract/src/"
	major, minor, _ := strings.Cut(model.ContractVersion, ".")
	written, err := os.ReadFile(src + "version.gen.ts")
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("export const CURRENT_MAJOR = %s;\nexport const CURRENT_MINOR = %s;\n", major, minor)
	if !strings.Contains(string(written), want) {
		t.Errorf("version.gen.ts does not hold contract %s; run task gen:\n%s", model.ContractVersion, written)
	}
	reader, err := os.ReadFile(src + "parse.ts")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(reader), `from "./version.gen.js";`) || strings.Contains(string(reader), "const CURRENT_") {
		t.Error("parse.ts does not take the contract's number from version.gen.js alone")
	}
}
