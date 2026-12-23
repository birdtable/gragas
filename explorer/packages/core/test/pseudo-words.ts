// A made-up language for the words, so a sentence written by hand shows: the
// message module's defaults are marked where they stand. Import this before
// anything that loads them: a `say` copies the words when its module loads.
// The catalogue alone: the module's index words some labels as it loads.
import { defaultMessages, type Entry } from "../messages/defaults.ts";

export const open = "[!! ";
const marked = (text: string): string => `${open}${text} !!]`;

const words: Record<string, Entry> = defaultMessages;
for (const [key, entry] of Object.entries(words)) {
  words[key] =
    typeof entry === "string"
      ? marked(entry)
      : { one: marked(entry.one ?? entry.other), other: marked(entry.other) };
}
