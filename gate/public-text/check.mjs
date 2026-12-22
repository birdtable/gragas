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
// `hatch leak` reads a push's patches and refuses (exit 2) a commit that adds a large binary, so this file
// reads the list itself: every tracked file of the clone whole, binaries included (the clone is checked out at
// the head), every path, the title, the body, every earlier revision and each commit's author, committer and
// message. A hit names its place and a byte offset, never the text, and a path that is itself a name is not
// printed. The list, a name and a line of either never reach the log; a list that cannot be read, one that
// is no plain list, or a head that is not checked out, is exit 2: nothing was checked.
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
import { appendFileSync, lstatSync, mkdtempSync, readFileSync, readlinkSync } from "node:fs";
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

// findings is the hits in entries, the paths and added lines of a diff that scanDiff read, whose
// paths are files: patterns.json's classes in each one's text, and, given gitleaks, gitleaks's
// findings, with gitleaks-testdata.toml for the lines added to a file at testdataPath,
// gitleaks-gosum.toml for the lines added to a file at gosumPath, and gitleaks.toml for every path
// and every other line. Each hit is {file, line, cls, what}, at its entry's file and line, line 0 for
// a path. name is the name of a file by its index, for a gitleaks run that fails: its number, never
// its path, which may be what a hit is about.
function findings(classes, files, entries, bin, name = (i) => `file ${i + 1}`) {
  const out = [];
  for (const a of entries) {
    for (const h of scan(classes, a.text, a.binary === true)) out.push({ file: a.file, line: a.line, cls: h.cls.name, what: h.cls.what });
  }
  if (!bin) return out;
  // The entries go to gitleaks one to a line, so a finding's line is the index of what it found in.
  // Each file goes on its own: a rule's keyword in one file never arms it on another's lines.
  const eachFile = (list) => {
    const by = new Map();
    for (const a of list) by.set(a.file, [...(by.get(a.file) ?? []), a]);
    return [...by.values()];
  };
  const testdata = (a) => a.line > 0 && testdataPath.test(files[a.file]);
  const gosum = (a) => a.line > 0 && gosumPath.test(files[a.file]);
  const runs = [
    { config: gitleaksConfig, lines: entries.filter((a) => !testdata(a) && !gosum(a)) },
    { config: gitleaksTestdataConfig, lines: entries.filter(testdata) },
    { config: gitleaksGosumConfig, lines: entries.filter(gosum) },
  ];
  for (const { config, lines } of runs.flatMap((r) => eachFile(r.lines).map((lines) => ({ config: r.config, lines })))) {
    // Each line ends in a newline, the last one too. gitleaks gives an allowlist whose regexTarget
    // is line the text from the newline before the match to the newline after it; a last line with
    // no newline after it would be given as the whole input, which no one-line allowance matches.
    for (const f of gitleaks(bin, lines.map((a) => `${a.text}\n`).join(""), config, name(lines[0].file))) {
      const a = lines[f.StartLine - 1];
      if (!a) throw new Error("gitleaks reported a line past the end of the diff");
      out.push({ file: a.file, line: a.line, cls: "secret", what: secret(f) });
    }
  }
  return out;
}

const namesWhat = "a name on the private names list";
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

// The gitleaks configs beside this file. gitleaks.toml is gitleaks's own rules, for every line but
// those below. gitleaks-testdata.toml is the same rules and one allowlist entry, for the lines a pull
// request adds to a file whose path is testdataPath: a golangci-lint plugin's recorded JSON.
// gitleaks-gosum.toml is the same rules and one allowlist entry, for the lines a pull request adds to
// a file whose path is gosumPath: a Go checksum file, go.sum or go.work.sum in any folder, or a tool's
// .sum file in tools/. gitleaks reads text on its stdin and sees no path, so the path is decided here,
// from git's diff; gitleaks's own paths allowlist for go.sum never matches.
const gitleaksConfig = join(dirname(fileURLToPath(import.meta.url)), "gitleaks.toml");
const gitleaksTestdataConfig = join(dirname(fileURLToPath(import.meta.url)), "gitleaks-testdata.toml");
const gitleaksGosumConfig = join(dirname(fileURLToPath(import.meta.url)), "gitleaks-gosum.toml");
export const testdataPath = /^plugins\/golangci-lint\/[^/]+\/testdata\/.+\.json$/;
export const gosumPath = /(?:^|\/)go\.(?:work\.)?sum$|^tools\/[^/]+\.sum$/;

