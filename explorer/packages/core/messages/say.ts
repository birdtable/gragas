// The one function that turns a key and its parameters into words. A pure
// layer, like the rest of the message module.
import { defaultMessages, type Entry } from "./defaults.ts";
import { pluralForm } from "./plural.ts";

export type Catalogue = Readonly<Record<string, Entry>>;

const names = (text: string): string[] =>
  [...text.matchAll(/\{([^{}]*)\}/g)].map((m) => m[1] ?? "");

const forms = (entry: Entry): string[] =>
  typeof entry === "string" ? [entry] : Object.values(entry);

const placeholders = (entry: Entry): string[] =>
  [...new Set(forms(entry).flatMap(names))].sort();

// Why a catalogue differs from the defaults, one sentence each: a key it lacks,
// a key the defaults do not have, or a key whose placeholders differ. Every
// locale has the same keys and placeholders (web.content.10).
export function differences(
  catalogue: Catalogue,
  reference: Catalogue = defaultMessages,
): string[] {
  const found: string[] = [];
  for (const [key, entry] of Object.entries(reference)) {
    const other = catalogue[key];
    if (other === undefined) {
      found.push(`missing key ${key}`);
    } else if (
      placeholders(other).join(",") !== placeholders(entry).join(",")
    ) {
      found.push(
        `placeholders of ${key} are {${placeholders(other).join(", ")}}, want {${placeholders(entry).join(", ")}}`,
      );
    } else if ((typeof other === "string") !== (typeof entry === "string")) {
      found.push(`${key} is a plural in one catalogue and not in the other`);
    }
  }
  for (const key of Object.keys(catalogue)) {
    if (!(key in reference)) {
      found.push(`unknown key ${key}`);
    }
  }
  return found;
}

export type Values = Readonly<Record<string, string | number>>;

const fill = (key: string, text: string, params: Values): string =>
  text.replace(/\{([^{}]*)\}/g, (_whole, name: string) => {
    const value = params[name];
    if (value === undefined) {
      throw new RangeError(`message ${key} needs {${name}}`);
    }
    return String(value);
  });

// A host's override may carry some keys: each key it carries must keep the
// default's placeholders, or the module refuses it at boot.
export type Say = (key: string, params?: Values) => string;

export function createSay(locale: string, overrides: Catalogue = {}): Say {
  const catalogue: Catalogue = { ...defaultMessages, ...overrides };
  const problems = differences(catalogue);
  if (problems.length > 0) {
    throw new RangeError(`the messages for ${locale}: ${problems.join("; ")}`);
  }
  const say = (key: string, params: Values = {}): string => {
    const entry = catalogue[key];
    if (entry === undefined) {
      throw new RangeError(`no message ${key}`);
    }
    if (typeof entry === "string") {
      return fill(key, entry, params);
    }
    const count = params["count"];
    if (typeof count !== "number") {
      throw new RangeError(
        `message ${key} is a plural and needs a numeric {count}`,
      );
    }
    return fill(key, pluralForm(locale, count, entry), params);
  };
  return say;
}
