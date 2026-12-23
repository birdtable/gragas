// What the data regions say: the catalogue's frames, filled from plain values,
// so every screen words a state the same way.
import { createSay } from "./say.ts";
import { catalogueLanguage } from "./defaults.ts";

const say = createSay(catalogueLanguage);

export const unreleasedMark = say("frame.unreleased");

export function missingFrame(file: string): string {
  const key = file === "rows.json" ? "frame.missing.rows" : "frame.missing";
  return say(key, { file });
}

export function noRowsFrame(file: string): string {
  return say("frame.no-rows", { file });
}

export function notReadyFrame(
  file: string,
  documentVersion: string,
  readerVersion: string,
): string {
  const key = file === "rows.json" ? "frame.not-ready.rows" : "frame.not-ready";
  return say(key, {
    file,
    written: documentVersion,
    reader: readerVersion,
  });
}

export function otherReleaseBanner(
  reportRelease: string,
  rulebookRelease: string,
): string {
  return say("frame.other-release", {
    report: reportRelease,
    rulebook: rulebookRelease,
  });
}

export const otherReleaseMark = say("frame.other-release.mark");

export function staleBanner(ageMs: number): string {
  const count = Math.floor(ageMs / 60_000);
  return count < 1 ? say("frame.stale.now") : say("frame.stale", { count });
}

export const retryLabel = say("frame.retry");
