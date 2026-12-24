---
id: explorer-iframe-build-entry
type: reason
status: current
as-of: 2026-12-24
ruled-by: the maintainers
---

# The explorer's iframe is a second build entry

The iframe is a second build entry of `standalone`, and `element` takes a `view` attribute naming any of the eleven rulebook views.

## Why

A page opened from disk and a page framed by a site need different builds. The standalone one holds its whole script in one piece, while the iframe loads each view as it is asked for and reads its data over HTTP. One build choosing between them by a switch would carry both kinds of code. With an entry for each, each has its own composition file, which is what arch.ports.13 asks. A host picks what to show with the `view` attribute.

## What was weighed instead

- One build with a runtime or build-time flag. The code still ships, or the flag is read at run time.
- A React package beside the element. It would give two mounts for the same views.

## Rules it serves

arch.ports.13, arch.ports.8, ts.modules.4
