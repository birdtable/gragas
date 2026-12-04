// The iframe build as the package builds it, plus the module listing.
import { mergeConfig } from "vite";
import embed from "../vite.embed.config.ts";
import { listModules } from "./module-list.ts";

export default mergeConfig(embed, { plugins: [listModules()] });
