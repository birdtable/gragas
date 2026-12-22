// The rows made from the bundle the Go side ships as its fixture, for the
// view's stories and its browser test. Not part of the view's entry: nothing in
// the shipped package imports it.
import { rowsOf } from "../../test/rows.ts";

export const fixtureRows = rowsOf().rows;
