// The screens, sizes, themes and states the sweeps draw
// (conformance/matrix.json), as they are read.
import * as z from "zod";

const themeSchema = z.enum(["light", "dark"]);
const sizeSchema = z.enum(["wide", "phone", "reflow"]);
const sweepSchema = z.enum([
  "axe-sweep",
  "keyboard-sweep",
  "focus-sweep",
  "stories",
  "narrow",
  "here-states",
]);
export type Sweep = z.infer<typeof sweepSchema>;

export const MatrixSchema = z.strictObject({
  themes: z.array(themeSchema).min(1),
  sizes: z.record(sizeSchema, z.int().positive()),
  sweeps: z.record(
    sweepSchema,
    z.strictObject({
      light: z.array(sizeSchema).min(1),
      dark: z.array(sizeSchema).min(1),
    }),
  ),
  /** Why a sweep draws a screen at fewer sizes in one theme than the other. */
  cuts: z.partialRecord(sweepSchema, z.string().min(20)),
  /** Each screen's stories, one for each state it is drawn in. */
  screens: z.record(z.string(), z.array(z.string()).min(1)),
  /** The pages that draw no view. */
  noView: z.array(z.string()).min(1),
});
export type Matrix = z.infer<typeof MatrixSchema>;
