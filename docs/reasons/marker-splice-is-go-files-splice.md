---
id: marker-splice-is-go-files-splice
type: reason
status: current
as-of: 2026-12-28
ruled-by: the maintainers
---

# The marker-splice row goes: the splice between two marker lines is go-files'

The marker-splice row in `gate/shared.json` is removed, with the export it named, `Splice` of `internal/rendered`.

go-files' `splice` package replaces the lines between two marker lines of a text, and the two packages of gragas that write such a block, `internal/cli/root` and `internal/dev/layers`, call it. gragas keeps no body of its own, so there is no owner here for a row to name. Which packages may import go-files' `splice` is a row of `layers.yaml`, and the lint file holds every other package to it.

The row banned no primitive, so removing it lets nothing in.

## What was weighed instead

- Keeping the row with `internal/dev/layers` as its owner and go-files' `Splice` as the shared export. The instruction block would then send whoever needs a splice to an export that renders a lint table.

## Rules it serves

arch.shared.8
