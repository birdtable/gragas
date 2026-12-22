// The atlas walked in the docs plugin's route (core/test/atlas-walk.ts), in the
// sample site, whose own history keeps the address.
import { walk, type Host } from "../../core/test/atlas-walk.ts";
import {
  folder,
  refuses,
  serveRulebook,
  shadowPage,
} from "../../element/test/atlas-element.ts";
import { memoryHistory, openSite } from "./sample-site.tsx";

const serve = serveRulebook();
let site: ReturnType<typeof openSite> | undefined;

const docs: Host = {
  name: "plugin-docs",
  refuses,
  load: ({ address, documents }) => {
    serve(documents);
    const history = memoryHistory(`/standards/explorer${address}`);
    return shadowPage(
      () => {
        site = openSite(`${folder}bundle.json`, history);
        return site.page;
      },
      () => decodeURIComponent(history.location.hash),
    );
  },
  close: () => {
    site?.close();
    site = undefined;
  },
};

walk(docs);
