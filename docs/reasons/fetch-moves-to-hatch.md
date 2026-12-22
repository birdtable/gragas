---
id: fetch-moves-to-hatch
type: reason
status: current
as-of: 2026-12-14
ruled-by: the maintainers
---

# A pinned tool is fetched by hatch, and the fetch row's owner is the test helper

`gragas-dev fetch` and the release-tool path of `gragas-dev tools-check` are gone. Every member of the Taskfile fetches and checks the release programs `tools.yaml` pins through `hatch tools fetch` and `hatch tools check`, which hold the same pins (the sha256 of the archive and of the program per platform, https on every redirect, a 256 MiB cap, a regular-file member, one row per id) and more (the program must run and must not be a link). No pinned archive names its entries `./<member>`, the one form `gragas-dev` also took, so nothing is lost.

With `FetchHTTPS` deleted, nothing of this tree downloads. The fetch row in `gate/shared.yaml` keeps net/http denied everywhere, and its owner is now `internal/repo/nettest`, the one package whose test-only helper names net/http's values for the tests that serve a loopback server. The row's `allow` for `nettest` goes, an owner's own files being exempt, and so does the archive row's allowance for `cmd/gragas-dev`: archive/tar, archive/zip and compress are reached by no dev program now.

## Rules it serves

arch.shared.8
