package pinned

// FolderOf is folderOf, for the tests of ReleasesVar's value: the variable
// itself is the run's, and a test that set it would hold every other test of
// the package to it.
func FolderOf(root, set string) (string, error) { return folderOf(root, set) }
