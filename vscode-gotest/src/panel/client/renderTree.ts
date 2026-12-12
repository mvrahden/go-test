// The behavior tree's markup: one line per row, its rows in a group below
// it, one arrow per row and the row's actions as icon buttons at its right.
// Pure strings, embedded in the webview by source (see helpers.ts).
import type { OutputLine } from "../protocol.js";
import type { Helpers } from "./helpers.js";
import type { TreeLogic, VRow } from "./tree.js";

export type TreeView = ReturnType<typeof renderTree>;

export function renderTree(h: Helpers) {
  const { esc, lines, icon, slot, ibtn } = h;

  // The words an action has, for its label and its menu item.
  const WORDS: Record<string, (name: string) => string> = {
    openBelow: (n) => `Open everything below ${n}`,
    closeBelow: (n) => `Close everything below ${n}`,
    copy: (n) => `Copy ${n} as Markdown`,
    run: (n) => `Run ${n}`,
    debug: (n) => `Debug ${n}`,
    source: (n) => `Open the source of ${n}`,
  };

  const MENU: Record<string, string> = {
    openBelow: "Open everything below",
    closeBelow: "Close everything below",
    copy: "Copy as Markdown",
    run: "Run",
    debug: "Debug",
    source: "Open source",
  };

  const WORD: Record<string, string> = {
    pass: "pass",
    fail: "FAIL",
    skip: "skip",
    none: "not run",
  };

  const tags = (r: VRow) =>
    (r.node?.tags ?? [])
      .map(
        (t) => ` <span class="tag t-${t.tone ?? "none"}">${esc(t.text)}</span>`,
      )
      .join("");

  const buttons = (r: VRow, T: TreeLogic) =>
    T.actions(r)
      .map((a) =>
        ibtn(a, WORDS[a](r.label), "treeAct", { op: a }, ` tabindex="-1"`),
      )
      .join("");

  const line = (r: VRow, T: TreeLogic, focus: string | undefined): string => {
    const n = r.node;
    const e = r.entry;
    let head = "";
    let counts = "";
    let time = "";
    switch (r.kind) {
      case "dir":
        if (e?.kind === "dir") {
          head = `<span class="lbl dir-name">${esc(r.label)} <span class="dim">${e.packages} ${e.packages === 1 ? "package" : "packages"}</span></span>`;
          counts = `<span class="counts t-${e.tone}">${esc(e.counts)}</span>`;
        }
        break;
      case "pkg":
        if (e?.kind === "pkg") {
          const c =
            e.matches !== undefined
              ? `${e.matches.toLocaleString("en-US")} ${e.matches === 1 ? "match" : "matches"} · ${e.counts}`
              : e.counts;
          head = `<span class="lbl mono">${esc(r.label)}</span>`;
          counts = `<span class="counts t-${e.tone}">${esc(c)}${e.note ? ` <span class="dim">· ${esc(e.note)}</span>` : ""}</span>`;
          time = `<span class="dim time">${esc(e.time)}</span>`;
        }
        break;
      case "leaf":
        head = `<span class="sw s-${esc(n!.s)}">${WORD[n!.s] ?? esc(n!.s)}</span><span class="lbl">${esc(r.label)}</span>${tags(r)}${n!.t ? ` <span class="dim dur">${esc(n!.t)}</span>` : ""}`;
        break;
      case "when":
        head = `<span class="lbl when">${esc(r.label)}</span>${tags(r)}`;
        break;
      case "fail":
        head = `${icon("fail")} <strong>${esc(r.label)}</strong>`;
        break;
      default:
        head = `${icon(n!.s)} <span class="lbl${r.kind === "suite" ? " suite" : ""}">${esc(r.label)}</span>${tags(r)}${n!.t ? ` <span class="dim dur">${esc(n!.t)}</span>` : ""}`;
        if (n!.n)
          counts = `<span class="counts t-${n!.nt ?? "none"}">${esc(n!.n)}</span>`;
    }
    return `<div class="tr${r.key === focus ? " focused" : ""}">${slot(r.expandable ? r.open : undefined)}${head}<span class="grow"></span><span class="ractions">${buttons(r, T)}</span>${counts}${time}</div>`;
  };

  const row = (
    r: VRow,
    T: TreeLogic,
    focus: string | undefined,
    first: string,
  ): string => {
    if (r.kind === "loading")
      return `<div class="ti-note lv-${Math.min(r.level, 12)} dim" role="none">${esc(r.label)}</div>`;
    const attrs = [
      `class="ti k-${r.kind} lv-${Math.min(r.level, 12)}${r.node ? ` s-${esc(r.node.s)}` : ""}"`,
      `role="treeitem"`,
      `aria-level="${r.level}"`,
      r.expandable ? `aria-expanded="${r.open}"` : "",
      `aria-label="${esc(r.label)}"`,
      `tabindex="${r.key === (focus ?? first) ? 0 : -1}"`,
      `data-key="${esc(r.key)}"`,
      r.pkg ? `data-pkg="${esc(r.pkg)}"` : "",
      r.pos !== undefined ? `data-pos="${esc(r.pos)}"` : "",
      r.node?.id ? `data-id="${esc(r.node.id)}"` : "",
      r.node?.loc
        ? `data-file="${esc(r.node.loc[0])}" data-line="${r.node.loc[1]}"`
        : "",
      r.kind === "pkg" && r.open && r.children[0]?.kind === "loading"
        ? `data-lazy="${esc(r.pkg!)}"`
        : "",
    ]
      .filter(Boolean)
      .join(" ");
    const out = r.node?.out
      ? `<pre class="row-out">${lines(r.node.out)}</pre>`
      : r.lines
        ? `<pre class="row-out">${lines(r.lines as OutputLine[])}</pre>`
        : "";
    const kids =
      r.children.length > 0
        ? `<div role="group">${r.children.map((c) => row(c, T, focus, first)).join("")}</div>`
        : "";
    return `<div ${attrs}>${line(r, T, focus)}${out}${kids}</div>`;
  };

  // tree is the whole list; the focused row, else the first, is its one
  // tab stop.
  const tree = (
    rows: VRow[],
    T: TreeLogic,
    focus: string | undefined,
  ): string => {
    if (rows.length === 0) return "";
    const present = focus !== undefined && !!T.find(rows, focus);
    return rows
      .map((r) => row(r, T, present ? focus : undefined, rows[0].key))
      .join("");
  };

  // menu is a row's actions as menu items, Copy with its shortcut.
  const menu = (r: VRow, T: TreeLogic, mac: boolean): string =>
    T.menuItems(r)
      .map((a) =>
        a === "-"
          ? `<div class="menu-sep" role="separator"></div>`
          : `<button type="button" role="menuitem" class="menu-item" data-act="ctxItem" data-op="${a}" data-key="${esc(r.key)}"><span>${MENU[a]}</span>${a === "copy" ? `<span class="dim kbd">${mac ? "⌘C" : "Ctrl+C"}</span>` : ""}</button>`,
      )
      .join("");

  return { tree, menu, WORDS };
}
