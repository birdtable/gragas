---
id: release-unpacked-from-git-archive
type: reason
status: current
as-of: 2026-12-29
ruled-by: the maintainers
---

# A release is unpacked from git archive's tar, in host/git

The archive row in `gate/shared.json` allows `internal/host/git` beside its owner to import the archive/tar package.

A fetch of a pinned release used to read each file of the tag's tree as one blob. go-gitrun holds a blob read to the 4 MiB a listing may print, and rulebook release 1.0.0 carries a plugin module of 6.8 MB, so a release is now read as one tar of its commit from go-gitrun's Archive, a stream verb with no ceiling of its own since go-gitrun 0.14.0. The tar is written to a file of the fetch's work folder and read from there, so memory does not grow with it. It is held to 320 MiB: the 256 MiB a release may hold, and 64 MiB for the tar's headers and padding. A rulebook with its plugin modules is some 150 MiB, and each plugin adds some 7 MB.

The repository the tar is made in is gragas's own, and its own attributes file turns every conversion off. So a file comes out as the tag's tree has it, whatever line end or encoding the release's `.gitattributes` asks of a work tree, and whatever line end the system writes.

The tar is held fail-closed before and while it is read:

- A tree whose `.gitattributes` names `export-ignore` or `export-subst`, set, unset or in a macro, is refused before anything is unpacked, naming the attribute and the file, since either makes git archive write a tree other than the tag's.
- Each entry must be a folder or a regular file. A link of either kind, a device or a fifo is refused. git's pax header of the commit is read past.
- Each name goes through go-files' `confine.Local`, so an absolute name or a `..` is refused. Each file is written by `confine.Open`, which follows no link.
- Each file must be in the tag's listing, at the listed size and mode, once. A listed file the tar leaves out is refused.
- Once the files are placed, git names the object of each from its bytes on disk. A file whose object is not the listed one is refused, and nothing is put in the cache.

After the unpacking, the release's tree is summed and held to the fingerprint the project's lock holds, or for a release with no lock entry the one its tag states or a person types. None of those is read through the archive path at the time of the fetch, so a fault there cannot also write the hash it is held to.

## What was weighed instead

- Reading each file of the tag's tree as one blob. go-gitrun holds a blob read to the 4 MiB a listing may print, and a release carries a larger file.
- Asking go-gitrun for a change. The stream verb is the one meant for a large output.

## Rules it serves

arch.shared.8
