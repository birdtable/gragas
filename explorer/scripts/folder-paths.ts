// Finds the building machine's folders in the files of an archive. A build can
// spell them out, in a comment that names a module or in its own notes, and an
// archive that is published shows them to everyone.

// plain writes a path or a text one way: forward slashes (an escaped backslash
// in a string is one too), no letter case, since Windows holds neither apart.
function plain(text: string): string {
  return text.replaceAll(/\\+/g, "/").toLowerCase();
}

// needle is what a folder looks like inside a longer path. A path relative to
// another folder of the drive ends in it without the drive's letter. A folder
// one step from the root is refused, since its name is in many honest texts.
function needle(folder: string): string {
  const path = plain(folder)
    .replace(/^[a-z]:/, "")
    .replace(/\/+$/, "");
  if (!/^\/[^/]+\/[^/]/.test(path))
    throw new Error(
      `${JSON.stringify(folder)} is too near the root to look for in an archive`,
    );
  return `${path}/`;
}

// folderPaths names each file that holds the path of something in one of the
// folders, with the first line that does.
export function folderPaths(
  files: ReadonlyMap<string, Buffer>,
  folders: readonly string[],
): string[] {
  const needles = folders.map(needle);
  return [...files].flatMap(([file, data]) => {
    const line = plain(data.toString("utf8"))
      .split("\n")
      .findIndex((text) => needles.some((at) => text.includes(at)));
    return line === -1 ? [] : [`${file}:${String(line + 1)}`];
  });
}
