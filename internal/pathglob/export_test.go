package pathglob

// MatchBy is Match of a path below the root, by the matcher a test gives.
func MatchBy(glob, path string, try func(pattern, name string) (bool, error)) bool {
	return match(glob, path, try)
}
