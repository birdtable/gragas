package proof_test

import (
	"fmt"
	"os"
	"path"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/digest"
)

// judgedAs is Judging and the digest of the files it was last answered for.
const judgedAs = "judging-1 75ed7394f35469363d7446ebe5da98f6a6710fce7f27008e975c775140791937"

// TestAChangeToHowAVerdictIsJudgedIsAnswered holds Judging to the sources that
// decide a verdict. A forgotten raise would read an old cell as current, so
// each change to them is answered here. Risk: a proof made by other judging
// read as today's.
func TestAChangeToHowAVerdictIsJudgedIsAnswered(t *testing.T) {
	t.Parallel()
	h := digest.New()
	for _, j := range judged() {
		files := []string{j.path}
		if !strings.HasSuffix(j.path, ".go") {
			entries, err := os.ReadDir(path.Join("../..", j.path))
			if err != nil {
				t.Fatal(err)
			}
			files = files[:0]
			for _, e := range entries {
				name := e.Name()
				if strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") && path.Join(j.path, name) != "core/proof/judging.go" {
					files = append(files, path.Join(j.path, name))
				}
			}
		}
		for _, file := range files {
			data, err := os.ReadFile(path.Join("../..", file))
			if err != nil {
				t.Fatal(err)
			}
			text := strings.ReplaceAll(string(data), "\r\n", "\n")
			fmt.Fprintf(h, "%s %d\n%s", file, len(text), text)
		}
	}
	if got := proof.Judging + " " + digest.HexOf(h); got != judgedAs {
		t.Errorf("how a verdict is judged changed. Raise proof.Judging if a verdict could change, else write the new digest down: judgedAs = %q", got)
	}
}

// judged is what decides a verdict, below internal/, and why each is listed. A
// folder is every Go file in it that is no test.
func judged() []struct{ path, why string } {
	return []struct{ path, why string }{
		{"core/proof", "places the cases, reads what a run found of them and gives the cell its word"},
		{"core/plugins", "reads back what a plugin answers and turns it into findings"},
		{"host/plugin", "calls the plugin and reads its answer"},
		{"host/sandbox", "decides what a tool can reach while it judges"},
		{"host/tool", "runs the tool and reads its output and exit"},
		{"core/api/prove_jobs.go", "builds the jobs: what is proven, at which level and with which files"},
	}
}
