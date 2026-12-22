---
type: reference
status: current
as-of: 2026-12-22
---

# The lines init prints

`gragas init` in a project ends with lines for you to place. gragas does not write them into your hooks, your CI or your agent's file.

| Where | The line |
| --- | --- |
| the pre-commit hook | `gragas check` |
| the pre-push hook | `gragas check` |
| one step of your CI | `gragas check` |
| AGENTS.md | a line that points the agent at `gragas status` and `gragas explain <path>` |
| `.gitignore` | `.gragas/state.json` |

For a tool that has an adapter on this machine, `gragas init` also prints the line that takes the preset into the tool's config, and the line that installs the tool.

The state file holds facts of one machine, such as the last fetch, so keep it out of version control.
