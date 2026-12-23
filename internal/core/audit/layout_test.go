package audit

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

func results(rs []SetResult) string {
	var b strings.Builder
	for i, r := range rs {
		b.WriteString(strconv.Itoa(i) + ": folders " + strconv.Itoa(r.Folders) + ", unjudged " + strconv.Itoa(r.Unjudged))
		for _, f := range r.Findings {
			b.WriteString("; " + f.File + " " + f.Missing)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func TestAFolderSetIsJudgedByTheFilesThatStand(t *testing.T) {
	t.Parallel()
	files := []string{"svc/a/api.go", "svc/a/README.md", "svc/b/api.go", "svc/b/x/y.go"}
	for claim, tc := range map[string]struct {
		sets []model.FolderSet
		t    Standing
		want string
	}{
		"each matched folder lacks what it does not hold": {
			sets: []model.FolderSet{{In: "svc/*", Holds: []string{"api.go", "README.md"}}},
			want: "0: folders 2, unjudged 0; svc/b the folder lacks README.md\n",
		},
		"only allows no other name, a folder's among them": {
			sets: []model.FolderSet{{In: "svc/b", Holds: []string{"api.go"}, Only: true}},
			want: "0: folders 1, unjudged 0; svc/b/x x is not in the folder's set\n",
		},
		"one set adds nothing to what another's only allows": {
			sets: []model.FolderSet{{In: "svc/a", Holds: []string{"api.go"}, Only: true}, {In: "svc/a", Holds: []string{"README.md"}}},
			want: "0: folders 1, unjudged 0; svc/a/README.md README.md is not in the folder's set\n1: folders 1, unjudged 0\n",
		},
		"names are compared byte for byte": {
			sets: []model.FolderSet{{In: "svc/a", Holds: []string{"Readme.md"}}},
			want: "0: folders 1, unjudged 0; svc/a the folder lacks Readme.md\n",
		},
		"a glob that matches no folder holds nothing": {
			sets: []model.FolderSet{{In: "lib/*", Holds: []string{"a"}}},
			want: "0: folders 0, unjudged 0\n",
		},
		"a folder with a file not seen there is not judged": {
			sets: []model.FolderSet{{In: "svc/*", Holds: []string{"README.md"}}},
			t:    Standing{Files: files, Unsure: []string{"svc/b/README.md"}},
			want: "0: folders 2, unjudged 1\n",
		},
		"a submodule the glob matches is not judged": {
			sets: []model.FolderSet{{In: "mod/*", Holds: []string{"a"}}},
			t:    Standing{Files: files, Submodules: []string{"mod/sub"}},
			want: "0: folders 1, unjudged 1\n",
		},
		"a folder holds a submodule by its name": {
			sets: []model.FolderSet{{In: "mod", Holds: []string{"sub"}, Only: true}},
			t:    Standing{Files: files, Submodules: []string{"mod/sub"}},
			want: "0: folders 1, unjudged 0\n",
		},
	} {
		in := tc.t
		if in.Files == nil {
			in.Files = files
		}
		got, err := CheckFolders(tc.sets, in, func(n string) string { return n })
		if err != nil || results(got) != tc.want {
			t.Errorf("%s: %v\n%s want\n%s", claim, err, results(got), tc.want)
		}
	}
}

func TestAFullFolderGivesBoundedFindingsAndSaysHowManyMore(t *testing.T) {
	t.Parallel()
	var files []string
	for i := range maxSetFindings + 5 {
		files = append(files, "d/f"+strconv.Itoa(i))
	}
	got, err := CheckFolders([]model.FolderSet{{In: "d", Holds: []string{"f0"}, Only: true}}, Standing{Files: files}, strings.ToUpper)
	if err != nil || len(got[0].Findings) != maxSetFindings || got[0].LeftOut != 4 {
		t.Errorf("%v: %d findings, %d left out", err, len(got[0].Findings), got[0].LeftOut)
	}
	if _, err := CheckFolders(make([]model.FolderSet, MaxFolderSets+1), Standing{}, nil); err == nil {
		t.Error("too many sets are taken")
	}
}

func TestAFileSetIsRefusedBeforeItIsMatched(t *testing.T) {
	t.Parallel()
	for claim, tc := range map[string]struct {
		set     model.FolderSet
		refused bool
	}{
		"a plain set stands":                 {set: model.FolderSet{In: "svc/*", Holds: []string{"a.go"}}},
		"a glob that climbs is refused":      {set: model.FolderSet{In: "../x", Holds: []string{"a"}}, refused: true},
		"a glob from a root is refused":      {set: model.FolderSet{In: "/x", Holds: []string{"a"}}, refused: true},
		"a long glob is refused":             {set: model.FolderSet{In: strings.Repeat("a", maxGlobBytes+1), Holds: []string{"a"}}, refused: true},
		"many ** parts are refused":          {set: model.FolderSet{In: "**/a/**/a/**/a/**", Holds: []string{"a"}}, refused: true},
		"no name is refused":                 {set: model.FolderSet{In: "x"}, refused: true},
		"a name with a slash is refused":     {set: model.FolderSet{In: "x", Holds: []string{"a/b"}}, refused: true},
		"a name with a backslash is refused": {set: model.FolderSet{In: "x", Holds: []string{"a" + string(rune(92)) + "b"}}, refused: true},
		"a name of two dots is refused":      {set: model.FolderSet{In: "x", Holds: []string{".."}}, refused: true},
		"a name with a control is refused":   {set: model.FolderSet{In: "x", Holds: []string{"a\n"}}, refused: true},
		"too many names are refused":         {set: model.FolderSet{In: "x", Holds: slices.Repeat([]string{"a"}, maxSetNames+1)}, refused: true},
	} {
		if err := JudgedSet(tc.set); (err != nil) != tc.refused {
			t.Errorf("%s: %v", claim, err)
		}
	}
}

// TestEachCapOfAFileSetTakesItsOwnNumberAndNotOneMore holds each cap at the
// cap and one over.
//
// boundary: maxGlobBytes
// boundary: maxAnyFolders
// boundary: maxSetNames
// boundary: maxSetFindings
// boundary: MaxFolderSets
func TestEachCapOfAFileSetTakesItsOwnNumberAndNotOneMore(t *testing.T) {
	t.Parallel()
	deep := func(n int) string { return strings.TrimSuffix(strings.Repeat("**/a/", n), "/") }
	for claim, tc := range map[string]struct{ at, over model.FolderSet }{
		"the bytes of a glob": {
			at:   model.FolderSet{In: strings.Repeat("a", maxGlobBytes), Holds: []string{"a"}},
			over: model.FolderSet{In: strings.Repeat("a", maxGlobBytes+1), Holds: []string{"a"}},
		},
		"the ** parts of a glob": {
			at:   model.FolderSet{In: deep(maxAnyFolders), Holds: []string{"a"}},
			over: model.FolderSet{In: deep(maxAnyFolders + 1), Holds: []string{"a"}},
		},
		"the names of a set": {
			at:   model.FolderSet{In: "x", Holds: slices.Repeat([]string{"a"}, maxSetNames)},
			over: model.FolderSet{In: "x", Holds: slices.Repeat([]string{"a"}, maxSetNames+1)},
		},
	} {
		if err := JudgedSet(tc.at); err != nil {
			t.Errorf("%s at the cap: %v", claim, err)
		}
		if err := JudgedSet(tc.over); err == nil {
			t.Errorf("%s one over the cap: taken", claim)
		}
	}
	for n, left := range map[int]int{maxSetFindings: 0, maxSetFindings + 1: 1} {
		var holds []string
		for i := range n {
			holds = append(holds, "f"+strconv.Itoa(i))
		}
		got, err := CheckFolders([]model.FolderSet{{In: "d", Holds: holds}}, Standing{Files: []string{"d/x"}}, strings.ToUpper)
		if err != nil || len(got[0].Findings) != maxSetFindings || got[0].LeftOut != left {
			t.Errorf("%d findings of one set: %v %+v", n, err, got)
		}
	}
	for n, refused := range map[int]bool{MaxFolderSets: false, MaxFolderSets + 1: true} {
		sets := slices.Repeat([]model.FolderSet{{In: "d", Holds: []string{"a"}}}, n)
		if _, err := CheckFolders(sets, Standing{}, nil); (err != nil) != refused {
			t.Errorf("%d sets: %v", n, err)
		}
	}
}
