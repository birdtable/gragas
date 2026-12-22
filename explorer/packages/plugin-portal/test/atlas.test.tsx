// The atlas walked in the portal plugin's page (core/test/atlas-walk.ts), in the
// sample portal, whose URL keeps the address.
import { walk, type Host } from "../../core/test/atlas-walk.ts";
import {
  refuses,
  serveRulebook,
  shadowPage,
} from "../../element/test/atlas-element.ts";
import { openPortal } from "./sample-portal.tsx";

const serve = serveRulebook();
const start = `${window.location.pathname}${window.location.search}`;
let portal: ReturnType<typeof openPortal> | undefined;

const portalHost: Host = {
  name: "plugin-portal",
  refuses,
  load: ({ address, documents }) => {
    serve(documents);
    // Replaced, not pushed: a walk of pushes would meet the browser's limit
    // (history-limit.ts).
    window.history.replaceState(null, "", `/standards${address.slice(1)}`);
    return shadowPage(
      () => {
        portal = openPortal();
        return portal.page;
      },
      () =>
        decodeURIComponent(
          `${window.location.pathname}${window.location.search}`,
        ),
    );
  },
  close: () => {
    portal?.close();
    portal = undefined;
    window.history.replaceState(null, "", start);
  },
};

walk(portalHost);
