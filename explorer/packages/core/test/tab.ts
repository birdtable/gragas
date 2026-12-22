// The key press that moves focus to the next control. WebKit on macOS skips
// buttons and links with Tab unless the reader's own system setting says
// otherwise, which is that setting and not the page, so Option+Tab, which
// reaches them all, is pressed there.
import { server, userEvent } from "vitest/browser";

// The server's platform, never the user agent: WebKit on Linux calls itself a
// Mac.
const optionTab = server.platform === "darwin" && server.browser === "webkit";

export async function tab(): Promise<void> {
  if (optionTab) await userEvent.keyboard("{Alt>}{Tab}{/Alt}");
  else await userEvent.tab();
}
