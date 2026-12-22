package main

import (
	"io/fs"
	"strings"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/port"
)

// standinCopy is the program's assets with a stand-in for the built explorer,
// made for the version the crash child is stamped with: a test build embeds
// the placeholder alone, and gragas explorer writes only a built copy.
type standinCopy struct {
	port.Assets
	files map[string]string
}

// Read answers the stand-in below explorer/, and the program's assets else.
func (c standinCopy) Read(p string) ([]byte, error) {
	if !strings.HasPrefix(p, "explorer/") {
		return c.Assets.Read(p)
	}
	if data, ok := c.files[p]; ok {
		return []byte(data), nil
	}
	return nil, fs.ErrNotExist
}

// withStandinCopy is a with a stand-in copy of the three packagings: a page
// and one script for two of them, the standalone page with its empty blocks of
// rows and report, and the element's one script.
func withStandinCopy(a port.Assets, version string) standinCopy {
	c := standinCopy{Assets: a, files: map[string]string{}}
	var packagings []string
	var tree strings.Builder
	type made struct{ path, data string }
	page := func(html string) []made { return []made{{"explorer.js", "1;\n"}, {"index.html", html}} }
	for _, p := range []struct {
		name  string
		files []made
	}{
		{"element", []made{{"gragas-element.js", "2;\n"}}},
		{"embed", page("<p>frame</p>\n")},
		{"standalone", page(`<p>one</p><script type="application/json" data-file="rows.json"></script>` +
			`<script type="application/json" data-file="report.json"></script>` + "\n")},
	} {
		var files []string
		for _, f := range p.files {
			sum := coreapi.RenderingDigest([]byte(f.data))
			c.files["explorer/"+p.name+"/"+f.path] = f.data
			tree.WriteString(sum + "  " + p.name + "/" + f.path + "\n")
			files = append(files, `{"path":"`+f.path+`","digest":"`+sum+`"}`)
		}
		packagings = append(packagings, `{"name":"`+p.name+`","files":[`+strings.Join(files, ",")+`]}`)
	}
	c.files["explorer/manifest.json"] = `{"version":"` + version + `","digest":"` +
		coreapi.RenderingDigest([]byte(tree.String())) + `","packagings":[` + strings.Join(packagings, ",") + `]}`
	return c
}
