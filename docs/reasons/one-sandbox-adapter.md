---
id: one-sandbox-adapter
type: reason
status: current
as-of: 2026-12-22
ruled-by: the maintainers
---

# The sandboxed level has one adapter, the process library's network block

The Sandbox port keeps two levels, isolated and sandboxed. The sandboxed level has one adapter, over the `sandbox` package of go-proc, and the setting `sandbox` holds `none` or `netblock`. The container runtime, the user-namespace program and the macOS sandbox program that the settings could name are dropped.

- **What is gone:** the values `container`, `userns` and `macos` of `sandbox` and the options table of each, the same three keys of `programs`, and the `container` and `sandbox` tables of the tools file. They are removed, not retired: each is refused at its file and line as any unknown value or key is, and nothing reads the old shape.
- **What stays:** `sandbox` names an implementation and takes its options in a table named after it, so a second adapter can be added later without a change of shape.
- **What the level promises:** the network closed to the tool, and its files held to the folders it is granted. Where the system gives no such block, the level is missing and the step is not run.
- **What it does not add:** a memory limit of its own. A run behind the block is held to a limit as an isolated run is, by the system or after the run, and only where one is set. [The architecture](../architecture.md) says what holds on each system.

## Why

No command ever ran one of the three. They were read, checked and never used, so a person could write `sandbox: container`, have it accepted, and still get "sandbox missing" at every sandboxed step.

The block does what the level is for with nothing to install. It is part of the program, it is set on the process that becomes the tool, and it needs no privilege, no daemon and no image. It is the same call on every system, and the start check proves it on the machine before a tool runs behind it.

A container asks for more trust than it gives here. Its runtime is one more program to find, to check for its owner and to keep current, and its image is a second copy of the tools the tested set already pins, so a proof would speak of the image's tool and not of the one the project runs.

## What was weighed instead

- **A container adapter beside the block.** It could cap memory for the whole run on more hosts. It costs a runtime, an image and its digest on every machine that proves a rulebook, and on macOS and Windows a virtual machine as well.
- **A user-namespace program on Linux.** It needs a second program, and a kernel or a security module that lets an account without privilege make a user namespace, which several distributions refuse. The block needs neither.
- **The macOS sandbox program named by a setting.** The process library already runs the system's own, and a path in the settings would let that file name another program in its place.
- **Keeping the keys as reserved.** A key that is accepted and does nothing tells its reader a guard is there when none is.

## Rules it serves

cli.config.11 (a setting with several implementations names one), cli.config.2 (an unknown key is refused), arch.ports.1 (one port, its adapters behind it)
