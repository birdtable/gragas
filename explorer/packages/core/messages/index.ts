// The message module (web.content.1, .3, .9, .10): typed keys, plain English
// defaults as data, plurals through one function, a sentence as one key with
// parameters. A pure layer (web.structure.5): no document, window or storage.
import type { defaultMessages } from "./defaults.ts";
import { createSay, type Catalogue } from "./say.ts";

export type { Entry, PluralForms } from "./defaults.ts";
export { catalogueLanguage, defaultMessages } from "./defaults.ts";
export { pluralForm } from "./plural.ts";
export * from "./absent.ts";
export * from "./chained.ts";
export * from "./symbols.ts";
export * from "./data.ts";
export * from "./say.ts";

export type MessageKey = keyof typeof defaultMessages;

type Defaults = typeof defaultMessages;

type Names<S extends string> = S extends `${string}{${infer P}}${infer R}`
  ? P | Names<R>
  : never;

type Template<E> = E extends string
  ? E
  : E extends { readonly one: infer O; readonly other: infer T }
    ? O | T
    : never;

type ParamNames<K extends MessageKey> = Names<Template<Defaults[K]>>;

export type Params<K extends MessageKey> = Readonly<
  Record<ParamNames<K>, string | number>
>;

type Args<K extends MessageKey> = [ParamNames<K>] extends [never]
  ? []
  : [params: Params<K>];

export type Messages = <K extends MessageKey>(
  key: K,
  ...args: Args<K>
) => string;

// The typed face of the same function: the keys and parameters are checked
// where the call is written.
export function createMessages(
  locale: string,
  overrides: Catalogue = {},
): Messages {
  return createSay(locale, overrides);
}
