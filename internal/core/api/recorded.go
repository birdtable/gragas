package coreapi

// SaidPath is path, or any words that stand where one does in a line that says
// what a run writes, with each login in it hidden (sayNoLogin): as the line is
// shown, and as the run's record holds it.
func SaidPath(path string) string { return sayNoLogin(path) }

// loginCommand stands for a kept command that holds a login. A command is a line
// a person may type again, so none is shown with a word of it hidden.
const loginCommand = "a command not shown, as it holds a login"

// saidCommand is command, as a journal or a history keeps it, as an answer says
// it.
func saidCommand(command string) string {
	if sayNoLogin(command) != command {
		return loginCommand
	}
	return command
}
