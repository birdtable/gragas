package coreapi

import (
	"io/fs"

	"github.com/birdtable/gragas/internal/model"
)

// unreadCIFiles are where the CI systems gragas does not read keep their
// pipelines, at the repository's root.
func unreadCIFiles() []string {
	return []string{".gitlab-ci.yml", ".circleci/config.yml", "azure-pipelines.yml", "Jenkinsfile", "bitbucket-pipelines.yml", ".buildkite"}
}

// unreadCI is the first of unreadCIFiles that is there, "" where none is.
func unreadCI(repo fs.FS) string {
	for _, file := range unreadCIFiles() {
		if _, err := fs.Stat(repo, file); err == nil {
			return file
		}
	}
	return ""
}

// unfollowed says that whether CI runs u's tool was not checked, as gragas
// cannot follow file, and what of the merge base was not read, if any.
func unfollowed(mask func(string) string, u unheld, file, why string, out model.ProjectCheck) model.ProjectCheck {
	out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "whether CI runs " + mask(u.tool) + ", which holds " + joinRules(u.open) + ", was not checked: gragas cannot follow " + file})
	if why != "" {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "whether a step ran " + mask(u.tool) + " at the merge base was not checked: " + mask(why)})
	}
	return out
}
