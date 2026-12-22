---
id: archive-test-helper
type: reason
status: current
as-of: 2026-12-09
ruled-by: the maintainers
---

# Test files build archives through one helper

The archive row in `gate/shared.yaml` allows `internal/repo/archivetest` beside its owner to import archive/tar and compress/gzip, and the row's reprieve for test files is gone.

A test of a reader needs an archive to feed it, a tar with a link, a name that climbs or a header that claims too many bytes, and building one takes the same few calls in every file. Until now each test file imported the packages itself, which the row spared as a stop-gap. `archivetest.TarGz` builds a gzipped tar from entries, and a test file names no archive package at all. The package is test support, in the gate-tests layer, imported from test files only, and it holds no reader: nothing in a product reads an archive through it.

Test files of the owner and of the packages the row already allows keep their own imports, as every file of those packages does.

## Rules it serves

arch.shared.8
