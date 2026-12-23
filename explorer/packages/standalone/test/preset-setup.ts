// The one setup every browser project runs before a test file (web.testing.4),
// so a picture of a failure turns on neither the day nor the machine: the clock
// starts at one instant and runs on from it, no motion is drawn, and the
// product's own fonts are loaded. A test that reads motion asks for it
// (commands.reducedMotion(false)).
import { vi } from "vitest";
import { commands } from "vitest/browser";

// Only Date is faked: timers, frames and performance.now stay the browser's.
vi.useFakeTimers({
  toFake: ["Date"],
  now: Date.parse("2027-01-01T12:00:00Z"),
  shouldAdvanceTime: true,
});

await commands.reducedMotion(true);

// The faces of tokens/src/fonts.css, added without a stylesheet, which some
// tests count.
const faces = [
  [
    "IBM Plex Sans",
    "400",
    new URL(
      "../../tokens/fonts/ibm-plex-sans/IBMPlexSans-Regular.woff2",
      import.meta.url,
    ),
  ],
  [
    "IBM Plex Sans",
    "500",
    new URL(
      "../../tokens/fonts/ibm-plex-sans/IBMPlexSans-Medium.woff2",
      import.meta.url,
    ),
  ],
  [
    "IBM Plex Sans",
    "600",
    new URL(
      "../../tokens/fonts/ibm-plex-sans/IBMPlexSans-SemiBold.woff2",
      import.meta.url,
    ),
  ],
  [
    "IBM Plex Mono",
    "400",
    new URL(
      "../../tokens/fonts/ibm-plex-mono/IBMPlexMono-Regular.woff2",
      import.meta.url,
    ),
  ],
  [
    "IBM Plex Mono",
    "500",
    new URL(
      "../../tokens/fonts/ibm-plex-mono/IBMPlexMono-Medium.woff2",
      import.meta.url,
    ),
  ],
] as const;

await Promise.all(
  faces.map(async ([family, weight, file]) => {
    const face = new FontFace(family, `url("${file.href}")`, { weight });
    document.fonts.add(await face.load());
  }),
);
