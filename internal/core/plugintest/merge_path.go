package plugintest

import (
	"context"
	"maps"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// mergePaths is the part of C9 that holds a plugin whose manifest names a merge
// to refusing a project file at any path but merge.file's, where the engine
// sends it. Each merge case that sends a project file and is answered ok is
// sent again with that file at merge.project's path, and must end refused. A
// merge with no such case has proven nothing and fails.
func (j *judged) mergePaths(ctx context.Context, e Engine, raw Raw, cases []Case, o canon.Object) {
	merge, ok := o["merge"].(canon.Object)
	if !ok {
		return
	}
	other := text(merge["project"])
	if other == text(merge["file"]) {
		other = "other-" + other
	}
	asked := 0
	for _, c := range cases {
		r, ok := sendsProject(c)
		if !ok {
			continue
		}
		asked++
		req, err := e.Encode(moved(r, other))
		if err != nil {
			j.fail(9, c, "the engine does not send the request with the project file at %s: %v", plugin.Shown(other), err)
			continue
		}
		out, err := raw.Raw(ctx, req)
		if err != nil {
			j.fail(9, c, "with the project file at %s the call did not end with exit code 0: %v", plugin.Shown(other), err)
			continue
		}
		if got, ok := response(out); !ok || got.Error == nil || got.Error.Code != plugin.CodeRefused {
			j.fail(9, c, "a project file sent at %s, not at %s, the path of merge.file, was not refused", plugin.Shown(other), plugin.Shown(text(merge["file"])))
		}
	}
	if asked == 0 {
		j.what[9] = append(j.what[9], "the manifest names a merge and no merge case sends a project file and is answered ok, so nothing shows that one at another path is refused")
	}
}

// sendsProject is c's request, where c is a merge case that passed C6, sends a
// project file and saves an ok answer.
func sendsProject(c Case) (plugin.Request, bool) {
	var r plugin.Request
	if c.Missing != "" || checkRequest(c) != nil {
		return r, false
	}
	v, err := canon.Decode(c.Request)
	if err != nil || r.FromCanon(v) != nil || r.Op != plugin.OpMerge {
		return r, false
	}
	files, ok := r.Body["project"].(canon.Array)
	saved, read := response(c.Response)
	return r, ok && len(files) > 0 && read && saved.Error == nil
}

// moved is r with each of its project files at path.
func moved(r plugin.Request, path string) plugin.Request {
	files, ok := r.Body["project"].(canon.Array)
	if !ok {
		return r
	}
	at := make(canon.Array, len(files))
	for i, f := range files {
		at[i] = f
		if o, ok := f.(canon.Object); ok {
			o = maps.Clone(o)
			o["path"] = canon.String(path)
			at[i] = o
		}
	}
	r.Body = maps.Clone(r.Body)
	r.Body["project"] = at
	return r
}

// response reads doc as a response, and says whether it is one.
func response(doc []byte) (plugin.Response, bool) {
	var r plugin.Response
	v, err := canon.Decode(doc)
	return r, err == nil && r.FromCanon(v) == nil
}
