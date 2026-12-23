// The screens, sizes, themes and states the sweeps draw
// (conformance/matrix.json): each sweep takes its cells from here.
import text from "../../../conformance/matrix.json?raw";
import { MatrixSchema, type Matrix, type Sweep } from "./matrix-schema.ts";

export const matrix: Matrix = MatrixSchema.parse(JSON.parse(text));
export const sizes = matrix.sizes;
export const schemes = matrix.themes;

/** The widths a sweep draws at: those of the first theme, which lacks none. */
export const widthsOf = (name: Sweep): number[] =>
  matrix.sweeps[name].light.map((s) => sizes[s]);

/** A sweep's themes and widths. */
export const cells = (
  name: Sweep,
): { theme: Matrix["themes"][number]; width: number }[] =>
  schemes.flatMap((t) =>
    matrix.sweeps[name][t].map((s) => ({ theme: t, width: sizes[s] })),
  );
