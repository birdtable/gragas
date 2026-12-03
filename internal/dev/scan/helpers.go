package scan

// plantGit is git's arguments with the stand-in of gate/standins.txt as the
// committer, and no signing.
func plantGit(args ...string) []string {
	return append([]string{"-c", "user.name=alex", "-c", "user.email=alex@example.com", "-c", "commit.gpgsign=false"}, args...)
}

// plantStart is the steps every plant repository starts with: its init on
// branch, then its own config turning off git's gc and maintenance runs,
// which could detach and hold a step's output after git ends.
func plantStart(branch string) []plantStep {
	return []plantStep{
		gitStep("init", "--quiet", "--initial-branch="+branch, "."),
		gitStep("config", "gc.auto", "0"),
		gitStep("config", "maintenance.auto", "false"),
		gitStep("config", "gc.autoDetach", "false"),
	}
}

// firstLine is the first line of b, for a message.
func firstLine(b []byte) string {
	s := string(b)
	for i, c := range s {
		if c == '\n' {
			return s[:i]
		}
	}
	return s
}
