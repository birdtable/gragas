// The plant: the iframe build with a module of the here view imported into
// its entry, as a slip in compose-embed.ts would. The gate must turn red on it.
import { fileURLToPath } from "node:url";
import { mergeConfig, type Plugin } from "vite";
import embed from "../vite.embed.config.ts";
import { listModules } from "./module-list.ts";

const planted = fileURLToPath(
  new URL("../src/here/planted.ts", import.meta.url),
);

function plantHere(): Plugin {
  return {
    name: "gragas-plant-here",
    enforce: "pre",
    resolveId(source) {
      return source === "gragas:planted-here" ? planted : null;
    },
    load(id) {
      return id === planted
        ? 'Reflect.set(globalThis, "planted", "here");'
        : null;
    },
    transform(code, id) {
      return id.endsWith("/src/entry-embed.ts")
        ? `import "gragas:planted-here";\n${code}`
        : null;
    },
  };
}

export default mergeConfig(embed, { plugins: [plantHere(), listModules()] });
