# Contributing

Tasks run through go-task (`task --list` lists them; `task tools` builds it into `.tools/bin` first).

If your account's umask leaves a folder it makes writable by its group (002 with a group of your own), `gragas` refuses your settings file and prints a `chmod go-w` line for the first folder above it that your group can write, `~/.config` usually. Run that line, then the next one if a second run names another folder (`docs/settings.md`).

Agents and people follow the same rules.

A change to `hooks/` needs the gate lead's ruling, and `gate/hooks.allow`, the allowlist of its files by name and sha256, changes in the same pull request: the push is red on a hook the list does not hold as it is.

Step-by-step guides for adding a rule, a part, a tool or a language will live in `docs/contributing/` as those flows are built.
