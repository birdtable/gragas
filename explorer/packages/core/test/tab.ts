// The key press that moves focus to the next control. WebKit on macOS and on
// Windows skips links with Tab unless the reader's own setting says otherwise,
// which is that setting and not the page, so Option+Tab (Alt+Tab to the
// browser), which reaches them all, is pressed there.
import { server, userEvent } from "vitest/browser";

// The server's platform, never the user agent: WebKit on Linux calls itself a
// Mac.
const optionTab = server.platform !== "linux" && server.browser === "webkit";

export async function tab(): Promise<void> {
  if (optionTab) await userEvent.keyboard("{Alt>}{Tab}{/Alt}");
  else await userEvent.tab();
}
