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
}

export function renderScenarios(h: Helpers) {
  const { esc, button } = h;

  // A status as a word, as the Now tab shows a verdict.
  const WORD: Record<string, string> = {
    failing: "FAILING",
    ambiguous: "ambiguous",
    unbound: "unbound",
    stale: "stale",
    vacuous: "vacuous",
    "not-run": "not run",
    verified: "verified",
    bound: "bound",
  };
  const TONE: Record<string, string> = {
    failing: "fail",
    verified: "pass",
    "not-run": "none",
    bound: "none",
  };
  const word = (status: string) =>
    `<span class="sw s-${TONE[status] ?? "warn"}">${esc(WORD[status] ?? status)}</span>`;

  const KIND: Record<ScenarioCard["kind"], string> = {
    failing: "FAILING",
    ambiguous: "AMBIGUOUS",
    unbound: "UNBOUND",
  };

  // A clause's mark: its tone as a glyph, and as a word for a reader.
  const MARK: Record<string, [string, string, string]> = {
    fail: ["fail", "✗", "failing"],
    pass: ["pass", "✓", "verified"],
  };
  const mark = (tone: string) => {
    const [cls, glyph, sr] = MARK[tone] ?? ["none", "·", "no verdict"];
    return `<span class="cm s-${cls}" aria-hidden="true">${glyph}</span><span class="sr">${sr}</span>`;
  };

  const act = (
    label: string,
    op: string,
    key: string,
    cls = "link",
    clause?: number,
  ) =>
    `<button type="button" class="${cls}" data-act="scenariosAct" data-op="${op}" data-key="${esc(key)}"${clause === undefined ? "" : ` data-clause="${clause}"`}>${esc(label)}</button>`;

  const clauses = (key: string, list: ScenarioCard["clauses"]): string =>
    `<div class="clauses">${list
      .map(
        (c, i) =>
          `<div class="row clause">${mark(c.tone)}<span class="kw">${esc(c.keyword)}</span> <span class="lbl">${esc(c.text)}</span>${
            c.at
              ? `<span class="row-acts">${act("Open test", "openTest", key, "act", i)}${act("Show in Now", "showInNow", key, "act", i)}</span>`
              : ""
          }</div>`,
      )
      .join("")}</div>`;

  const card = (c: ScenarioCard): string => {
    const acts = [
      act("Open spec", "openSpec", c.key, "btn"),
      c.test ? act("Open test", "openTest", c.key) : "",
      c.test ? act("Show in Now", "showInNow", c.key) : "",
      c.test ? act("Run", "run", c.key) : "",
    ].join("");
    return `<article class="card k-${c.kind}" aria-label="${esc(KIND[c.kind])}: ${esc(c.title)}">
<div class="card-top"><span class="badge k-${c.kind}">${KIND[c.kind]}</span><span class="dim where">${esc(c.where)}</span></div>
<div class="card-name">${esc(c.title)}</div>${clauses(c.key, c.clauses)}${c.reason ? `<div class="reason t-warn">${esc(c.reason)}</div>` : ""}
<div class="acts">${acts}</div></article>`;
  };

  const chips = (m: ScenariosTab, pressed: string[]): string =>
    m.chips.length === 0
      ? ""
      : `<div class="chips" role="group" aria-label="Show only">${m.chips
          .map((c) => {
            const on = pressed.includes(c.status);
            return `<button type="button" class="chip c-${c.status}${on ? " on" : ""}" data-act="scenarioChip" data-status="${c.status}" aria-pressed="${on}"${c.count === 0 && !on ? " disabled" : ""}>${esc(c.label)} <strong>${c.count.toLocaleString("en-US")}</strong></button>`;
          })
          .join("")}</div>`;

  // rows are an opened capability's scenarios under their requirements.
  const rows = (got: { rows: ScenarioRow[]; more?: number }): string => {
    const parts: string[] = [];
    let req: string | undefined;
    for (const r of got.rows) {
      if (r.requirement !== req) {
        req = r.requirement;
        parts.push(`<div class="req eyebrow">${esc(req)}</div>`);
      }
      const shown = r.clauses.findIndex((c) => !!c.at);
      parts.push(
        `<details class="branch scn"><summary class="row">${word(r.status)} <span class="lbl">${esc(r.title)}</span><span class="row-acts">${act("Open spec", "openSpec", r.key, "act")}${shown >= 0 ? act("Open test", "openTest", r.key, "act", shown) + act("Show in Now", "showInNow", r.key, "act", shown) : ""}</span></summary>${clauses(r.key, r.clauses)}</details>`,
      );
    }
    if (got.rows.length === 0)
      parts.push(
        `<div class="dim">No scenario of it shows under the chips.</div>`,
      );
    if (got.more)
      parts.push(
        `<div class="dim">${got.more.toLocaleString("en-US")} more ${got.more === 1 ? "scenario" : "scenarios"}; the chips narrow the list.</div>`,
      );
    return parts.join("");
  };

  const capability = (c: CapabilityRow, ui: ScenariosUi): string => {
    const open = !!ui.open[c.key];
    const got = ui.rows[c.key];
    return `<button type="button" class="pkg-head" data-act="scenariosCap" data-key="${esc(c.key)}" aria-expanded="${open}"><svg class="chev${open ? " open" : ""}" aria-hidden="true" width="12" height="12" viewBox="0 0 12 12"><path d="M4 2l4 4-4 4"/></svg><span class="name">${esc(c.name)} <span class="dim">${c.requirements} ${c.requirements === 1 ? "requirement" : "requirements"}</span></span><span class="counts t-${c.tone}">${esc(c.counts)}</span></button>${
      open
        ? `<div class="pkg-tree">${got ? rows(got) : `<div class="dim pad">Loading…</div>`}</div>`
        : ""
    }`;
  };

  const context = (m: ScenariosTab): string => {
    const picker = m.folders
      ? `<label class="field"><span class="dim">Folder</span> <select data-change="folder" data-scope="scenarios">${m.folders
          .map(
            (f) =>
              `<option value="${esc(f.path)}"${f.selected ? " selected" : ""}>${esc(f.label)}</option>`,
          )
          .join("")}</select></label>`
      : "";
    return picker ? `<div class="ctx-top">${picker}</div>` : "";
  };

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
          ? `<div class="list">${m.capabilities.map((c) => capability(c, ui)).join("")}</div>`
          : `<div class="dim">No scenario shows under the chips.</div>`
      }`,
    );
    return parts.join("");
  };

  return { context, body, card, capability };
}
