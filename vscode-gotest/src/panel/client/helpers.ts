// The webview's string helpers. Every factory under client/ is embedded in
// the panel's document by its source, so it may use its parameters and the
// webview's globals only: no imports but types.
import type { OutputLine } from "../protocol.js";

export type Helpers = ReturnType<typeof clientHelpers>;

export function clientHelpers() {
  // esc makes any text safe as HTML content or a quoted attribute.
  const esc = (s: unknown): string =>
    String(s ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");

  const data = (d: Record<string, string | number | undefined>): string =>
    Object.keys(d)
      .filter((k) => d[k] !== undefined)
      .map((k) => ` data-${k}="${esc(d[k])}"`)
      .join("");

  // line is an output line, its file:line tokens as links to the source.
  const line = (segs: OutputLine): string =>
    segs
      .map((s) =>
        typeof s === "string"
          ? esc(s)
          : `<a class="src-link" href="#" data-act="goTo"${data({ file: s[1], line: s[2] })}>${esc(s[0])}</a>`,
      )
      .join("");

  const lines = (ls: OutputLine[]): string => ls.map(line).join("\n");

  // button is a real button: an act and what it acts on, or a label alone.
  const button = (
    label: string,
    act: string,
    d: Record<string, string | number | undefined> = {},
    cls = "link",
    extra = "",
  ): string =>
    `<button type="button" class="${cls}" data-act="${esc(act)}"${data(d)}${extra}>${esc(label)}</button>`;

  const STATUS: Record<string, [string, string]> = {
    pass: ["✓", "passed"],
    fail: ["✗", "failed"],
    skip: ["~", "skipped"],
    none: ["?", "not run"],
  };

  // icon is a status as a glyph and, for a screen reader, a word.
  const icon = (status: string): string => {
    const [glyph, word] = STATUS[status] ?? STATUS.none;
    return `<span class="ic s-${esc(status)}" aria-hidden="true">${glyph}</span><span class="sr">${word}</span>`;
  };

  // chev is the one arrow a row that opens has: right, and down when open.
  const chev = (open: boolean): string =>
    `<svg class="chev${open ? " open" : ""}" aria-hidden="true" width="12" height="12" viewBox="0 0 12 12"><path d="M4 2l4 4-4 4"/></svg>`;

  // slot is a row's arrow column, empty on a row that does not open.
  const slot = (open?: boolean): string =>
    `<span class="chev-slot">${open === undefined ? "" : chev(open)}</span>`;

  const svg = (body: string) =>
    `<svg aria-hidden="true" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3">${body}</svg>`;

  // Shaped like VS Code's expand-all, collapse-all, copy, run, debug,
  // go-to-file, book and target codicons.
  const ICON: Record<string, string> = {
    openBelow: svg(
      `<rect x="2.5" y="2.5" width="8" height="8"/><path d="M5 13.5h8.5V5"/><path d="M6.5 4.5v4M4.5 6.5h4"/>`,
    ),
    closeBelow: svg(
      `<rect x="2.5" y="2.5" width="8" height="8"/><path d="M5 13.5h8.5V5"/><path d="M4.5 6.5h4"/>`,
    ),
    copy: svg(
      `<rect x="5.5" y="5.5" width="8" height="8"/><path d="M10.5 5V2.5h-8v8H5"/>`,
    ),
    run: svg(`<path d="M4.5 3l8 5-8 5z"/>`),
    debug: svg(`<path d="M4.5 4l6 4-6 4z"/><circle cx="12" cy="12" r="2"/>`),
    source: svg(`<path d="M3.5 2.5h6l3 3v8h-9z"/><path d="M9.5 2.5v3h3"/>`),
    spec: svg(
      `<path d="M8 4.5C6.4 3.4 4.4 3.1 2.5 3.4v8.8c1.9-.3 3.9 0 5.5 1.1 1.6-1.1 3.6-1.4 5.5-1.1V3.4c-1.9-.3-3.9 0-5.5 1.1z"/><path d="M8 4.5v8.8"/>`,
    ),
    reveal: svg(
      `<circle cx="8" cy="8" r="4"/><path d="M8 1.5v3M8 11.5v3M1.5 8h3M11.5 8h3"/>`,
    ),
  };

  // ibtn is a row's action as an icon. Its words are its label, which the
  // stylesheet shows as its tooltip: a webview does not always show a title.
  const ibtn = (
    icon: string,
    words: string,
    act: string,
    d: Record<string, string | number | undefined> = {},
    extra = "",
  ): string =>
    `<button type="button" class="ibtn" data-act="${esc(act)}"${data(d)}${extra} aria-label="${esc(words)}">${ICON[icon]}</button>`;

  // fold is a row that opens what it counts beneath it, the whole row the
  // button; hint says what a row that only opens brings.
  const fold = (
    text: string,
    act: string,
    open: boolean,
    d: Record<string, string | number | undefined> = {},
    hint = "",
  ): string =>
    `<button type="button" class="fold" data-act="${esc(act)}"${data(d)} aria-expanded="${open}">${slot(open)}<span class="lbl">${esc(text)}</span>${hint ? `<span class="grow"></span><span class="link-text">${esc(hint)}</span>` : ""}</button>`;

  // picker chooses the workspace folder a tab shows, where there are several.
  const picker = (
    folders: { path: string; label: string; selected: boolean }[] | undefined,
    scope: string,
  ): string =>
    folders
      ? `<label class="field"><span class="dim">Folder</span> <select data-change="folder" data-scope="${esc(scope)}">${folders
          .map(
            (f) =>
              `<option value="${esc(f.path)}"${f.selected ? " selected" : ""}>${esc(f.label)}</option>`,
          )
          .join("")}</select></label>`
      : "";

  const section = (title: string, extra = ""): string =>
    `<h2 class="eyebrow">${esc(title)}</h2>${extra}`;

  const empty = (
    e: { title: string; text: string; action?: { act: string; label: string } },
    scope = "",
  ): string =>
    `<div class="empty"><h1>${esc(e.title)}</h1><p>${esc(e.text)}</p>${
      e.action
        ? button(
            e.action.label,
            e.action.act,
            { scope: scope || undefined },
            "primary",
          )
        : ""
    }</div>`;

  return {
    esc,
    data,
    line,
    lines,
    button,
    icon,
    chev,
    slot,
    ibtn,
    fold,
    picker,
    section,
    empty,
  };
}
