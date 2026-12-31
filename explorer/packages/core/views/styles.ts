// The views' stylesheet as text, for a host that draws them in a shadow root
// (the element): the tokens, the parts and every view, in the order
// a page loads them. The bundler inlines each file (`?inline`), so importing
// this reads nothing at run time; the element adopts the text into its own
// root, where no rule reaches the host page. The fonts are left out: a font
// face declared in a shadow root does not load, so the host's fonts or the
// tokens' fallback stacks draw the text. page.css styles a harness's body and
// is left out too.
import tokens from "@gragas/tokens/tokens.css?inline";
import base from "../parts/base.css?inline";
import banner from "../parts/banner/banner.css?inline";
import copyable from "../parts/copyable-value/copyable-value.css?inline";
import count from "../parts/count/count.css?inline";
import dash from "../parts/dash/dash.css?inline";
import dialog from "../parts/dialog/dialog.css?inline";
import emptyFrame from "../parts/empty-frame/empty-frame.css?inline";
import errorFrame from "../parts/error-frame/error-frame.css?inline";
import filterBar from "../parts/filter-bar/filter-bar.css?inline";
import filterChip from "../parts/filter-chip/filter-chip.css?inline";
import filterSheet from "../parts/filter-sheet/filter-sheet.css?inline";
import headedSection from "../parts/headed-section/headed-section.css?inline";
import identifier from "../parts/identifier/identifier.css?inline";
import link from "../parts/link/link.css?inline";
import listTable from "../parts/list-table/list-table.css?inline";
import serverText from "../parts/server-text/server-text.css?inline";
import sidePanel from "../parts/side-panel/side-panel.css?inline";
import bar from "../parts/stacked-standing-bar/stacked-standing-bar.css?inline";
import statusMark from "../parts/status-mark/status-mark.css?inline";
import tabs from "../parts/tabs/tabs.css?inline";
import tile from "../parts/tile/tile.css?inline";
import attention from "./attention/attention.css?inline";
import changelog from "./changelog/changelog.css?inline";
import coverage from "./coverage/coverage.css?inline";
import health from "./health/health.css?inline";
import relations from "./relations/relations.css?inline";
import rule from "./rule/rule.css?inline";
import rulebooks from "./rulebooks/rulebooks.css?inline";
import rules from "./rules/rules-view.css?inline";
import standing from "./standing/standing.css?inline";
import terms from "./terms/terms.css?inline";
import tools from "./tools/tools.css?inline";

/** Every rule the views draw with, tokens first. */
export const viewStyles: string = [
  tokens,
  base,
  banner,
  copyable,
  count,
  dash,
  dialog,
  emptyFrame,
  errorFrame,
  filterBar,
  filterChip,
  filterSheet,
  headedSection,
  identifier,
  link,
  listTable,
  serverText,
  sidePanel,
  bar,
  statusMark,
  tabs,
  tile,
  attention,
  changelog,
  coverage,
  health,
  relations,
  rule,
  rulebooks,
  rules,
  standing,
  terms,
  tools,
].join("\n");
