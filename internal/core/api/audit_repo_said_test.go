package coreapi_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
)

// TestACountsFindingSaysNoLoginAndNoListedName: what a linter's config holds
// is written by a finding with no login and no listed name, the name behind an
// escape too. Risk: the finding of a new exclusion prints them.
func TestACountsFindingSaysNoLoginAndNoListedName(t *testing.T) {
	t.Parallel()
	a := adoptAudit(t, map[string]string{".golangci.yml": "linters: {}\n"}, map[string]string{".golangci.yml": "linters:\n" +
		"  exclusions:\n    generated: \"x\\tzorbquux\"\n    paths:\n      - https://bob:zq@example.com/x\n" +
		"    paths-except: [\"x\\tzorbquux\"]\n    rules:\n      - path: \"x\\tzorbquux\"\n" +
		"      - source: https://bob:zq@example.com/x\n      - {password: zq1x}\n"})
	// with no pin to adopt at, the loosening rows count too
	a.Names, a.Pin = listOf(t, "zorbquux"), ""
	got := fmt.Sprintf("%+v", coreapi.CheckRepo(context.Background(), a))
	if !strings.Contains(got, "new linter exclusion") || !strings.Contains(got, "new loosening") {
		t.Fatalf("the counts did not run: %s", got)
	}
	if strings.Contains(got, "bob:zq") || strings.Contains(got, "zorbquux") || strings.Contains(got, "zq1x") {
		t.Errorf("said: %s", got)
	}
}
