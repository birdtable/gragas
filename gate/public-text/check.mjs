// check.mjs: the public-text check, run by .github/workflows/public-text.yml on a pull request of a
// public repository. It reads the text the pull request would publish:
//
//   - the lines its diff adds, and the paths of the files it adds, changes or renames;
//   - its branch name, its title and its body, and in Actions every earlier title and every
//     earlier revision of the body, which GitHub keeps public in the pull request's history;
//   - the message, author and committer of every commit from the merge base to the head, and each
//     one's own patch, read as the diff is: a line a later commit removes is still public on the
//     commit that added it. A merge's patch is its own lines alone (git's remerge diff), so what
//     a merge of the base brings in, public already, is not read again;
//
// and matches each line against the classes of patterns.json, and, when given gitleaks, has gitleaks
// look for secrets in the same text. A hit is printed as its place (a file and line, the title, a line
// of the body, or a commit and line) and its class, never as the text it matched, so the log doesn't
// publish that text a second time. Exit 0 when nothing is hit, 1 when something is, and 2 when the
// check could not run, in which case nothing was checked.
//
//   node check.mjs --patterns <patterns.json> --repo <clone> [--gitleaks <gitleaks binary>] [--exceptions <exceptions.json>]
//                  [--names-list <plain list>]
//   node check.mjs --patterns <patterns.json> --texts <texts.json>
//
// --texts is a reader for another check (gragas's push check), which hands it the texts it would
// publish: <texts.json> is a list of one or more entries, [{"place": "...", "text": "..."}], and each
// text is read line by line with scan, as the title and body are. One line is printed per hit,
// `<place>, line <n>: <class>, <what>`, never the text it matched; a place that itself holds text of a
// class is printed as `entry <n>'s place`, and is a hit of its own. Exit 0 when nothing is hit, 1 when
// something is, and 2 for a usage, parse or patterns error: a file that is not JSON, not a list, an
// empty list, or an entry with no place or no text, a place that holds a line break or another
// control character, a place that starts with :: (a workflow command, in Actions), and a place that holds
// ##[ anywhere (the runner's older command form, which it finds anywhere in a line). It reads no
// clone, no pull request and no names list, so --repo, --gitleaks, --exceptions and --names-list are
// each refused beside it (2), and in Actions it reads no event and no token: main decides --texts
// before it reads the pull request's revisions. A place is printed as given, and neither gitleaks nor
// the names list reads it, so the caller builds places that hold nothing private.
//
// --names-list is the private names list, plain: one regular expression a line, `#` comments and blanks
// ignored, matched without case, the format `hatch leak --names-list-env` and the fleet's names helper read.
// A `^` in it is read as no word character before here, and a `$` as none after here (readAnchors). A line that is
// refused is named by its number and by why, and never by its text; in Actions the message has neither (namesRefused).
// `hatch leak` reads a push's patches and refuses (exit 2) a commit that adds a large binary, so this file
// reads the list itself: every tracked file of the head whole, binaries included, from git's objects and never
// from a checked-out tree, every path, the title, the body, every earlier revision and each commit's author,
// committer and message. A line of text is read as it stands and with its codes decoded, and once more when a mark in
// them is repeated (decoded). A binary file is read as it stands, and a match under 5 characters in it counts by what
// stands around it (inText). The names list's result is one line, namesLine, and exit 1. A list that cannot be read,
// one that is no plain list, or a file of the head that cannot be read, is exit 2: nothing was checked.
//
// --exceptions names the recorded exceptions (exceptions.json beside this file, in birdtable/ci, never
// a file of the pull request's repository): a file of one repository at one sha256 whose content
// lines are not read, for the repository GITHUB_REPOSITORY names, as the file is at the commit that
// adds its lines. Its path is still read, and any other byte of the file changes its sha256 and voids
// the exception.
//
// In Actions it reads the pull request from the event's file, GITHUB_EVENT_PATH, and its earlier
// titles and body revisions from GitHub's GraphQL API, with the job's own token, GITHUB_TOKEN, which
// needs no permission beyond reading the pull request; anywhere else, from BASE_SHA and HEAD_SHA
// (full shas), PR_TITLE and PR_BODY, with no earlier revision. GITHUB_EVENT_NAME, when set, must be
// pull_request. It runs no code from the pull request: git reads the clone, and nothing in it is
// executed.
import { execFileSync, spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import { appendFileSync, closeSync, fstatSync, mkdirSync, mkdtempSync, openSync, readFileSync, readSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

// load reads patterns.json's text into its classes, and refuses a file it cannot read whole.
export function load(text) {
  const doc = JSON.parse(text);
  if (doc.version !== 1 || !Array.isArray(doc.classes) || doc.classes.length === 0) {
    throw new Error("patterns: want version 1 and at least one class");
  }
  const names = new Set();
  return doc.classes.map((c) => {
    if (typeof c.name !== "string" || !/^[a-z][a-z-]*$/.test(c.name) || names.has(c.name)) {
      throw new Error("patterns: every class has a distinct name of lower-case letters and -");
    }
    names.add(c.name);
    if (typeof c.what !== "string" || typeof c.pattern !== "string") {
      throw new Error(`patterns: class ${c.name} wants what and pattern`);
    }
    const flags = c.flags ?? "";
    if (!/^[imsu]*$/.test(flags)) throw new Error(`patterns: class ${c.name}: flags may hold only i, m, s and u`);
    const allow = c.allow ?? [];
    if (!Array.isArray(allow) || allow.some((a) => typeof a !== "string")) {
      throw new Error(`patterns: class ${c.name}: allow is a list of expressions`);
    }
    const group = c.allowGroup ?? 0;
    if (!Number.isInteger(group) || group < 0) throw new Error(`patterns: class ${c.name}: allowGroup is a group number`);
    // allowLine holds whole lines, each written anchored at both ends and matched with case: a line
    // one matches has no hit of this class. Each is wrapped in ^(?:...)$ too, so no alternative of
    // it can match part of a line.
    const allowLine = c.allowLine ?? [];
    if (!Array.isArray(allowLine) || allowLine.some((a) => typeof a !== "string" || !/^\^.*[^\\]\$$/.test(a))) {
      throw new Error(`patterns: class ${c.name}: allowLine is a list of expressions anchored by ^ and $`);
    }
    // binaryLine is allowLine for the lines a diff adds to a file git calls binary, and for no other
    // text: not a text file's line, a path, the branch name, the title, the body, a revision, a
    // commit's message or identities, or a --texts entry.
    const binaryLine = c.binaryLine ?? [];
    if (!Array.isArray(binaryLine) || binaryLine.some((a) => typeof a !== "string" || !/^\^.*[^\\]\$$/.test(a))) {
      throw new Error(`patterns: class ${c.name}: binaryLine is a list of expressions anchored by ^ and $`);
    }
    return {
      name: c.name,
      what: c.what,
      re: new RegExp(c.pattern, flags + "g"),
      allow: allow.map((a) => new RegExp(a, "i")),
      allowLine: allowLine.map((a) => new RegExp(`^(?:${a})$`)),
      binaryLine: binaryLine.map((a) => new RegExp(`^(?:${a})$`)),
      group,
    };
  });
}

// loadExceptions reads exceptions.json's text: the recorded exceptions, each one a file of one repository
// at one content. An exception holds the repository (owner/name, as GITHUB_REPOSITORY names it), the
// path, the sha256 of the file's bytes and a reason, all four, and is read for that repository, that
// path and those bytes together: a change of one byte of the file is a different sha256, so it voids the
// exception and the file is read again. It refuses a file it cannot read whole.
export function loadExceptions(text) {
  const doc = JSON.parse(text);
  if (doc.version !== 1 || !Array.isArray(doc.exceptions)) throw new Error("exceptions: want version 1 and a list of exceptions");
  const seen = new Set();
  return doc.exceptions.map((e) => {
    const ok = (k, re) => typeof e?.[k] === "string" && re.test(e[k]);
    if (!ok("repo", /^[\w.-]+\/[\w.-]+$/)) throw new Error("exceptions: every exception names its repo as owner/name");
    if (!ok("path", /^[^\0\n\\]+$/) || e.path.startsWith("/") || e.path.split("/").some((p) => p === "" || p === "." || p === "..")) {
      throw new Error("exceptions: every exception names its path as a plain path of the repository");
    }
    if (!ok("sha256", /^[0-9a-f]{64}$/)) throw new Error("exceptions: every exception names its file's sha256, 64 lower-case hex digits");
    if (!ok("reason", /\S/)) throw new Error("exceptions: every exception gives its reason");
    const key = `${e.repo}\0${e.path}\0${e.sha256}`;
    if (seen.has(key)) throw new Error("exceptions: an exception is recorded twice");
    seen.add(key);
    return { repo: e.repo, path: e.path, sha256: e.sha256, reason: e.reason };
  });
}

// scan is the hits in text, one per match: its 1-based line and its class. binary is true for the
// lines a diff adds to a file git calls binary alone, where each class's binaryLine applies too.
export function scan(classes, text, binary = false) {
  const out = [];
  (text ?? "").split("\n").forEach((raw, i) => {
    const line = raw.replace(/\r$/, "");
    for (const c of classes) {
      if (c.allowLine.some((a) => a.test(line))) continue;
      if (binary && c.binaryLine.some((a) => a.test(line))) continue;
      for (const m of line.matchAll(c.re)) {
        const part = m[c.group] ?? "";
        if (c.allow.some((a) => a.test(part))) continue;
        out.push({ line: i + 1, cls: c });
      }
    }
  });
  return out;
}

// unquote reads a path as git writes it in a diff header: bare, or in double quotes with C escapes.
export function unquote(p) {
  if (!p.startsWith('"')) return p;
  const bytes = [];
  const body = p.slice(1, -1);
  for (let i = 0; i < body.length; i++) {
    const ch = body[i];
    if (ch !== "\\") {
      bytes.push(...Buffer.from(ch, "utf8"));
      continue;
    }
    const next = body[++i];
    if (/[0-7]/.test(next)) {
      bytes.push(parseInt(body.slice(i, i + 3), 8));
      i += 2;
    } else {
      bytes.push({ n: 10, t: 9, r: 13, a: 7, b: 8, f: 12, v: 11 }[next] ?? next.charCodeAt(0));
    }
  }
  return Buffer.from(bytes).toString("utf8");
}

// scanDiff is the hits in a diff written with --unified=0: in the lines it adds, each at its line in
// the new file, and in the paths it adds, changes or renames to. binary is the paths (new paths) git
// calls binary, binaryPaths's: their added lines are read with each class's binaryLine.
export function scanDiff(classes, diff, binary = new Set()) {
  const files = []; // the paths, in the diff's order
  const hits = []; // {file, line, cls}, line 0 for the path itself
  const added = []; // {file, line, text}: each path and added line, in order, for gitleaks
  let file = -1;
  let next = 0; // the new file's line the next added line is at
  let olds = 0; // the removed lines still to come in this hunk
  let news = 0; // the added lines still to come in this hunk
  const begin = (path) => {
    if (file !== -1 && files[file] === path) return;
    files.push(path);
    file = files.length - 1;
    added.push({ file, line: 0, text: path });
    for (const h of scan(classes, path)) hits.push({ file, line: 0, cls: h.cls });
  };
  for (const raw of diff.split("\n")) {
    // Inside a hunk, a line is read by its first character alone, so an added line that starts
    // with ++ or a removed one that starts with -- is never read as a header.
    if (olds + news > 0) {
      if (raw.startsWith("+") && news > 0) {
        const bin = binary.has(files[file]);
        added.push({ file, line: next, text: raw.slice(1), binary: bin });
        for (const h of scan(classes, raw.slice(1), bin)) hits.push({ file, line: next, cls: h.cls });
        next++;
        news--;
      } else if (raw.startsWith("-") && olds > 0) {
        olds--;
      } else if (!raw.startsWith("\\")) {
        throw new Error("the diff has a hunk shorter than its header says");
      }
      continue;
    }
    if (raw.startsWith("diff --git ")) {
      file = -1;
    } else if (raw.startsWith("rename to ")) {
      begin(unquote(raw.slice("rename to ".length)));
    } else if (raw.startsWith("+++ ")) {
      const p = unquote(raw.slice(4));
      if (p !== "/dev/null") begin(p.replace(/^b\//, ""));
    } else if (raw.startsWith("@@ ")) {
      const m = raw.match(/^@@ -\d+(?:,(\d+))? \+(\d+)(?:,(\d+))? @@/);
      if (!m) throw new Error("the diff has a hunk header this check cannot read");
      olds = m[1] === undefined ? 1 : Number(m[1]);
      next = Number(m[2]);
      news = m[3] === undefined ? 1 : Number(m[3]);
    }
  }
  return { files, hits, added };
}

// binaryPaths is the paths a diff's --numstat -z calls binary, "-" added and "-" removed: the new
// path of a rename. Each record is "<added>\t<removed>\t<path>\0", or for a rename
// "<added>\t<removed>\t\0<old>\0<new>\0".
export function binaryPaths(numstat) {
  const out = new Set();
  const parts = numstat.split("\0");
  for (let i = 0; i < parts.length; i++) {
    const rec = parts[i].replace(/^\n+/, "");
    if (rec === "") continue;
    const m = rec.match(/^(-|\d+)\t(-|\d+)\t([\s\S]*)$/);
    if (!m) throw new Error("the diff's numstat has a line this check cannot read");
    let path = m[3];
    if (path === "") {
      path = parts[i + 2];
      i += 2;
      if (!path) throw new Error("the diff's numstat has a rename with no new path");
    }
    if (m[1] === "-" && m[2] === "-") out.add(path);
  }
  return out;
}

// The flags of every numstat the check reads, beside the diff of the same revisions: the same rename
// detection, so the paths are the diff's, and the attributes of the empty tree, so a pull request's
// own .gitattributes cannot call a text file binary. git's own test then decides: a NUL in the
// file's first 8000 bytes. The empty tree's id is asked of git in run, never written here:
// forty hex digits read as a token to gitleaks, and a sha256 repository's empty tree has another id.
const numstatFlags = ["--no-color", "--no-ext-diff", "--no-textconv", "-M", "--numstat", "-z"];

// leakInputs is what gitleaks is given for entries, the paths and added lines of a diff that scanDiff
// read, whose paths are files: gitleaks-testdata.toml for the lines added to a file at testdataPath,
// gitleaks-gosum.toml for the lines added to a file at gosumPath, and secrets-rules.toml for every
// path and every other line. name is the name of a file by its index, for an input gitleaks fails on:
// its number, never its path, which may be what a hit is about.
function leakInputs(files, entries, name) {
  // The entries go to gitleaks one to a line, so a finding's line is the index of what it found in.
  // Each file goes on its own: a rule's keyword in one file never arms it on another's lines.
  const eachFile = (list) => {
    const by = new Map();
    for (const a of list) {
      if (!by.has(a.file)) by.set(a.file, []);
      by.get(a.file).push(a);
    }
    return [...by.values()];
  };
  const testdata = (a) => a.line > 0 && testdataPath.test(files[a.file]);
  const gosum = (a) => a.line > 0 && gosumPath.test(files[a.file]);
  const runs = [
    { config: gitleaksConfig, lines: entries.filter((a) => !testdata(a) && !gosum(a)) },
    { config: gitleaksTestdataConfig, lines: entries.filter(testdata) },
    { config: gitleaksGosumConfig, lines: entries.filter(gosum) },
  ];
  // Each line ends in a newline, the last one too. gitleaks gives an allowlist whose regexTarget
  // is line the text from the newline before the match to the newline after it; a last line with
  // no newline after it would be given as the whole input, which no one-line allowance matches.
  return runs.flatMap((r) => eachFile(r.lines).map((lines) => ({ config: r.config, lines, text: lines.map((a) => `${a.text}\n`).join(""), name: name(lines[0].file) })));
}

// findings is the hits in entries: patterns.json's classes in each one's text, and what gitleaks found
// in inputs, which leakInputs made of the same entries and gitleaks has read. Each hit is {file, line,
// cls, what}, at its entry's file and line, line 0 for a path.
function findings(classes, entries, inputs) {
  const out = [];
  for (const a of entries) {
    for (const h of scan(classes, a.text, a.binary === true)) out.push({ file: a.file, line: a.line, cls: h.cls.name, what: h.cls.what });
  }
  for (const { lines, found } of inputs) {
    for (const f of found) {
      const a = lines[f.StartLine - 1];
      if (!a) throw new Error("gitleaks reported a line past the end of the diff");
      out.push({ file: a.file, line: a.line, cls: "secret", what: secret(f) });
    }
  }
  return out;
}

// The names list's result is one line, this one.
export const namesLine = "::error title=public-text names::the private names list refuses this pull request; run `hatch leak` on your own machine to see where";
const secret = (f) => `a secret (gitleaks rule ${f.RuleID})`;

// The flags of every diff the check reads, the head diff and each commit's patch alike. --text: a
// file git calls binary is read line by line like any other, so its content and its path are
// checked. Without it, git prints one line saying the files differ, and nothing to scan.
const diffFlags = ["--text", "--no-color", "--no-ext-diff", "--unified=0", "-M"];

// A time as GitHub writes one, the only text of a revision's that a hit's place holds.
const stamp = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?Z$/;

// readRevisions is the pull request's earlier revisions as run takes them, {title, body}, each a list
// of {at, text}: a title as it was before it was renamed at at, and the body as it was edited at at.
// Anything else is refused, so a revision that could not be read is never one read as clean.
export function readRevisions(v) {
  const list = (k) => {
    const l = v?.[k];
    if (!Array.isArray(l) || l.some((e) => typeof e?.text !== "string" || typeof e.at !== "string" || !stamp.test(e.at))) {
      throw new Error(`the pull request's earlier ${k}s are not a list of texts and times`);
    }
    return l;
  };
  return { title: list("title"), body: list("body") };
}

// The GraphQL queries fetchRevisions pages through, by the pull request's connection each reads.
const revisionQueries = {
  userContentEdits:
    "query($id: ID!, $after: String) { node(id: $id) { ... on PullRequest { userContentEdits(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes { editedAt deletedAt diff } } } } }",
  timelineItems:
    "query($id: ID!, $after: String) { node(id: $id) { ... on PullRequest { timelineItems(first: 100, after: $after, itemTypes: [RENAMED_TITLE_EVENT]) { pageInfo { hasNextPage endCursor } nodes { ... on RenamedTitleEvent { createdAt previousTitle } } } } } }",
};

// fetchRevisions reads the pull request of the event's file, GITHUB_EVENT_PATH, from GitHub's GraphQL
// API (GITHUB_GRAPHQL_URL) with the token GITHUB_TOKEN: the body's every revision that GitHub keeps
// (userContentEdits, whose diff is the whole body as edited), and the title before each rename
// (RenamedTitleEvent). A revision whose owner deleted it from the history is not public, and is left
// out; an edit with a null diff and a time is refused, and its time named (a revision GitHub will not
// serve is unread text, and never passed): its owner deletes it from the history, and it is then left out;
// a body edit with a diff
// that is neither text nor null, or a rename with no earlier title or time, is one that could not be
// read, and throws. get is fetch, or a stand-in. Any failure throws, so a history
// that could not be read is never read as an empty one; nothing it read is ever in what it throws.
//
// It takes the token: env's GITHUB_TOKEN is deleted before anything else is done, read or refused, so
// that, given process.env, no git or gitleaks this check starts after it holds the token.
export async function fetchRevisions(env, get = fetch) {
  const token = env.GITHUB_TOKEN;
  delete env.GITHUB_TOKEN;
  if (!env.GITHUB_EVENT_PATH) throw new Error("GITHUB_EVENT_PATH is not set");
  const id = JSON.parse(readFileSync(env.GITHUB_EVENT_PATH, "utf8")).pull_request?.node_id;
  if (typeof id !== "string" || !/^[A-Za-z0-9_=-]+$/.test(id)) throw new Error("the event names no pull request's node");
  if (!token) throw new Error("GITHUB_TOKEN is not set, so the pull request's earlier revisions cannot be read");
  const url = env.GITHUB_GRAPHQL_URL || "https://api.github.com/graphql";
  if (!url.startsWith("https://")) throw new Error("GITHUB_GRAPHQL_URL is not an https url");
  const all = async (field) => {
    const nodes = [];
    let after = null;
    for (let i = 0; i < 100; i++) {
      const r = await get(url, {
        method: "POST",
        headers: { authorization: `bearer ${token}`, "content-type": "application/json", "user-agent": "public-text" },
        body: JSON.stringify({ query: revisionQueries[field], variables: { id, after } }),
      });
      if (!r.ok) throw new Error(`GitHub's GraphQL API answered ${r.status} for the pull request's ${field}`);
      const doc = await r.json();
      if (Array.isArray(doc?.errors) && doc.errors.length > 0) {
        throw new Error(`GitHub's GraphQL API answered an error for the pull request's ${field}: ${String(doc.errors[0]?.type ?? "no type")}`);
      }
      const page = doc?.data?.node?.[field];
      if (!Array.isArray(page?.nodes) || typeof page.pageInfo?.hasNextPage !== "boolean") {
        throw new Error(`GitHub's GraphQL API answered no ${field} for the pull request`);
      }
      nodes.push(...page.nodes);
      if (!page.pageInfo.hasNextPage) return nodes;
      after = page.pageInfo.endCursor;
      if (typeof after !== "string") throw new Error(`GitHub's GraphQL API answered a page of ${field} with no cursor`);
    }
    throw new Error(`the pull request has more than 100 pages of ${field}`);
  };
  const body = [];
  for (const n of await all("userContentEdits")) {
    if (n && n.deletedAt != null) continue;
    // An edit GitHub answers with a null diff and a time may hold text this check cannot read, and
    // nothing shows that it does not, so it is refused, as before. The line names its time (a
    // timestamp as GitHub writes one, and nothing else of what was read) and the way out: the owner
    // deletes that revision from the body's history, which sets deletedAt, and the check skips it.
    if (n && n.diff === null && typeof n.editedAt === "string" && /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ$/.test(n.editedAt)) {
      throw new Error(`GitHub's GraphQL API would not serve the body edit of ${n.editedAt}: delete that revision from the pull request body's edit history (the body's "edited" menu, "Delete revision"), then run the check again`);
    }
    if (typeof n?.diff !== "string") throw new Error("GitHub's GraphQL API answered a body edit that is not deleted and has no diff");
    body.push({ at: n.editedAt, text: n.diff });
  }
  const title = [];
  for (const n of await all("timelineItems")) {
    if (typeof n?.previousTitle !== "string" || typeof n.createdAt !== "string") {
      throw new Error("GitHub's GraphQL API answered a title rename with no earlier title or no time");
    }
    title.push({ at: n.createdAt, text: n.previousTitle });
  }
  return readRevisions({ title, body });
}

// escape writes a value into a workflow command, as GitHub reads one.
const escape = (s, prop) => {
  let out = String(s).replace(/%/g, "%25").replace(/\r/g, "%0D").replace(/\n/g, "%0A");
  if (prop) out = out.replace(/:/g, "%3A").replace(/,/g, "%2C");
  return out;
};

// The gitleaks configs beside this file. secrets-rules.toml is gitleaks's own rules, for every line but
// those below. gitleaks-testdata.toml is the same rules and one allowlist entry, for the lines a pull
// request adds to a file whose path is testdataPath: a golangci-lint plugin's recorded JSON.
// gitleaks-gosum.toml is the same rules and one allowlist entry, for the lines a pull request adds to
// a file whose path is gosumPath: a Go checksum file, go.sum or go.work.sum in any folder, or a tool's
// .sum file in tools/. gitleaks is given text under a number or on its stdin and sees no path, so the
// path is decided here, from git's diff; gitleaks's own paths allowlist for go.sum never matches.
const gitleaksConfig = join(dirname(fileURLToPath(import.meta.url)), "secrets-rules.toml");
const gitleaksTestdataConfig = join(dirname(fileURLToPath(import.meta.url)), "gitleaks-testdata.toml");
const gitleaksGosumConfig = join(dirname(fileURLToPath(import.meta.url)), "gitleaks-gosum.toml");
export const testdataPath = /^plugins\/golangci-lint\/[^/]+\/testdata\/.+\.json$/;
export const gosumPath = /(?:^|\/)go\.(?:work\.)?sum$|^tools\/[^/]+\.sum$/;

// pinSha is the commit of a line that pins an action or a reusable workflow, and nothing else of the
// line: a pin is public, and gitleaks's sourcegraph-access-token reads any 40 hex digits as a token.
const pinSha = /^([ \t]*(?:-[ \t]*)?uses:[ \t]*[\w.-]+\/[\w.-]+(?:\/[\w./-]+)?@)[0-9a-f]{40}\b/gm;

// gitleaksPiece is the most bytes gitleaks reads of a file at once: defaultBufferSize in the pinned
// version's sources/file.go. A longer file is cut there, or up to 25,000 bytes on, at an empty line if
// there is one, and a secret across a cut is not found. The number is gitleaks's, not this check's: a
// test goes red when the pinned gitleaks cuts a file of this size.
export const gitleaksPiece = 100_000;

// gitleaks has the gitleaks binary scan every one of inputs, {text, config, name}, its pinned commits
// masked, and sets each one's found to the findings of its JSON report, by line. It is started once for
// each config, over a folder that holds each input as a file named by its number: a start costs far more
// than the text it reads, and a pull request of many commits has thousands of inputs. An input longer
// than gitleaksPiece is given alone on a start's stdin, so a file in the folder is always read in one
// piece: nothing in it lies across a cut, and one file's keyword never arms a rule on another's lines.
//
// The text is never given as a clone to scan, because gitleaks honours a .gitleaksignore inside a
// folder it scans, which the pull request could add; here a file's name is only ever a number. Each
// start has a new folder of its own, outside the clone and removed after it, with this check's config
// and with inline gitleaks:allow comments ignored, so nothing the pull request holds can tell it to
// look away. Any failure of gitleaks itself throws, so a scan that did not run is never read as a clean
// one.
//
// gitleaks may pass over an input unread and still exit 0 with no findings, so every input is given
// between two lines of this check's own. gitleaksHead goes first, so what the input begins with is
// never the first thing gitleaks reads. gitleaksCanary goes last, on a line of its own, and every
// config holds the rule canaryRule, which finds that line and nothing else. Its finding on an input's
// last line is the proof that gitleaks read that input to its end: without it the call throws, naming
// the input (name), so an input gitleaks skipped is never read as clean. The two lines are taken off what
// is found: the canary's findings are dropped, wherever they are, and each line is the input's own.
// Neither line holds a keyword of gitleaks's own rules, so neither arms a rule on the input's lines.
function gitleaks(bin, inputs) {
  const alone = [];
  const together = new Map();
  inputs.forEach((input, i) => {
    let text = (input.text ?? "").replace(pinSha, "$1PIN");
    if (text !== "" && !text.endsWith("\n")) text += "\n";
    // last is the canary's line: the head, the input's lines, then it. whole is the very bytes that are
    // written, the two lines with them, so its length is the file's size and is never read from a disk.
    const one = { input, file: String(i), last: text.split("\n").length + 1, whole: Buffer.from(`${gitleaksHead}\n${text}${gitleaksCanary}\n`) };
    if (one.whole.length > gitleaksPiece) alone.push(one);
    else if (together.has(input.config)) together.get(input.config).push(one);
    else together.set(input.config, [one]);
  });
  for (const [config, list] of together) gitleaksStart(bin, config, list, false);
  for (const one of alone) gitleaksStart(bin, one.input.config, [one], true);
}

// gitleaksStart is one start of gitleaks, over the inputs of list: the one it holds on stdin, or all of
// them as files.
function gitleaksStart(bin, config, list, stdin) {
  const dir = mkdtempSync(join(tmpdir(), "public-text-"));
  try {
    const cwd = join(dir, "inputs");
    mkdirSync(cwd, { mode: 0o700 });
    if (!stdin) for (const one of list) writeFileSync(join(cwd, one.file), one.whole, { flag: "wx", mode: 0o600 });
    const report = join(dir, "report.json");
    const r = spawnSync(
      bin,
      [
        ...(stdin ? ["stdin"] : ["dir", "."]),
        "--config", config,
        "--gitleaks-ignore-path", dir,
        "--ignore-gitleaks-allow",
        "--redact",
        "--no-banner",
        "--no-color",
        "--log-level", "error",
        "--exit-code", "0",
        "--report-format", "json",
        "--report-path", report,
      ],
      { cwd, env: { PATH: process.env.PATH ?? "" }, input: stdin ? list[0].whole : "", encoding: "utf8", maxBuffer: 1 << 28 },
    );
    if (r.error || r.status !== 0) {
      const what = list.length === 1 ? list[0].input.name : `the ${list.length} texts it was given together`;
      throw new Error(`gitleaks failed on ${what} (${r.error ? r.error.code : `exit ${r.status}`}): ${(r.stderr ?? "").trim().split("\n").pop()}`);
    }
    const all = JSON.parse(readFileSync(report, "utf8"));
    if (!Array.isArray(all)) throw new Error("gitleaks wrote a report that is not a list");
    const by = new Map(list.map((one) => [stdin ? "" : one.file, []]));
    for (const f of all) {
      if (!by.has(f.File ?? "")) throw new Error("gitleaks reported a file it was not given");
      by.get(f.File ?? "").push(f);
    }
    for (const { input, file, last } of list) {
      const found = by.get(stdin ? "" : file);
      if (!found.some((f) => f.RuleID === canaryRule && f.StartLine === last)) {
        throw new Error(`gitleaks did not read ${input.name} to its end, so it was not checked`);
      }
      input.found = [];
      for (const f of found) {
        if (f.RuleID === canaryRule) continue;
        if (!(f.StartLine > 1 && f.StartLine < last)) throw new Error(`gitleaks reported a line outside ${input.name}`);
        input.found.push({ ...f, StartLine: f.StartLine - 1, ...(typeof f.EndLine === "number" ? { EndLine: f.EndLine - 1 } : {}) });
      }
      // gitleaks reports in no fixed order, so the order is made here.
      input.found.sort((a, b) => a.StartLine - b.StartLine || (a.StartColumn ?? 0) - (b.StartColumn ?? 0) || (a.RuleID < b.RuleID ? -1 : a.RuleID > b.RuleID ? 1 : 0));
    }
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

// The lines gitleaks gives every input, and the rule of every config that finds the last one. Each
// config's canary rule finds gitleaksCanary as a whole line, so the rule's regex must match it.
export const gitleaksHead = "public-text: the input begins on the next line";
export const gitleaksCanary = "public-text canary, the last line of every input";
export const canaryRule = "public-text-canary";

// readAnchors returns the expression a line of the names list is read as: a ^ is no word character before here,
// a $ is none after here, and the rest is as it stands. An escaped one, and one in a set, is the character. A word
// character is one of A-Z, a-z, 0-9 and _: with the flag i and no u or v, JavaScript folds no other character
// into that set. `hatch leak` reads a line the same way, and testdata/names-rows.json is hatch's own table.
//
// The result is {source}, the expression; or {unread}, why the line is not read, in words that hold nothing of it.
// The engines that read the list do not all read these alike, so a line with one is unread, with an anchor or not:
//   - a letter's escape other than those of readEscape;
//   - a group that sets a flag, on or off;
//   - in a set, a [, or a ] that comes first, not written \[ or \];
//   - a set that mixes what mixedSet names.
//
// In a text, no entry may find less by this reading than its line does as it stands. In a binary file, the length
// judged (inText) is that of the match this reading finds. Where the first is not sure, source is undefined:
//   - an anchor in a negative lookaround, at any depth: where the anchor holds, the lookaround does not;
//   - an anchor and a back reference, anywhere in one line: a lookahead does not go back for another way, so its
//     group can hold another text.
// l need not compile: a line that is no expression gives either result, and the caller compiles it as it stands.
function readAnchors(l) {
  let out = "";
  let inSet = false;
  let anchored = false;
  let refused = false;
  const negative = []; // for each open group, whether it is a negative lookaround or in one
  for (let i = 0; i < l.length; i++) {
    const c = l[i];
    if (c === "\\") {
      if (/^\\\p{L}/u.test(l.slice(i)) && !readEscape.test(l.slice(i))) return { unread: "has an escape this check does not read" };
      const next = l[++i] ?? "";
      if (!inSet && /[1-9]/.test(next)) refused = true;
      out += c + next;
      continue;
    }
    if (inSet) {
      if (c === "[") return { unread: "has a [ in a set that is not written \\[" };
      if (c === "]") inSet = false;
    } else if (c === "[") {
      if (/^\[\^?\]/.test(l.slice(i, i + 3))) return { unread: "has a ] first in a set that is not written \\]" };
      if (mixedSet(l.slice(i + 1))) return { unread: "has a set with \\w or \\W beside what is not read with them, or with \\- at an end of a range" };
      inSet = true;
    } else if (c === "(") {
      if (/^\(\?[-+A-Za-z]+[):]/.test(l.slice(i))) return { unread: "sets a flag, which this check does not read" };
      negative.push(negative.at(-1) === true || /^\(\?<?!/.test(l.slice(i, i + 4)));
    } else if (c === ")") {
      negative.pop();
    } else if (c === "^" || c === "$") {
      anchored = true;
      if (negative.at(-1)) refused = true;
      out += c === "^" ? "(?<![0-9A-Za-z_])" : "(?![0-9A-Za-z_])";
      continue;
    }
    out += c;
  }
  return { source: anchored && refused ? undefined : out };
}

// readEscape is a letter's escape that a line of the names list may hold. A \u that names half of a surrogate pair
// is not one: JavaScript finds that half, and an engine that reads whole characters does not.
const readEscape = /^\\(?:[bBdDsSwWtnrfv]|x[0-9A-Fa-f]{2}|u(?:[0-9A-CEFa-cef][0-9A-Fa-f]{3}|[Dd][0-7][0-9A-Fa-f]{2}))/;

// mixedSet says whether a set, given from after its [, holds a mix the engines read differently: \w and a character
// outside ASCII, \W and a letter, \w and \W, or an escaped - at an end of a range. A character or a letter is one the
// set holds or spells as an escape, alone or in a range, and not one that a class such as \s stands for.
function mixedSet(text) {
  let rest = text.replace(/^\^/, "");
  let word = false; // \w
  let notWord = false; // \W
  let letter = false;
  let wide = false; // a character outside ASCII
  while (rest !== "" && rest[0] !== "]") {
    const dash = rest.startsWith("\\-");
    const low = setMember(rest);
    rest = rest.slice(low.length);
    if (low.cls) {
      word ||= low.cls === "w";
      notWord ||= low.cls === "W";
      continue;
    }
    let high = low;
    if (/^-[^\]]/.test(rest)) {
      const end = setMember(rest.slice(1));
      if (!end.cls) {
        if (dash || rest.startsWith("-\\-")) return true;
        high = end;
        rest = rest.slice(1 + end.length);
      }
    }
    wide ||= high.code > 127;
    letter ||= holdsLetter(low.code, high.code);
  }
  return (word && (wide || notWord)) || (notWord && letter);
}

// setMember is the first member of text, the inside of a set: its length, and a class's letter or a character's code.
function setMember(text) {
  const [all, cls, x, u, octal, escaped, plain] = /^(?:\\(?:([wWdDsS])|x([0-9A-Fa-f]{2})|u([0-9A-Fa-f]{4})|([0-7]{1,3})|(.))|(.))/su.exec(text);
  const length = all.length;
  if (cls) return { length, cls };
  if (x ?? u) return { length, code: parseInt(x ?? u, 16) };
  if (octal) return { length, code: parseInt(octal, 8) };
  const control = { b: 8, t: 9, n: 10, v: 11, f: 12, r: 13 }[escaped];
  return { length, code: control ?? (escaped ?? plain).codePointAt(0) };
}

// holdsLetter says whether the range low to high holds a letter. A range that reaches outside ASCII is taken to.
function holdsLetter(low, high) {
  if ((low <= 90 && high >= 65) || (low <= 122 && high >= 97)) return true;
  return high > 127 && (low !== high || /\p{L}/u.test(String.fromCodePoint(low)));
}

// namesRefused is all that is said in Actions of a line of the names list that is refused.
export const namesRefused = "a line of the private names list is refused, so nothing was checked; run public-text/check.mjs with --names-list on your own machine to see which";

// parsePlain reads the plain list (one regular expression a line, # comments and blanks ignored, matched
// without case, as the fleet's names helper reads it) and returns its expressions, each as readAnchors reads its
// line. Every message is a fixed line that holds nothing of the list, and the list's own path is never printed. A
// line that is refused is named by its number and by why; in Actions the message is namesRefused, with neither.
export function parsePlain(list, env) {
  let text;
  try {
    text = readFileSync(list, "utf8");
  } catch {
    throw new Error("the names list cannot be read, so nothing was checked");
  }
  const lines = text.split("\n").map((l) => l.trim()).filter((l) => l && !l.startsWith("#"));
  // A hashed list read as a plain one would match nothing and pass everything, so it is told apart and refused.
  if (lines.length > 0 && lines.every((l) => /^[0-9a-f]{64}(\s|$)/.test(l))) {
    throw new Error("the names list is a hashed list, not a plain one (one regular expression a line), so nothing was checked");
  }
  const res = [];
  text.split("\n").forEach((raw, i) => {
    const l = raw.trim();
    if (!l || l.startsWith("#")) return;
    // Every refusal of a line is made here, so that this one place says what is told of it.
    const refused = (why) => new Error(env.GITHUB_ACTIONS === "true" ? namesRefused : `names list line ${i + 1} ${why}, so nothing was checked`);
    let unread;
    let re;
    let empty;
    try {
      const read = readAnchors(l);
      unread = read.unread;
      if (!unread) {
        // The line is compiled as it stands first: one that is no expression is never read as another.
        new RegExp(l, "i");
        if (read.source !== undefined) {
          re = new RegExp(read.source, "i");
          empty = re.test("");
        }
      }
    } catch {
      throw refused("is not a regular expression");
    }
    if (unread) throw refused(unread);
    if (!re) throw refused("has an anchor this check cannot read");
    // An entry that matches nothing at all would hit every line.
    if (empty) throw refused("matches the empty text");
    res.push(re);
  });
  if (res.length === 0) throw new Error("the names list holds no entry, so nothing was checked");
  return res;
}

// In a binary file a match of the names list counts when it has countedLength characters or more, wherever it
// stands. A shorter one counts in a run of text of leastRun characters, after a marker in its run, or where it
// fills a field. `hatch leak` counts by the same rule.
const countedLength = 5;
const leastRun = 12;

// isBinary is git's own test, a NUL in the first 8000 bytes, made here on the bytes themselves: no
// .gitattributes, which the pull request writes, has a say in it.
const isBinary = (buf) => buf.subarray(0, 8000).includes(0);

// inRun says whether the character at text[i] is part of a run of text: printable ASCII, a tab or a line end. A
// byte that is no valid UTF-8 is decoded to U+FFFD, which is none of them.
const inRun = (text, i) => /[\x20-\x7e\t\n\r]/.test(text.charAt(i));

// runBeside counts the characters of a run from text[i] on, step -1 reading back and 1 forward, and returns
// {n, stop}: how many, and the first place past them. One NUL between two characters of a run joins them and is not
// counted. It stops at leastRun, so a long line full of matches is not walked once for each.
function runBeside(text, i, step) {
  let n = 0;
  for (; i >= 0 && i < text.length && n < leastRun; i += step) {
    if (inRun(text, i)) n++;
    else if (text[i] !== "\0" || !inRun(text, i + step)) break;
  }
  return { n, stop: i };
}

// walled says whether the text ends at text[i], or a NUL stands there with a second NUL or the end of the text
// after it, step -1 reading back and 1 forward.
function walled(text, i, step) {
  const ends = (at) => at < 0 || at >= text.length;
  return ends(i) || (text[i] === "\0" && (ends(i + step) || text[i + step] === "\0"));
}

// The type of a PNG text chunk and the magic of a tar header, each a little before a keyword or a user name.
const markers = ["tEXt", "ustar"];

// inText says whether the match m, which starts at text[from] in the whole text of a binary file, counts. Its
// length is in characters, not UTF-16 units, and its own characters belong to the run whatever they are.
function inText(text, from, m) {
  const n = [...m].length;
  if (n >= countedLength) return true;
  const to = from + m.length;
  const left = runBeside(text, from - 1, -1);
  if (n + left.n + runBeside(text, to, 1).n >= leastRun) return true;
  // The run before the match is shorter than leastRun here, so runBeside read all of it.
  const run = text.slice(left.stop + 1, from);
  return markers.some((marker) => run.includes(marker)) || (walled(text, from - 1, -1) && walled(text, to, 1));
}

// decoded is line with each code in it replaced by what it stands for, and line itself when it holds none. With
// through, a repeated mark is read as one (throughAt), and a line that holds none is line itself. The names list reads
// a line of text as it stands and as decoded has it, without through and with it. `hatch leak` decodes by the same
// rule, and testdata/names-codes.json is hatch's own table.
//
// Decoding is one pass from left to right, and what it writes is not read again. A code is what codeAt reads.
// Adjacent byte codes are one run of UTF-8 (utf8At). Anything else stays as it stands. A decoded line end is one
// space. In what the pass writes, every backslash directly before a slash is taken away. The time grows with the
// line's length, and no faster: no digit, byte or backslash is read again for the next one.
function decoded(line, through = false) {
  // Every code holds one of the first, and every repeated mark one of the second.
  if (!(through ? /\\\\|%25|&amp;/ : /[%\\]|&#|&sol;/).test(line)) return line;
  let repeated = false;
  let out = "";
  let from = 0; // the first place of line not yet written
  let bytes = []; // the adjacent byte codes not yet written, which end at from
  const write = (code) => {
    const lineEnd = code === 0x0a || code === 0x0d || code === 0x2028 || code === 0x2029;
    out += lineEnd ? " " : String.fromCodePoint(code);
  };
  const writeBytes = () => {
    for (let i = 0; i < bytes.length; ) {
      const { code, length } = utf8At(bytes, i);
      write(code);
      i += length;
    }
    bytes = [];
  };
  for (let i = 0; i < line.length; ) {
    const read = through ? throughAt(line, i) : codeAt(line, i);
    if (read?.byte === undefined && read?.code === undefined) {
      i += read?.length ?? 1;
      continue;
    }
    if (read.repeated) repeated = true;
    if (read.byte === undefined || i > from) writeBytes();
    out += line.slice(from, i);
    if (read.byte === undefined) write(read.code);
    else bytes.push(read.byte);
    i += read.length;
    from = i;
  }
  writeBytes();
  return through && !repeated ? line : bareSlashes(out + line.slice(from));
}

// bareSlashes is text with every backslash directly before a slash taken away, however many there are.
function bareSlashes(text) {
  let out = "";
  let from = 0;
  for (let at = text.indexOf("/"); at >= 0; at = text.indexOf("/", at + 1)) {
    let end = at;
    while (end > from && text[end - 1] === "\\") end--;
    out += text.slice(from, end);
    from = at;
  }
  return out + text.slice(from);
}

// throughAt is codeAt with a repeated mark read as one, and repeated in what it gives says whether it read one. A
// repeated mark is a run of backslashes before a code, % with 25 once or more before two hex digits, or & with amp;
// once or more before a numbered entity or sol;. For a run of backslashes that starts no code it gives the run's length
// alone: all of it stays, and it is not read again from its second backslash.
function throughAt(line, i) {
  const mark = line[i];
  let at = i; // the last character of the mark
  if (mark === "%") while (line.startsWith("25", at + 1) && hexAt(line, at + 3, 2) !== undefined) at += 2;
  if (mark === "&") while (line.startsWith("amp;", at + 1)) at += 4;
  if (mark === "\\") while (line[at + 1] === "\\") at++;
  const read = codeAt(line, at, mark, true);
  if (!read) return mark === "\\" ? { length: at + 1 - i } : undefined;
  if (at > i) read.repeated = true;
  read.length += at - i;
  return read;
}

// codeAt is the code that starts at line[i], undefined when none does: its length, and the byte or the character's
// number it stands for. A byte is %HH, \xHH, or \ and one to three octal digits up to 377. A character is \uHHHH, two
// of them for a surrogate pair, \u{H...}, \UHHHHHHHH, &#D...;, &#xH...; or &sol;, a slash.
// throughAt gives mark, the character that starts the code, and through, which is unitAt's.
function codeAt(line, i, mark = line[i], through = false) {
  const byte = (value, length) => (value === undefined ? undefined : { byte: value, length });
  if (mark === "%") return byte(hexAt(line, i + 1, 2), 3);
  if (mark === "&") {
    if (line.startsWith("sol;", i + 1)) return { code: 0x2f, length: 5 };
    if (line[i + 1] !== "#") return undefined;
    const hex = line[i + 2] === "x" || line[i + 2] === "X";
    return hex ? numberAt(line, i, 3, 16, ";") : numberAt(line, i, 2, 10, ";");
  }
  if (mark !== "\\") return undefined;
  if (line[i + 1] === "x") return byte(hexAt(line, i + 2, 2), 4);
  if (line[i + 1] === "u") return line[i + 2] === "{" ? numberAt(line, i, 3, 16, "}") : unitAt(line, i, through);
  if (line[i + 1] === "U") {
    const code = hexAt(line, i + 2, 8);
    return isCharacter(code) ? { code, length: 10 } : undefined;
  }
  // The most octal digits, three at most, whose value is a byte's.
  let value;
  let length = 1;
  while (length <= 3 && digitAt(line, i + length) < 8) {
    const next = (value ?? 0) * 8 + digitAt(line, i + length);
    if (next > 0xff) break;
    value = next;
    length++;
  }
  return byte(value, length);
}

// unitAt is the \uHHHH at line[i], or the two of a high and a low surrogate; a surrogate with no partner is none. With
// through, a run of backslashes before the low one is one.
function unitAt(line, i, through) {
  const code = hexAt(line, i + 2, 4);
  if (isCharacter(code)) return { code, length: 6 };
  let next = i + 6;
  while (through && line[next] === "\\" && line[next + 1] === "\\") next++;
  if (code < 0xdc00 && line.startsWith("\\u", next)) {
    const low = hexAt(line, next + 2, 4);
    const pair = 0x10000 + (code - 0xd800) * 0x400 + (low - 0xdc00);
    if (low >= 0xdc00 && low <= 0xdfff) return { code: pair, length: next + 6 - i, repeated: next > i + 6 };
  }
  return undefined;
}

// numberAt is the code at line[i] whose number, one digit of base or more, starts skip places on and ends at end. A
// number past the last character stays one past it, so one of any length is held.
function numberAt(line, i, skip, base, end) {
  const start = i + skip;
  let code = 0;
  let at = start;
  for (; digitAt(line, at) < base; at++) code = Math.min(code * base + digitAt(line, at), lastCharacter + 1);
  return at > start && line[at] === end && isCharacter(code) ? { code, length: at + 1 - i } : undefined;
}

// hexAt is the number of the n hex digits at line[at], undefined when one of them is none.
function hexAt(line, at, n) {
  let value = 0;
  for (let i = at; i < at + n; i++) {
    const digit = digitAt(line, i);
    if (digit === 16) return undefined;
    value = value * 16 + digit;
  }
  return value;
}

// digitAt is the value of the hex digit at line[i], and 16 when none is there.
function digitAt(line, i) {
  const c = line.charCodeAt(i);
  if (c >= 0x30 && c <= 0x39) return c - 0x30;
  if (c >= 0x41 && c <= 0x46) return c - 0x41 + 10;
  if (c >= 0x61 && c <= 0x66) return c - 0x61 + 10;
  return 16;
}

// isCharacter says whether code is a character's number: no surrogate, and none past the last one.
const lastCharacter = 0x10ffff;
const isCharacter = (code) => code < 0xd800 || (code > 0xdfff && code <= lastCharacter);

// utf8At is the character at bytes[i], as {code, length}, by the table of Go's utf8.DecodeRune: no overlong form, no
// surrogate and none past the last character. A byte that is part of none is the character of its number.
function utf8At(bytes, i) {
  const first = bytes[i];
  const more = first < 0xc2 || first > 0xf4 ? 0 : first < 0xe0 ? 1 : first < 0xf0 ? 2 : 3;
  // The second byte's range is narrower after four of the first bytes.
  const low = { 0xe0: 0xa0, 0xf0: 0x90 }[first] ?? 0x80;
  const high = { 0xed: 0x9f, 0xf4: 0x8f }[first] ?? 0xbf;
  let code = more === 0 ? first : first & (0x3f >> more);
  for (let n = 1; n <= more; n++) {
    const next = bytes[i + n];
    if (!(next >= (n === 1 ? low : 0x80) && next <= (n === 1 ? high : 0xbf))) return { code: first, length: 1 };
    code = code * 64 + (next & 0x3f);
  }
  return { code, length: more + 1 };
}

// treeEntries is every entry of the tree of head, a commit or a tree of the clone dir, in all its folders: {path,
// link, id, size}, where a submodule's has no id.
function treeEntries(dir, head) {
  let list;
  try {
    list = execFileSync("git", ["ls-tree", "-r", "-z", "--long", "--full-tree", head], { cwd: dir, maxBuffer: 1 << 28, stdio: ["ignore", "pipe", "ignore"] }).toString("utf8");
  } catch {
    throw new Error("the tracked files of the head could not be listed, so nothing was checked");
  }
  return list.split("\0").filter(Boolean).map((e) => {
    const [, mode, type, id, size, path] = /^(\d+) (\w+) ([0-9a-f]+) +(\S+)\t([^]+)$/.exec(e) ?? [];
    if (type === "commit") return { path };
    // git gives an object it does not have no size.
    if (type !== "blob" || !/^\d+$/.test(size)) throw new Error(unreadFile);
    return { path, link: mode === "120000", id, size: Number(size) };
  });
}
const unreadFile = "a tracked file of the head could not be read, so nothing was checked";

// fileBytes gives each of files, entries of treeEntries with an id, with its bytes as git's object holds them: no
// attribute and no filter, which the pull request can write, has a say in them. git is started once for them all
// and writes to a file of this function's own, deleted at the end, so one file at a time is in memory.
function* fileBytes(dir, files) {
  const own = mkdtempSync(join(tmpdir(), "public-text-objects-"));
  let fd;
  // The n bytes of git's output from place at on; an output that ends before them is an error.
  const bytes = (at, n) => {
    const buf = Buffer.alloc(n);
    for (let got = 0; got < n; ) {
      const more = readSync(fd, buf, got, n - got, at + got);
      if (more === 0) throw new Error(unreadFile);
      got += more;
    }
    return buf;
  };
  try {
    fd = openSync(join(own, "objects"), "wx+", 0o600);
    execFileSync("git", ["cat-file", "--batch", "--buffer"], { cwd: dir, input: files.map((f) => `${f.id}\n`).join(""), stdio: ["pipe", fd, "ignore"] });
    let at = 0;
    for (const f of files) {
      // Each object comes after a line with its id, type and size, and before a line end.
      const first = Buffer.from(`${f.id} blob ${f.size}\n`);
      const got = bytes(at, first.length + f.size + 1);
      if (!got.subarray(0, first.length).equals(first) || got[got.length - 1] !== 10) throw new Error(unreadFile);
      yield [f, got.subarray(first.length, -1)];
      at += got.length;
    }
    // As many objects as were asked for, and no byte more.
    if (fstatSync(fd).size !== at) throw new Error(unreadFile);
  } catch {
    throw new Error(unreadFile);
  } finally {
    if (fd !== undefined) closeSync(fd);
    rmSync(own, { recursive: true, force: true });
  }
}

// plainNames reads every tracked file of head, a commit or a tree of the clone dir, whole and as bytes, every path
// and each of texts, line by line, against the expressions res, and returns {hit, files}: whether any matched, and
// how many files it read. A link's bytes are its target, and a submodule holds no file. All of it is read, whatever
// matched before. A match in a binary file that does not count (inText) is no match, and nothing says that there
// was one. A line of text is read as it stands and, where that differs, decoded, and once more where a mark is
// repeated: it matches when one of the readings does. A binary file is read as it stands. Nothing says which reading
// matched. Every error is a fixed line.
export function plainNames(res, dir, head, texts) {
  let hit = false;
  let files = 0;
  // counts, given for a line of a binary file, says whether one match in it counts: every match is asked, since
  // one that does not count may stand before one that does. A line without it is one of text.
  const match = (line, counts) => {
    const counted = (re) => {
      for (const m of line.matchAll(new RegExp(re.source, `${re.flags}g`))) if (counts(m)) return true;
      return false;
    };
    const again = counts ? [] : [decoded(line), decoded(line, true)].filter((text) => text !== line);
    try {
      if (res.some((re) => re.test(line) && (!counts || counted(re)))) hit = true;
      for (const text of again) if (res.some((re) => re.test(text))) hit = true;
    } catch {
      throw new Error("the names list could not be matched, so nothing was checked");
    }
  };
  const read = (buf) => {
    let at = 0;
    while (at <= buf.length) {
      let end = buf.indexOf(10, at);
      if (end < 0) end = buf.length;
      match(buf.toString("utf8", at, end));
      at = end + 1;
    }
  };
  // A run of text crosses line ends, so a binary file is decoded whole and its lines are places in that text.
  const readBinary = (text) => {
    let at = 0;
    while (at <= text.length) {
      let end = text.indexOf("\n", at);
      if (end < 0) end = text.length;
      match(text.slice(at, end), (m) => inText(text, at + m.index, m[0]));
      at = end + 1;
    }
  };
  const entries = treeEntries(dir, head);
  for (const e of entries) match(e.path);
  for (const [e, body] of fileBytes(dir, entries.filter((x) => x.id !== undefined))) {
    files++;
    if (e.link || !isBinary(body)) {
      read(body);
      continue;
    }
    let text;
    try {
      text = body.toString("utf8");
    } catch {
      throw new Error(unreadFile); // longer than a string can be
    }
    readBinary(text);
  }
  for (const t of texts) if (t.trim()) read(Buffer.from(t, "utf8"));
  return { hit, files };
}

// pullRequest reads the pull request's base and head shas, branch name, title and body. In Actions it
// reads them from the event's own file, GITHUB_EVENT_PATH (the branch is pull_request.head.ref), and
// never from the environment: the runner prints a step's env block in the log, which would publish
// the title and body there a second time. Anywhere else, it reads BASE_SHA, HEAD_SHA, PR_BRANCH,
// PR_TITLE and PR_BODY.
export function pullRequest(env) {
  if (env.GITHUB_ACTIONS === "true" && !env.GITHUB_EVENT_PATH) throw new Error("GITHUB_EVENT_PATH is not set");
  if (!env.GITHUB_EVENT_PATH) {
    return { base: env.BASE_SHA ?? "", head: env.HEAD_SHA ?? "", branch: env.PR_BRANCH ?? "", title: env.PR_TITLE ?? "", body: env.PR_BODY ?? "" };
  }
  const p = JSON.parse(readFileSync(env.GITHUB_EVENT_PATH, "utf8")).pull_request;
  if (p === null || typeof p !== "object") throw new Error("the event holds no pull request");
  const text = (v, what) => {
    if (v === null || v === undefined) return "";
    if (typeof v !== "string") throw new Error(`the pull request's ${what} is not text`);
    return v;
  };
  const sha = (v) => (typeof v === "string" ? v : "");
  return { base: sha(p.base?.sha), head: sha(p.head?.sha), branch: text(p.head?.ref, "branch name"), title: text(p.title, "title"), body: text(p.body, "body") };
}

// The --texts mode's usage line, and the characters a place may not hold: a line break of any kind or
// another control character would let a place print a line of its own.
const textsUsage = "public-text: usage: check.mjs --patterns <file> --texts <file>, and none of --repo, --gitleaks, --exceptions or --names-list";
const badPlace = /[\x00-\x1f\x7f\x85\u2028\u2029]/;

// runTexts is the --texts mode (the header above): the patterns' classes over each entry of the texts
// file, one line per hit, its place, line, class and what, never the text. Every error is a fixed line
// that holds nothing of the texts file: JSON.parse's own message quotes the input, so it is never
// printed. It returns the exit status.
export function runTexts(args, out) {
  const fail = (why) => {
    out(`public-text: ${why}, so nothing was checked`);
    return 2;
  };
  let classes;
  try {
    classes = load(readFileSync(args.patterns, "utf8"));
  } catch (e) {
    // load's own messages are fixed; JSON.parse's and RegExp's quote the patterns file, so they are not printed.
    const own = e.message.startsWith("patterns: ") ? `: ${e.message.split("\n")[0]}` : ", or is not JSON, or holds an expression that is not one";
    return fail(`the patterns cannot be read${own}`);
  }
  let entries;
  try {
    entries = JSON.parse(readFileSync(args.texts, "utf8"));
  } catch {
    return fail("the texts file cannot be read as JSON");
  }
  if (!Array.isArray(entries) || entries.length === 0) return fail("the texts file is not a list of one or more entries");
  for (const [i, e] of entries.entries()) {
    if (e === null || typeof e !== "object" || Array.isArray(e)) return fail(`entry ${i + 1} is not an object`);
    if (typeof e.place !== "string" || !/\S/.test(e.place)) return fail(`entry ${i + 1} has no place`);
    if (badPlace.test(e.place)) return fail(`entry ${i + 1}'s place holds a line break or a control character`);
    if (/^\s*::/.test(e.place)) return fail(`entry ${i + 1}'s place starts with ::`);
    if (e.place.includes("##[")) return fail(`entry ${i + 1}'s place holds ##[`);
    if (typeof e.text !== "string") return fail(`entry ${i + 1} has no text`);
  }
  let hits = 0;
  for (const [i, e] of entries.entries()) {
    const own = scan(classes, e.place);
    const place = own.length ? `entry ${i + 1}'s place` : e.place;
    for (const h of own) {
      out(`${place}, line 1: ${h.cls.name}, ${h.cls.what}`);
      hits++;
    }
    for (const h of scan(classes, e.text)) {
      out(`${place}, line ${h.line}: ${h.cls.name}, ${h.cls.what}`);
      hits++;
    }
  }
  return hits ? 1 : 0;
}

// run is the check: it prints each hit and a summary, and returns the exit status. revisions is the
// pull request's earlier titles and body revisions, as fetchRevisions reads them; in Actions a run
// without them is 2, and anywhere else there are none unless given.
export function run(argv, env, out = console.log, revisions = undefined) {
  let nameRes = [];
  let namesRead = null; // {hit, files}, once the names list is read
  const args = {};
  for (let i = 0; i < argv.length; i += 2) {
    if (!["--patterns", "--repo", "--gitleaks", "--exceptions", "--names-list", "--texts"].includes(argv[i]) || argv[i + 1] === undefined) {
      out(`::error title=public-text::usage: check.mjs --patterns <file> --repo <clone> [--gitleaks <binary>] [--exceptions <file>] [--names-list <file>]`);
      return 2;
    }
    args[argv[i].slice(2)] = argv[i + 1];
  }
  // --texts reads the texts it is given and nothing else: it is decided here, before the names list
  // is read, so a list beside it is refused unread.
  if (args.texts !== undefined) {
    if (!args.patterns || ["repo", "gitleaks", "exceptions", "names-list"].some((k) => args[k] !== undefined)) {
      out(textsUsage);
      return 2;
    }
    return runTexts(args, out);
  }
  // gitleaks runs in a folder of its own, so a path to it is made absolute here; a bare name is
  // still looked up on PATH.
  if (args.gitleaks && args.gitleaks.includes("/")) args.gitleaks = resolve(args.gitleaks);
  if (args["names-list"]) {
    args["names-list"] = resolve(args["names-list"]);
    try {
      nameRes = parsePlain(args["names-list"], env);
    } catch (e) {
      out(`::error title=public-text::${escape(e.message)}`);
      return 2;
    }
  }
  if (!args.patterns || !args.repo) {
    out(`::error title=public-text::usage: check.mjs --patterns <file> --repo <clone> [--gitleaks <binary>] [--exceptions <file>]`);
    return 2;
  }
  if (env.GITHUB_EVENT_NAME !== undefined && env.GITHUB_EVENT_NAME !== "pull_request") {
    out(`::error title=public-text::public-text runs on pull_request only, and this run is ${escape(env.GITHUB_EVENT_NAME)}`);
    return 2;
  }
  let pr;
  try {
    pr = pullRequest(env);
  } catch (e) {
    out(`::error title=public-text::the check could not run, so nothing was checked: ${escape(e.message.split("\n")[0])}`);
    return 2;
  }
  if (env.GITHUB_ACTIONS === "true" && revisions === undefined) {
    out(`::error title=public-text::the check could not run, so nothing was checked: the pull request's earlier revisions were not read`);
    return 2;
  }
  for (const k of ["base", "head"]) {
    if (!/^[0-9a-f]{40}$/.test(pr[k])) {
      out(`::error title=public-text::the pull request's ${k} is not a full commit sha`);
      return 2;
    }
  }

  const hits = []; // {place, file?, line?, what, cls}
  let files;
  let commits;
  let earlier;
  try {
    earlier = revisions === undefined ? { title: [], body: [] } : readRevisions(revisions);
    const classes = load(readFileSync(args.patterns, "utf8"));
    const git = (...a) =>
      execFileSync("git", ["-C", args.repo, "-c", "core.quotePath=false", ...a], { encoding: "utf8", maxBuffer: 1 << 30, stdio: ["ignore", "pipe", "ignore"] });
    const base = git("merge-base", pr.base, pr.head).trim();
    const emptyTree = git("hash-object", "-t", "tree", "--stdin").trim();
    const range = `${base}..${pr.head}`;

    const exceptions = args.exceptions ? loadExceptions(readFileSync(args.exceptions, "utf8")) : [];
    // excepted: the file at path, as it is at rev, is one an exception records for this repository: the
    // same path, and the same sha256 of its bytes. A file that cannot be read at rev is not excepted.
    const sums = new Map();
    const excepted = (rev, path) => {
      const mine = exceptions.filter((e) => e.repo === env.GITHUB_REPOSITORY && e.path === path);
      if (mine.length === 0) return false;
      const k = `${rev}\0${path}`;
      if (!sums.has(k)) {
        let sum = "";
        try {
          sum = createHash("sha256").update(execFileSync("git", ["-C", args.repo, "cat-file", "blob", `${rev}:${path}`], { maxBuffer: 1 << 30, stdio: ["ignore", "pipe", "ignore"] })).digest("hex");
        } catch {}
        sums.set(k, sum);
      }
      const e = mine.find((x) => x.sha256 === sums.get(k));
      if (e && !noted.has(k)) {
        noted.add(k);
        out(`::notice title=public-text exception::${escape(path)} is read as an exception recorded for ${escape(e.repo)} at sha256 ${e.sha256}: ${escape(e.reason)}`);
      }
      return Boolean(e);
    };
    const noted = new Set();
    const unread = (rev, d, a) => a.line > 0 && excepted(rev, d.files[a.file]);

    const diff = scanDiff(classes, git("diff", ...diffFlags, base, pr.head), binaryPaths(git(`--attr-source=${emptyTree}`, "diff", ...numstatFlags, base, pr.head)));
    files = diff.files;
    diff.added = diff.added.filter((a) => !unread(pr.head, diff, a));

    // An earlier title the same as the title is read as the title, and a revision's line the same as
    // a line of the body as the body's; every other one is named by its time.
    const bodyNow = new Set(pr.body.split("\n").map((l) => l.replace(/\r$/, "")));
    const freshLine = (text, n) => {
      const line = text.split("\n")[n - 1];
      return line === undefined || !bodyNow.has(line.replace(/\r$/, ""));
    };
    const titles = earlier.title.filter((e) => e.text !== pr.title);

    // -z ends each commit's record with a NUL, a byte git never lets a message, a name or an email
    // hold. A record is the sha, the author, the committer, then the message.
    commits = git("log", "-z", "--format=%H%n%an <%ae>%n%cn <%ce>%n%B", range)
      .split("\0")
      .filter((r) => r !== "")
      .map((r) => {
        const [sha, author, committer, ...msg] = r.split("\n");
        if (!/^[0-9a-f]{40}$/.test(sha) || committer === undefined) throw new Error("git log wrote a record the check cannot read");
        return { sha, author, committer, msg: msg.join("\n") };
      });

    // Each commit's own patch, read as the head diff is. What the head diff holds is not read again:
    // a line it adds to the same path is its hit already, and a path it holds is named, or not, as
    // it is there. A merge's patch is its remerge diff: what the merge's own commit changes from the
    // merge git would make of its parents, so a merge of the base reads none of the base's lines.
    const key = (path, a) => `${path}\0${a.line === 0 ? "" : "+"}\0${a.text}`;
    const held = new Set(diff.added.map((a) => key(files[a.file], a)));
    // git log lists the newest first; the patches are read oldest first, so their hits come in the
    // order the history made them.
    const patches = [...commits].reverse().map((c) => {
      const d = scanDiff(classes, git("show", "--format=", ...diffFlags, "--diff-merges=remerge", c.sha), binaryPaths(git(`--attr-source=${emptyTree}`, "show", "--format=", ...numstatFlags, "--diff-merges=remerge", c.sha)));
      return { sha: c.sha, files: d.files, added: d.added.filter((a) => !held.has(key(d.files[a.file], a)) && !unread(c.sha, d, a)) };
    });

    // Every text gitleaks reads is gathered first and read here, in as few starts as gitleaks can be
    // given; the hits are told below, each in its own place.
    const diffInputs = args.gitleaks ? leakInputs(files, diff.added, (i) => `file ${i + 1} of the diff`) : [];
    for (const p of patches) p.inputs = args.gitleaks ? leakInputs(p.files, p.added, (i) => `commit ${p.sha}, file ${i + 1} of its patch`) : [];
    const plain = (name, text, place = () => name, fresh = () => true) => ({ config: gitleaksConfig, name, text, place, fresh });
    const textInputs = args.gitleaks
      ? [
          plain("the pull request's branch name", pr.branch),
          plain("the pull request's title", pr.title),
          plain("the pull request's body", pr.body, (n) => `the pull request's body, line ${n}`),
          ...titles.map((e) => plain(`the pull request's title before ${e.at}`, e.text)),
          ...earlier.body.map((e) => plain(`the pull request's body as it was at ${e.at}`, e.text, (n) => `the pull request's body as it was at ${e.at}, line ${n}`, (n) => freshLine(e.text, n))),
          ...commits.map((c) => plain(`commit ${c.sha}, its message`, c.msg, (n) => `commit ${c.sha}, message line ${n}`)),
        ]
      : [];
    if (args.gitleaks) gitleaks(args.gitleaks, [diffInputs, ...patches.map((p) => p.inputs), textInputs].flat());

    // The diff's hits are gathered first, gitleaks's with the rest, so that a file whose path either
    // one hits is named by its number in the diff in every line about it, never by its path.
    const fileHits = findings(classes, diff.added, diffInputs);
    const named = new Set(fileHits.filter((h) => h.line === 0).map((h) => h.file));
    for (const h of fileHits) {
      if (h.line === 0) hits.push({ place: `the path of file ${h.file + 1} of the diff`, cls: h.cls, what: h.what });
      else if (named.has(h.file)) hits.push({ place: `file ${h.file + 1} of the diff, line ${h.line}`, cls: h.cls, what: h.what });
      else hits.push({ place: `${files[h.file]}, line ${h.line}`, file: files[h.file], line: h.line, cls: h.cls, what: h.what });
    }

    for (const h of scan(classes, pr.branch)) hits.push({ place: "the pull request's branch name", cls: h.cls.name, what: h.cls.what });
    for (const h of scan(classes, pr.title)) hits.push({ place: "the pull request's title", cls: h.cls.name, what: h.cls.what });
    for (const h of scan(classes, pr.body)) hits.push({ place: `the pull request's body, line ${h.line}`, cls: h.cls.name, what: h.cls.what });

    for (const e of titles) {
      for (const h of scan(classes, e.text)) hits.push({ place: `the pull request's title before ${e.at}`, cls: h.cls.name, what: h.cls.what });
    }
    for (const e of earlier.body) {
      for (const h of scan(classes, e.text)) {
        if (freshLine(e.text, h.line)) hits.push({ place: `the pull request's body as it was at ${e.at}, line ${h.line}`, cls: h.cls.name, what: h.cls.what });
      }
    }

    for (const c of commits) {
      for (const who of ["author", "committer"]) {
        for (const h of scan(classes, c[who])) hits.push({ place: `commit ${c.sha}, ${who}`, cls: h.cls.name, what: h.cls.what });
      }
      for (const h of scan(classes, c.msg)) hits.push({ place: `commit ${c.sha}, message line ${h.line}`, cls: h.cls.name, what: h.cls.what });
    }

    // The commits' patches, whose lines and paths the head diff holds are not told again.
    const heldNamed = new Set(fileHits.filter((h) => h.line === 0).map((h) => files[h.file]));
    for (const p of patches) {
      const patchHits = findings(classes, p.added, p.inputs);
      const patchNamed = new Set(patchHits.filter((h) => h.line === 0).map((h) => h.file));
      p.files.forEach((f, i) => heldNamed.has(f) && patchNamed.add(i));
      for (const h of patchHits) {
        let place = `commit ${p.sha}, ${p.files[h.file]}, line ${h.line}`;
        if (h.line === 0) place = `commit ${p.sha}, the path of file ${h.file + 1} of its patch`;
        else if (patchNamed.has(h.file)) place = `commit ${p.sha}, file ${h.file + 1} of its patch, line ${h.line}`;
        hits.push({ place, cls: h.cls, what: h.what });
      }
    }

    // The private names list, read here, every file whole and binaries included.
    if (args["names-list"]) {
      // The tree is read whole, never through a patch: a reader of patches refuses a commit that adds a
      // large binary. Each commit's message and identities are read as text.
      namesRead = plainNames(nameRes, args.repo, pr.head, [
        pr.branch,
        pr.title,
        pr.body,
        ...titles.map((e) => e.text),
        ...earlier.body.map((e) => e.text),
        ...commits.flatMap((c) => [`${c.author}\n${c.committer}`, c.msg]),
      ]);
    }

    for (const x of textInputs) {
      for (const f of x.found) {
        if (x.fresh(f.StartLine)) hits.push({ place: x.place(f.StartLine), cls: "secret", what: secret(f) });
      }
    }
  } catch (e) {
    out(`::error title=public-text::the check could not run, so nothing was checked: ${escape(e.message.split("\n")[0])}`);
    return 2;
  }

  for (const h of hits) {
    const at = h.file ? ` file=${escape(h.file, true)},line=${h.line},` : " ";
    out(`::error${at}title=public-text ${h.cls}::${escape(h.place)}: ${escape(h.what)}`);
  }
  if (namesRead?.hit) out(namesLine);
  const revs = earlier.title.length + earlier.body.length;
  const scope = `${files.length} files, the branch name, the title, the body and ${commits.length} commits' messages, identities and patches, and ${revs} earlier revisions of the title and body${args.gitleaks ? ", with gitleaks" : ", without gitleaks"}${args["names-list"] ? ", with the names list" : ", without the names list"}`;
  const counts = {};
  for (const h of hits) counts[h.cls] = (counts[h.cls] ?? 0) + 1;
  const tally = Object.entries(counts)
    .map(([k, n]) => `${k} ${n}`)
    .join(", ");
  const line = hits.length ? `public-text: ${hits.length} hits (${tally}) over ${scope}` : `public-text: no hits over ${scope}`;
  out(line);
  // The names read says that it ran, and over how many files.
  if (namesRead) out(`names read: ${namesRead.files} files, list present`);
  if (env.GITHUB_STEP_SUMMARY) appendFileSync(env.GITHUB_STEP_SUMMARY, `${line}\n`);
  return hits.length || namesRead?.hit ? 1 : 0;
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  let revisions;
  let read = true;
  // --texts reads no pull request, so it is decided here, before the revisions are read: in Actions,
  // off a pull request, that read would fail, and on one it would send the token for nothing. A
  // --texts that is the value of another flag runs the pull request check, which is 2 unread.
  if (process.env.GITHUB_ACTIONS === "true" && !process.argv.slice(2).includes("--texts")) {
    try {
      revisions = await fetchRevisions(process.env);
    } catch (e) {
      console.log(`::error title=public-text::the check could not run, so nothing was checked: ${escape(e.message.split("\n")[0])}`);
      read = false;
    }
  }
  process.exitCode = read ? run(process.argv.slice(2), process.env, console.log, revisions) : 2;
}
