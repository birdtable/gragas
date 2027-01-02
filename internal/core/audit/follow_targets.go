package audit

// GateTargets answers the follower for a task or make target: the Taskfile of
// in, and the Makefile read by read.
func GateTargets(in TierInput, read MakeRead) func(tool, name string) (Target, string) {
	var tasks func(string) (Target, string)
	return func(tool, name string) (Target, string) {
		if tool == "make" {
			return makeTarget(read, name)
		}
		if tasks == nil {
			tasks = TaskTargets(in)
		}
		return tasks(name)
	}
}
