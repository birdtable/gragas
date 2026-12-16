# Contributing

Tasks run through go-task (`task --list` lists them; `task tools` builds it into `.tools/bin` first).

Arm a clone once with `task hooks`; `task armed` says whether it is armed, and it is armed again after main changes a hook or the hatch pin. The pre-commit hook runs the commit tier. The pre-push hook runs `task pre-push`, the tier that looks at what leaves the machine. GitHub runs the full test run on a pull request and on a push to main or to a `red/` branch, and on no other push. Before a push, run the standing by-name set of whole-tree list tests, the one list in `docs/checks.md` under "The standing by-name set".

If your account's umask leaves a folder it makes writable by its group (002 with a group of your own), `gragas` refuses your settings file and prints a `chmod go-w` line for the first folder above it that your group can write, `~/.config` usually. Run that line, then the next one if a second run names another folder (`docs/settings.md`).

Agents and people follow the same rules.

A change to `hooks/` needs the gate's review, and `gate/hooks.allow`, the allowlist of its files by name and sha256, changes in the same pull request: the push is red on a hook the list does not hold as it is.

A change to `.hatch-exempt`, the root list of files the leak checks leave out by blob id, is a change to the gate and needs the gate's security review in the same pull request. An entry is one line, `<blob id> <path>`, with no pattern and no folder. Its blob is read in pieces against hatch's `patterns.json` and the names scan before the entry is written, the pull request says so, and the entry lands on main before the push that brings the blob, since hatch reads the list from the base ref alone. Main refuses a direct push while the file exists.

A change to `.hatch-exempt-email`, the root list of exact lines the email class of the leak checks lets pass, is a change to the gate and needs the gate's security review in the same pull request. An entry is one line, `<sha256> <path>`: the sha256 of one line's bytes, without its line ending, and the exact path that holds it. Only that line at that path passes the email class; any edit to the line, or the same line in another file, is read as usual, and the other public-text classes, the names scan and the secrets scan read it as before. hatch reads the list from the base ref, and an entry a push adds or changes counts from the push after it lands on main, never in its own push, so the entry lands on main before the push that brings the line; the pushed list is still read and refused if malformed, and the leak report names entries by number alone, so the review of the pull request is what holds them. Main refuses a direct push while the file exists.