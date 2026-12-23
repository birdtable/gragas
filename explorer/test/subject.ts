// ts.gates.1: what a check walks. A walk that finds nothing is a failure with a
// sentence, so no check passes over an empty subject.
export function found<T>(items: T[], what: string): T[] {
  if (items.length === 0)
    throw new Error(`no ${what} found: a check of nothing is not a pass`);
  return items;
}
