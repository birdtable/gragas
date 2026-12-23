// The rows made from the fixture release the Go side ships, for the
// view's stories and its browser test. Not part of the view's entry: nothing in
// the shipped package imports it.
import { rowsOf } from "../../test/rows.ts";

export const fixtureRows = rowsOf().rows;