// pinSha is the commit of a line that pins an action or a reusable workflow, and nothing else of the
// line: a pin is public, and gitleaks's sourcegraph-access-token reads any 40 hex digits as a token.
const pinSha = /^([ \t]*(?:-[ \t]*)?uses:[ \t]*[\w.-]+\/[\w.-]+(?:\/[\w./-]+)?@)[0-9a-f]{40}\b/gm;

// gitleaks has the gitleaks binary scan input, its pinned commits masked, given on its stdin, and returns the findings of its
// JSON report. Text is given on stdin, never as a clone to scan, because gitleaks honours a
// .gitleaksignore inside a clone it scans, which the pull request could add. It runs in an empty
// folder of its own, with this check's config and with inline gitleaks:allow comments ignored, so
// nothing the pull request holds can tell it to look away. Any failure of gitleaks itself throws, so
// a scan that did not run is never read as a clean one.
//
// gitleaks may pass over an input unread and still exit 0 with no findings, so every input is given
// between two lines of this check's own. gitleaksHead goes first, so what the input begins with is
// never the first thing gitleaks reads. gitleaksCanary goes last, on a line of its own, and every
// config holds the rule canaryRule, which finds that line and nothing else. Its finding on the last
// line is the proof that gitleaks read the input to its end: without it the call throws, naming the
// input (name), so an input gitleaks skipped is never read as clean. The two lines are taken off what
// is returned: the canary's findings are dropped, wherever they are, and each line is the input's own.
// Neither line holds a keyword of gitleaks's own rules, so neither arms a rule on the input's lines.
function gitleaks(bin, input, config = gitleaksConfig, name = "its input") {
  let text = (input ?? "").replace(pinSha, "$1PIN");
  if (text !== "" && !text.endsWith("\n")) text += "\n";
  const last = text.split("\n").length + 1; // the canary's line: the head, the input's lines, then it
  const dir = mkdtempSync(join(tmpdir(), "public-text-"));
  const report = join(dir, "report.json");
  const r = spawnSync(
    bin,
    [
      "stdin",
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
    { cwd: dir, env: { PATH: process.env.PATH ?? "" }, input: `${gitleaksHead}\n${text}${gitleaksCanary}\n`, encoding: "utf8", maxBuffer: 1 << 28 },
  );
  if (r.error || r.status !== 0) {
    throw new Error(`gitleaks failed on ${name} (${r.error ? r.error.code : `exit ${r.status}`}): ${(r.stderr ?? "").trim().split("\n").pop()}`);
  }
  const findings = JSON.parse(readFileSync(report, "utf8"));
  if (!Array.isArray(findings)) throw new Error("gitleaks wrote a report that is not a list");
  if (!findings.some((f) => f.RuleID === canaryRule && f.StartLine === last)) {
    throw new Error(`gitleaks did not read ${name} to its end, so it was not checked`);
  }
  const out = [];
  for (const f of findings) {
    if (f.RuleID === canaryRule) continue;
    if (!(f.StartLine > 1 && f.StartLine < last)) throw new Error(`gitleaks reported a line outside ${name}`);
    out.push({ ...f, StartLine: f.StartLine - 1, ...(typeof f.EndLine === "number" ? { EndLine: f.EndLine - 1 } : {}) });
  }
  return out;
}

// The lines gitleaks gives every input, and the rule of every config that finds the last one. Each
// config's canary rule finds gitleaksCanary as a whole line, so the rule's regex must match it.
export const gitleaksHead = "public-text: the input begins on the next line";
export const gitleaksCanary = "public-text canary, the last line of every input";
export const canaryRule = "public-text-canary";

// parsePlain reads the plain list (one regular expression a line, # comments and blanks ignored, matched
// without case, as the fleet's names helper reads it) and returns its expressions. Every message is a fixed
// line: a line of the list is named by its number alone, and the list's own path is never printed.
export function parsePlain(list) {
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
    let re;
    try {
      re = new RegExp(l, "i");
    } catch {
      throw new Error(`names list line ${i + 1} is not a regular expression, so nothing was checked`);
    }
    // An entry that matches nothing at all would hit every line.
    if (re.test("")) throw new Error(`names list line ${i + 1} matches the empty text, so nothing was checked`);
    res.push(re);
  });
  if (res.length === 0) throw new Error("the names list holds no entry, so nothing was checked");
  return res;
}

