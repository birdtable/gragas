// Copies the repository's LICENSE into the package it is run from. Each package
// other code imports runs it as its prepack script, so an archive holds the
// licence's text and the repository keeps one copy of it: pnpm adds a licence
// from the root of the workspace alone, and the workspace is a folder of the
// repository. The copy is ignored by git.
import "./gate-guard.ts";
import { copyFileSync } from "node:fs";

copyFileSync(new URL("../../LICENSE", import.meta.url), "LICENSE");
process.exitCode = 0;
