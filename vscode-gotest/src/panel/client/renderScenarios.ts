// The Scenarios tab's markup, from the host's model: pure strings, embedded
// in the webview by source (see helpers.ts).
import type {
  CapabilityRow,
  ScenarioCard,
  ScenarioRow,
  ScenariosTab,
} from "../protocol.js";
import type { Helpers } from "./helpers.js";

export type ScenariosRender = ReturnType<typeof renderScenarios>;

export interface ScenariosUi {
  // Opened capabilities, and the rows the host sent for each.
  open: Record<string, boolean>;
  rows: Record<string, { rows: ScenarioRow[]; more?: number }>;
  // Scenario rows opened or closed by hand; a failing one opens by itself.
  scn: Record<string, boolean>;
}

export function renderScenarios(h: Helpers) {
  const { esc, slot, ibtn } = h;

  // A status as a word, as the Now tab shows a verdict.
  const WORD: Record<string, string> = {
    failing: "FAILING",
    ambiguous: "unclear match",
    unbound: "no test",
    "left-out": "not in this build",
    stale: "out of date",
    vacuous: "no assertion",
    "not-run": "not run",
    verified: "verified",
    bound: "has a test",
  };
  const TONE: Record<string, string> = {
    failing: "fail",
    verified: "pass",
    "not-run": "none",
    "left-out": "none",
    bound: "none",
  };
  const word = (status: string) =>
    `<span class="sw s-${TONE[status] ?? "warn"}">${esc(WORD[status] ?? status)}</span>`;

  const KIND: Record<ScenarioCard["kind"], string> = {
    failing: "FAILING",
    ambiguous: "UNCLEAR MATCH",
    unbound: "NO TEST",
    "left-out": "NOT IN THIS BUILD",
  };

  // A clause's mark: its tone as a glyph, and as a word for a reader. A
  // condition has no verdict of its own, so no question mark either.
  const MARK: Record<string, [string, string, string]> = {
    fail: ["fail", "✗", "failing"],
    pass: ["pass", "✓", "verified"],
  };
  const mark = (tone: string) => {
    const [cls, glyph, sr] = MARK[tone] ?? ["none", "·", "no verdict"];
    return `<span class="ic s-${cls}" aria-hidden="true">${glyph}</span><span class="sr">${sr}</span>`;
  };

  // A card's own actions are words, as the Now tab's cards have them.
  const act = (label: string, op: string, key: string, cls = "link") =>
    `<button type="button" class="${cls}" data-act="scenariosAct" data-op="${op}" data-key="${esc(key)}">${esc(label)}</button>`;

  // A row's actions are the list's icons, at its right: the spec, the test
  // and the behavior's row in Now. clause names the clause they go to.
  // A test this build leaves out opens, but has no row in Now.
  const acts = (
    key: string,
    name: string,
    spec: boolean,
    clause?: number,
    leftOut = false,
  ) =>
    `<span class="ractions kb">${spec ? ibtn("spec", `Open the spec of ${name}`, "scenariosAct", { op: "openSpec", key }) : ""}${
      clause === undefined
        ? leftOut
          ? ibtn("source", `Open the test of ${name}`, "scenariosAct", {
              op: "openTest",
              key,
            })
          : ""
        : ibtn("source", `Open the test of ${name}`, "scenariosAct", {
            op: "openTest",
            key,
            clause,
          }) +
          ibtn("reveal", `Show ${name} in Now`, "scenariosAct", {
            op: "showInNow",
            key,
            clause,
          })
    }</span>`;

  // A clause's line: its mark, its keyword and its words.
  const clauseLine = (
    key: string,
    c: ScenarioCard["clauses"][number],
    i: number,
  ) =>
    `${mark(c.tone)}<span class="kw">${esc(c.keyword)}</span><span class="lbl">${esc(c.text)}</span><span class="grow"></span>${c.at ? acts(key, c.text, false, i) : ""}`;

  // clauses are a card's lines.
  const clauses = (key: string, list: ScenarioCard["clauses"]): string =>
    `<div class="clauses">${list
      .map((c, i) => `<div class="clause">${clauseLine(key, c, i)}</div>`)
      .join("")}</div>`;

  // The button is the action that does something; the rest go somewhere.
  const card = (c: ScenarioCard): string => {
    // What this build leaves out can be opened, not run.
    const runs = c.test && c.kind !== "left-out";
    const cardActs = [
      runs ? act("Run", "run", c.key, "btn") : "",
      act("Open spec", "openSpec", c.key),
      c.test ? act("Open test", "openTest", c.key) : "",
      runs ? act("Show in Now", "showInNow", c.key) : "",
    ].join("");
    return `<article class="card k-${c.kind}" aria-label="${esc(KIND[c.kind])}: ${esc(c.title)}">
<div class="card-top"><span class="badge k-${c.kind}">${KIND[c.kind]}</span><span class="dim where">${esc(c.where)}</span></div>
<div class="card-name">${esc(c.title)}</div>${clauses(c.key, c.clauses)}${c.reason ? `<div class="reason t-warn">${esc(c.reason)}</div>` : ""}
<div class="acts">${cardActs}</div></article>`;
  };

  const chips = (m: ScenariosTab, pressed: string[]): string =>
    m.chips.length === 0
      ? ""
      : `<div class="chips" role="group" aria-label="Show only">${m.chips
          .map((c) => {
            const on = pressed.includes(c.status);
            return `<button type="button" class="chip c-${c.status}${on ? " on" : ""}" data-act="scenarioChip" data-status="${c.status}" aria-pressed="${on}"${c.tip ? ` data-tip="${esc(c.tip)}"` : ""}${c.count === 0 && !on ? " disabled" : ""}>${esc(c.label)} <strong>${c.count.toLocaleString("en-US")}</strong></button>`;
          })
          .join("")}</div>`;

  // scenario is one row of an opened capability, drawn as the Now list
  // draws a row: the arrow, the status as a word, the title, and its
  // clauses beneath it when open.
  const scenario = (r: ScenarioRow, ui: ScenariosUi): string => {
    const open = ui.scn[r.key] ?? r.status === "failing";
    const shown = r.clauses.findIndex((c) => !!c.at);
    return `<div class="ti k-scn lv-3 s-${TONE[r.status] ?? "warn"}${open ? " is-open" : ""}"><div class="tr"><button type="button" class="tr-main" data-act="scenarioRow" data-key="${esc(r.key)}" aria-expanded="${open}">${slot(open)}${word(r.status)}<span class="lbl">${esc(r.title)}</span></button>${acts(r.key, r.title, true, shown >= 0 ? shown : undefined, !!r.leftOut)}</div>${
      open
        ? `<div class="tg">${r.leftOut ? `<div class="ti-note lv-4 dim">${esc(r.leftOut)}</div>` : ""}${r.clauses
            .map(
              (c, i) =>
                `<div class="ti k-clause lv-4"><div class="tr static">${slot()}${clauseLine(r.key, c, i)}</div></div>`,
            )
            .join("")}</div>`
        : ""
    }</div>`;
  };

  // rows are an opened capability's scenarios, each requirement a line
  // above its own.
  const rows = (
    got: { rows: ScenarioRow[]; more?: number },
    ui: ScenariosUi,
  ): string => {
    const parts: string[] = [];
    let req: string | undefined;
    for (const r of got.rows) {
      if (r.requirement !== req) {
        req = r.requirement;
        parts.push(
          `<div class="ti k-req lv-2"><div class="tr static">${slot()}<span class="lbl suite">${esc(req)}</span></div></div>`,
        );
      }
      parts.push(scenario(r, ui));
    }
    if (got.rows.length === 0)
      parts.push(
        `<div class="ti-note lv-2 dim">None of its scenarios match the selected filters.</div>`,
      );
    if (got.more)
      parts.push(
        `<div class="ti-note lv-2 dim">${got.more.toLocaleString("en-US")} more ${got.more === 1 ? "scenario" : "scenarios"}. Use the filters above to narrow the list.</div>`,
      );
    return parts.join("");
  };

  // capability is a spec's row, as the Now list draws a directory's: open,
  // it stays at the top while its scenarios scroll.
  const capability = (c: CapabilityRow, ui: ScenariosUi): string => {
    const open = !!ui.open[c.key];
    const got = ui.rows[c.key];
    return `<div class="ti k-cap pin lv-1${open ? " is-open" : ""}"><button type="button" class="tr" data-act="scenariosCap" data-key="${esc(c.key)}" aria-expanded="${open}">${slot(open)}<span class="lbl dir-name">${esc(c.name)} <span class="dim">${c.requirements} ${c.requirements === 1 ? "requirement" : "requirements"}</span></span><span class="grow"></span><span class="counts t-${c.tone}" title="${esc(c.counts)}">${esc(c.counts)}</span></button>${
      open
        ? `<div class="tg">${got ? rows(got, ui) : `<div class="ti-note lv-2 dim">Loading…</div>`}</div>`
        : ""
    }</div>`;
  };

  const context = (m: ScenariosTab): string =>
    m.folders
      ? `<div class="ctx-top">${h.picker(m.folders, "scenarios")}</div>`
      : "";

  const body = (
    m: ScenariosTab,
    pressed: string[],
    ui: ScenariosUi,
  ): string => {
    if (m.empty) return h.empty(m.empty, "scenarios");
    const parts: string[] = [];
    if (m.notice)
      parts.push(`<div class="notice" role="status">${esc(m.notice)}</div>`);
    if (m.error) {
      parts.push(
        `<div class="notice warn" role="alert">The scenarios could not be read.<pre class="row-out">${esc(m.error)}</pre></div>`,
      );
      return parts.join("");
    }
    if (m.headline)
      parts.push(
        `<div class="headline"><h1>${esc(m.headline)}</h1>${m.sub ? `<p class="dim">${esc(m.sub)}</p>` : ""}</div>`,
      );
    parts.push(chips(m, pressed));
    if (m.cards.length > 0)
      parts.push(
        `${h.section("Needs attention")}${m.cards.map(card).join("")}`,
      );
    if (m.moreCards) parts.push(`<div class="dim">${esc(m.moreCards)}</div>`);
    parts.push(
      `<div class="section-head">${h.section("Capabilities")}<span class="dim">${esc(m.total)}</span></div>${
        m.capabilities.length > 0
          ? `<div class="list tree">${m.capabilities.map((c) => capability(c, ui)).join("")}</div>`
          : `<div class="dim">No scenario matches the selected filters.</div>`
      }`,
    );
    return parts.join("");
  };

  return { context, body, card, capability };
}