// redactNames puts <name> where an expression of the list matches in text.
export const redactNames = (res, text) => res.reduce((s, re) => s.replace(new RegExp(re.source, "gi"), "<name>"), text);

// plainNames returns the places the expressions res match, each a {place, line, byte}: a path is line 0, a file
// is read whole as bytes and a hit is the byte offset of its line's start, and text (--stdin) is a line number.
// A line is decoded to match it, and the offset is taken from the bytes, so a high byte before it moves
// nothing. Every error is a fixed line: a path that is a name never reaches one.
// stat, when given, is told how many files the tree read held (stat.files), a count and nothing else.
export function plainNames(res, argv, input, stat) {
  const dir = argv[argv.indexOf("--dir") + 1];
  const lineHits = (buf) => {
    const out = [];
    let at = 0;
    let n = 0;
    while (at <= buf.length) {
      let end = buf.indexOf(10, at);
      if (end < 0) end = buf.length;
      n++;
      const line = buf.toString("utf8", at, end);
      if (res.some((re) => re.test(line))) out.push({ line: n, byte: at });
      at = end + 1;
    }
    return out;
  };
  if (argv.includes("--stdin")) return lineHits(Buffer.from(input ?? "", "utf8")).map((h) => ({ place: "stdin", line: h.line }));
  const out = [];
  let paths;
  try {
    paths = execFileSync("git", ["ls-files", "-z"], { cwd: dir, maxBuffer: 1 << 28, stdio: ["ignore", "pipe", "ignore"] }).toString("utf8").split("\0").filter(Boolean);
  } catch {
    throw new Error("the tracked files of the head could not be listed, so nothing was checked");
  }
  for (const p of paths) {
    // A path that is itself a name is printed with the name left out.
    const named = res.some((re) => re.test(p));
    if (named) {
      const cut = redactNames(res, p);
      out.push({ place: cut === p ? "a path whose own name is on the list" : cut, line: 0 });
    }
    let body;
    try {
      const full = join(dir, p);
      const st = lstatSync(full);
      // A link is read as its target text, never followed out of the clone; a folder (a submodule) holds no file.
      if (st.isDirectory()) continue;
      body = st.isSymbolicLink() ? Buffer.from(readlinkSync(full), "utf8") : readFileSync(full);
    } catch {
      throw new Error("a tracked file of the head could not be read, so nothing was checked");
    }
    if (stat) stat.files = (stat.files ?? 0) + 1;
    for (const h of lineHits(body)) out.push({ place: named ? "a place whose own name is on the list" : p, line: h.line, byte: h.byte });
  }
  return out;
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
export function run(argv, env, out0 = console.log, revisions = undefined) {
  // With a names list, everything this prints, a path, a notice or an annotation of any class, goes through
  // the list first, so a name in a path never reaches the log by a route that is not the names class's.
  let secretRes = [];
  let namesRead = null;
  const out = (s) => out0(secretRes.length ? redactNames(secretRes, s) : s);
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
      secretRes = parsePlain(args["names-list"]);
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
    // The diff's hits are gathered first, gitleaks's with the rest, so that a file whose path either
    // one hits is named by its number in the diff in every line about it, never by its path.
    const fileHits = findings(classes, files, diff.added, args.gitleaks, (i) => `file ${i + 1} of the diff`);
    const named = new Set(fileHits.filter((h) => h.line === 0).map((h) => h.file));
    for (const h of fileHits) {
      if (h.line === 0) hits.push({ place: `the path of file ${h.file + 1} of the diff`, cls: h.cls, what: h.what });
      else if (named.has(h.file)) hits.push({ place: `file ${h.file + 1} of the diff, line ${h.line}`, cls: h.cls, what: h.what });
      else hits.push({ place: `${files[h.file]}, line ${h.line}`, file: files[h.file], line: h.line, cls: h.cls, what: h.what });
    }

    for (const h of scan(classes, pr.branch)) hits.push({ place: "the pull request's branch name", cls: h.cls.name, what: h.cls.what });
    for (const h of scan(classes, pr.title)) hits.push({ place: "the pull request's title", cls: h.cls.name, what: h.cls.what });
    for (const h of scan(classes, pr.body)) hits.push({ place: `the pull request's body, line ${h.line}`, cls: h.cls.name, what: h.cls.what });

    // An earlier title the same as the title is read as the title, and a revision's line the same as
    // a line of the body as the body's; every other one is named by its time.
    const bodyNow = new Set(pr.body.split("\n").map((l) => l.replace(/\r$/, "")));
    const freshLine = (text, n) => {
      const line = text.split("\n")[n - 1];
      return line === undefined || !bodyNow.has(line.replace(/\r$/, ""));
    };
    const titles = earlier.title.filter((e) => e.text !== pr.title);
    for (const e of titles) {
      for (const h of scan(classes, e.text)) hits.push({ place: `the pull request's title before ${e.at}`, cls: h.cls.name, what: h.cls.what });
    }
    for (const e of earlier.body) {
      for (const h of scan(classes, e.text)) {
        if (freshLine(e.text, h.line)) hits.push({ place: `the pull request's body as it was at ${e.at}, line ${h.line}`, cls: h.cls.name, what: h.cls.what });
      }
    }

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
    for (const c of commits) {
      for (const who of ["author", "committer"]) {
        for (const h of scan(classes, c[who])) hits.push({ place: `commit ${c.sha}, ${who}`, cls: h.cls.name, what: h.cls.what });
      }
      for (const h of scan(classes, c.msg)) hits.push({ place: `commit ${c.sha}, message line ${h.line}`, cls: h.cls.name, what: h.cls.what });
    }

    // Each commit's own patch, read as the head diff is. What the head diff holds is not read again:
    // a line it adds to the same path is its hit already, and a path it holds is named, or not, as
    // it is there. A merge's patch is its remerge diff: what the merge's own commit changes from the
    // merge git would make of its parents, so a merge of the base reads none of the base's lines.
    const key = (path, a) => `${path}\0${a.line === 0 ? "" : "+"}\0${a.text}`;
    const held = new Set(diff.added.map((a) => key(files[a.file], a)));
    const heldNamed = new Set(fileHits.filter((h) => h.line === 0).map((h) => files[h.file]));
    // git log lists the newest first; the patches are read oldest first, so their hits come in the
    // order the history made them.
    for (const c of [...commits].reverse()) {
      const d = scanDiff(classes, git("show", "--format=", ...diffFlags, "--diff-merges=remerge", c.sha), binaryPaths(git(`--attr-source=${emptyTree}`, "show", "--format=", ...numstatFlags, "--diff-merges=remerge", c.sha)));
      const patchHits = findings(classes, d.files, d.added.filter((a) => !held.has(key(d.files[a.file], a)) && !unread(c.sha, d, a)), args.gitleaks, (i) => `commit ${c.sha}, file ${i + 1} of its patch`);
      const patchNamed = new Set(patchHits.filter((h) => h.line === 0).map((h) => h.file));
      d.files.forEach((p, i) => heldNamed.has(p) && patchNamed.add(i));
      for (const h of patchHits) {
        let place = `commit ${c.sha}, ${d.files[h.file]}, line ${h.line}`;
        if (h.line === 0) place = `commit ${c.sha}, the path of file ${h.file + 1} of its patch`;
        else if (patchNamed.has(h.file)) place = `commit ${c.sha}, file ${h.file + 1} of its patch, line ${h.line}`;
        hits.push({ place, cls: h.cls, what: h.what });
      }
    }

    // The private names list, read here, every file whole and binaries included. The clone must be checked
    // out at the head: a tracked file gone from disk is an error, never a file read as empty.
    if (args["names-list"]) {
      if (git("rev-parse", "HEAD").trim() !== pr.head) throw new Error("the names read wants the clone checked out at the pull request's head");
      namesRead = { files: 0 };
      const names = (a, text) => (a.includes("--stdin") && !(text ?? "").trim() ? [] : plainNames(secretRes, [...a, "--dir", args.repo], text, namesRead));
      const found = (place) => hits.push({ place, cls: "names", what: namesWhat });
      // --tree and not --base: --base reads each commit's patch through a capped pipe and refuses (exit 2) a
      // commit that adds a large binary, which would make a pull request that adds one unreadable. The
      // tree is read whole, and each commit's message and identities are read as text below.
      for (const h of names(["--tree"])) found(h.line === 0 ? `${h.place}, its path` : `${h.place}, byte ${h.byte}`);
      for (const h of names(["--stdin"], pr.branch)) found("the pull request's branch name");
      for (const h of names(["--stdin"], pr.title)) found("the pull request's title");
      for (const h of names(["--stdin"], pr.body)) found(`the pull request's body, line ${h.line}`);
      for (const e of titles) {
        for (const h of names(["--stdin"], e.text)) found(`the pull request's title before ${e.at}`);
      }
      for (const e of earlier.body) {
        for (const h of names(["--stdin"], e.text)) {
          if (freshLine(e.text, h.line)) found(`the pull request's body as it was at ${e.at}, line ${h.line}`);
        }
      }
      for (const c of commits) {
        for (const h of names(["--stdin"], `${c.author}\n${c.committer}`)) found(`commit ${c.sha}, its author or committer`);
        for (const h of names(["--stdin"], c.msg)) found(`commit ${c.sha}, message line ${h.line}`);
      }
    }

    if (args.gitleaks) {
      for (const f of gitleaks(args.gitleaks, pr.branch, undefined, "the pull request's branch name")) hits.push({ place: "the pull request's branch name", cls: "secret", what: secret(f) });
      for (const f of gitleaks(args.gitleaks, pr.title, undefined, "the pull request's title")) hits.push({ place: "the pull request's title", cls: "secret", what: secret(f) });
      for (const f of gitleaks(args.gitleaks, pr.body, undefined, "the pull request's body")) {
        hits.push({ place: `the pull request's body, line ${f.StartLine}`, cls: "secret", what: secret(f) });
      }
      for (const e of titles) {
        for (const f of gitleaks(args.gitleaks, e.text, undefined, `the pull request's title before ${e.at}`)) hits.push({ place: `the pull request's title before ${e.at}`, cls: "secret", what: secret(f) });
      }
      for (const e of earlier.body) {
        for (const f of gitleaks(args.gitleaks, e.text, undefined, `the pull request's body as it was at ${e.at}`)) {
          if (freshLine(e.text, f.StartLine)) hits.push({ place: `the pull request's body as it was at ${e.at}, line ${f.StartLine}`, cls: "secret", what: secret(f) });
        }
      }
      for (const c of commits) {
        for (const f of gitleaks(args.gitleaks, c.msg, undefined, `commit ${c.sha}, its message`)) {
          hits.push({ place: `commit ${c.sha}, message line ${f.StartLine}`, cls: "secret", what: secret(f) });
        }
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
  const revs = earlier.title.length + earlier.body.length;
  const scope = `${files.length} files, the branch name, the title, the body and ${commits.length} commits' messages, identities and patches, and ${revs} earlier revisions of the title and body${args.gitleaks ? ", with gitleaks" : ", without gitleaks"}${args["names-list"] ? ", with the names list" : ", without the names list"}`;
  const counts = {};
  for (const h of hits) counts[h.cls] = (counts[h.cls] ?? 0) + 1;
  const tally = Object.entries(counts)
    .map(([k, n]) => `${k} ${n}`)
    .join(", ");
  const line = hits.length ? `public-text: ${hits.length} hits (${tally}) over ${scope}` : `public-text: no hits over ${scope}`;
  out(line);
  // The names read says so in one fixed line: a count, never a path, a name or a list line.
  if (namesRead) out(`names read: ${namesRead.files} files, list present, ${hits.some((h) => h.cls === "names") ? `${hits.filter((h) => h.cls === "names").length} hits` : "no hit"}`);
  if (env.GITHUB_STEP_SUMMARY) appendFileSync(env.GITHUB_STEP_SUMMARY, `${line}\n`);
  return hits.length ? 1 : 0;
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
