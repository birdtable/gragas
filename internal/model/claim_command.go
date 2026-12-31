package model

// ClaimCommand is the command one claim tries its examples with, as verify
// approve shows it for a person's yes. The texts are as the files and the
// machine give them, listed names hidden; who prints one escapes it.
type ClaimCommand struct {
	Rule      RuleID `json:"rule"`
	Statement string `json:"statement"`
	// Tool and ToolRule are the tool the claim names and that tool's rule.
	Tool     string `json:"tool"`
	ToolRule string `json:"tool_rule"`
	// Try is the command, the program's name and each argument.
	Try []string `json:"try"`
	// In are the folders the claim holds in, Files the files its tool reads.
	In    []string `json:"in"`
	Files []string `json:"files"`
	// Project is the folder of the pin, by its path with every link followed.
	Project string `json:"project"`
	// Program is where the command's program lies, every link followed; ""
	// where it was not found.
	Program string `json:"program"`
	// Examples are the rule's whole example pairs.
	Examples int `json:"examples"`
	// Digest is what an approval of this command records; "" where none can be
	// given, and Why says why.
	Digest Digest `json:"digest"`
	Why    string `json:"why,omitempty"`
	// Approved is true where this machine holds a yes to Digest.
	Approved bool `json:"approved"`
}

// TryCommand is one run of a claim's command over one example.
type TryCommand struct {
	// Root is the project's root, which the run reads nothing of.
	Root Root
	// Name is the command's first word, as messages name it, and Program the
	// file found for it.
	Name, Program string
	// Args are the words after the first, the example's path in its place.
	Args []string
	// Scratch is the folder the run is in, prepared sandboxed.
	Scratch Scratch
}
