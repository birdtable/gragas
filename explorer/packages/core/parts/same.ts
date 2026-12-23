// Whether two values a row is drawn from read the same: plain objects and arrays
// by what they hold, everything else (a function, a Map, a class) by identity, so
// that what can't be read is drawn again.
export function same(a: Value, b: Value): boolean {
  return equal(a, b);
}

/** Anything a row is drawn from, said without `unknown` (ts.type-safety.5). */
type Value =
  object | string | number | boolean | bigint | symbol | null | undefined;

function equal(a: unknown, b: unknown): boolean {
  if (Object.is(a, b)) return true;
  if (!plain(a) || !plain(b)) return false;
  const keys = Object.keys(a);
  return (
    keys.length === Object.keys(b).length &&
    keys.every(
      (key) => key in b && equal(Reflect.get(a, key), Reflect.get(b, key)),
    )
  );
}

function plain(value: unknown): value is object {
  if (Array.isArray(value)) return true;
  if (typeof value !== "object" || value === null) return false;
  const proto: unknown = Object.getPrototypeOf(value);
  return proto === Object.prototype || proto === null;
}
