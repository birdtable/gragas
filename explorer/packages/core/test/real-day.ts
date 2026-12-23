// The real time, for a check that asks whether an excuse has ended. The setup of
// the browser projects fixes Date (standalone/test/preset-setup.ts), and
// against its day no end after it would ever come; performance's clock it leaves
// as the browser's.
import { vi } from "vitest";

export const realNow = (): Date =>
  new Date(performance.timeOrigin + performance.now());

/** The real day `days` from today, as a list writes an end, for a plant: it asks
 * the runner for the time, not the clock above, so it can find that one wrong. */
export const realDay = (days: number): string =>
  new Date(vi.getRealSystemTime() + days * 86_400_000)
    .toISOString()
    .slice(0, 10);
