// The Scenarios tab's data: the document the CLI wrote, laid out as chips,
// cards and capability rows. Statuses, places and reasons are the CLI's;
// this only counts, orders and words them.
import {
  MESSAGE_BUDGET,
  type CapabilityRow,
  type Picker,
  type ScenarioCard,
  type ScenarioChip,
  type ScenarioRow,
  type ScenariosTab,
  type Tone,
} from "./panel/protocol.js";
import type {
  Scenario,
  ScenarioClause,
  ScenariosDocument,
  ScenarioStatus,
} from "./scenariosModel.js";
import type { ScenariosState } from "./scenariosScope.js";

export const NO_SPECS_TITLE = "No scenarios in this folder";

export interface ScenariosFilter {
  filters: ScenarioStatus[];
  query: string;
}

// The chips' order: what needs a look first.
const CHIP_ORDER: readonly [ScenarioStatus, string][] = [
  ["failing", "Failing"],
  ["ambiguous", "Ambiguous"],
  ["unbound", "Unbound"],
  ["stale", "Stale"],
  ["vacuous", "Vacuous"],
  ["not-run", "Not run"],
  ["verified", "Verified"],
  ["bound", "Bound"],
];

const WORDS: Record<string, string> = { "not-run": "not run" };

const CARD_KINDS: readonly ScenarioCard["kind"][] = [
  "failing",
  "ambiguous",
  "unbound",
];
const CARD_LIMIT = 6;

// A capability that holds one of these needs a look.
const HOT = new Set<string>(["failing", "ambiguous", "unbound", "stale"]);

const plural = (n: number, noun: string, many = `${noun}s`) =>
  `${n} ${n === 1 ? noun : many}`;

const keyOf = (s: Scenario) => `${s.file}:${s.line}`;

function toneOf(status: string | undefined): Tone {
  if (status === "failing") return "fail";
  if (status === "verified") return "pass";
  return "none";
}

function matches(s: Scenario, opts: ScenariosFilter): boolean {
  if (opts.filters.length > 0 && !opts.filters.includes(s.status)) return false;
  const q = opts.query.trim().toLowerCase();
  if (!q) return true;
  return [
    s.title,
    s.requirement,
    s.capability,
    ...s.conditions.map((c) => c.text),
    ...s.clauses.map((c) => c.text),
  ].some((t) => t.toLowerCase().includes(q));
}

// atOf is where a clause's behavior is declared: the one that failed, else
// the first.
function atOf(c: ScenarioClause): [string, number] | undefined {
  const p = c.its.find((x) => x.status === "failing") ?? c.its[0];
  return p ? [p.file, p.line] : undefined;
}

function clausesOf(s: Scenario): ScenarioCard["clauses"] {
  return [...s.conditions, ...s.clauses].map((c) => {
    const at = atOf(c);
    return {
      keyword: c.keyword,
      text: c.text,
      tone: toneOf(c.status),
      ...(at ? { at } : {}),
    };
  });
}

// testOf is the test a card opens: the behavior that failed, else the
// group that states the conditions, else the first behavior.
function testOf(s: Scenario): ScenarioCard["test"] {
  const its = s.clauses.flatMap((c) => c.its);
  const p = its.find((x) => x.status === "failing") ?? s.whens[0] ?? its[0];
  return p ? { pkg: p.package, file: p.file, line: p.line } : undefined;
}

function cardOf(s: Scenario, kind: ScenarioCard["kind"]): ScenarioCard {
  return {
    key: keyOf(s),
    kind,
    where: `${s.capability} / ${s.requirement}`,
    title: s.title,
    clauses: clausesOf(s),
    ...(s.problem ? { reason: s.problem } : {}),
    spec: [s.file, s.line],
    ...(testOf(s) ? { test: testOf(s) } : {}),
  };
}

// countsText words statuses counted, in the chips' order.
function countsText(counts: Map<string, number>): string {
  const parts: string[] = [];
  for (const [status] of CHIP_ORDER) {
    const n = counts.get(status) ?? 0;
    if (n > 0) parts.push(`${n} ${WORDS[status] ?? status}`);
  }
  return parts.join(" · ");
}

function capabilityOf(name: string, list: Scenario[]): CapabilityRow {
  const counts = new Map<string, number>();
  for (const s of list) counts.set(s.status, (counts.get(s.status) ?? 0) + 1);
  const has = (st: string) => (counts.get(st) ?? 0) > 0;
  const tone: Tone = has("failing")
    ? "fail"
    : has("ambiguous") || has("unbound") || has("stale") || has("vacuous")
      ? "warn"
      : has("verified")
        ? "pass"
        : "none";
  return {
    key: name,
    name,
    requirements: new Set(list.map((s) => s.requirement)).size,
    counts: countsText(counts),
    tone,
    hot: list.some((s) => HOT.has(s.status)),
  };
}

// attentionOf is the tab's badge: the failing and ambiguous scenarios.
export function attentionOf(doc: ScenariosDocument): number {
  const st = doc.summary.statuses;
  return (st.failing ?? 0) + (st.ambiguous ?? 0);
}

function headlineOf(doc: ScenariosDocument): string {
  const st = doc.summary.statuses;
  const n = doc.summary.scenarios;
  const attention = attentionOf(doc);
  if (attention > 0)
    return `${attention} of ${plural(n, "scenario")} failing or ambiguous`;
  if ((st.unbound ?? 0) > 0)
    return `${st.unbound} of ${plural(n, "scenario")} unbound`;
  if ((st.verified ?? 0) === n) return `All ${plural(n, "scenario")} verified`;
  return `${plural(n, "scenario")}, none failing`;
}

function subOf(doc: ScenariosDocument): string {
  if (doc.evidence === "none")
    return "Judged from source alone: run the tests for verdicts.";
  return "Judged by the newest verdicts of the Now tab.";
}

// incompleteMethods counts the methods the CLI's notes name: a method has a
// note for each place the source cannot read, each "Suite.Method:
// file:line:col: why", and suites of one name in two files are two methods.
export function incompleteMethods(notes: string[]): number {
  const seen = new Set<string>();
  for (const note of notes) {
    const m = /^(.*?): (.*?):/.exec(note);
    seen.add(m ? `${m[1]}\0${m[2]}` : note);
  }
  return seen.size;
}

function noticeOf(doc: ScenariosDocument): string | undefined {
  const parts: string[] = [];
  if (doc.unreadable.length > 0)
    parts.push(
      `${plural(doc.unreadable.length, "package")} could not be read: ${doc.unreadable.join(", ")}.`,
    );
  // The note matters only beside a scenario it could explain.
  const methods = incompleteMethods(doc.incomplete);
  const unbound = doc.summary.statuses.unbound ?? 0;
  if (methods > 0 && unbound > 0)
    parts.push(
      `${plural(unbound, "unbound scenario")} may still have a test: ${methods === 1 ? "1 test method names" : `${methods} test methods name`} behaviors only while running, and scenarios are matched to tests by reading the source. Write a behavior's name as plain text, and a table's rows out, to have it matched.`,
    );
  return parts.length > 0 ? parts.join(" ") : undefined;
}

// failedScenariosTab is the tab when its model could not be built.
export function failedScenariosTab(error: string): ScenariosTab {
  return {
    busy: false,
    error,
    chips: [],
    cards: [],
    capabilities: [],
    total: "",
    attention: 0,
  };
}

// buildScenariosTab lays the document out: chips, the cards that need a
// look, and one row per capability; a capability's scenarios travel apart.
export function buildScenariosTab(
  doc: ScenariosDocument,
  opts: ScenariosFilter,
): ScenariosTab {
  const st = doc.summary.statuses;
  const chips: ScenarioChip[] = CHIP_ORDER.map(([status, label]) => ({
    status,
    label,
    count: st[status] ?? 0,
  })).filter((c) => c.status !== "bound" || c.count > 0);
  const attention = attentionOf(doc);
  const shown = doc.scenarios.filter((s) => matches(s, opts));

  const cards: ScenarioCard[] = [];
  const left: string[] = [];
  for (const kind of CARD_KINDS) {
    const of = shown.filter((s) => s.status === kind);
    const room = Math.max(0, CARD_LIMIT - cards.length);
    cards.push(...of.slice(0, room).map((s) => cardOf(s, kind)));
    if (of.length > room) left.push(`${of.length - room} more ${kind}`);
  }

  const byCap = new Map<string, Scenario[]>();
  for (const s of shown) {
    const list = byCap.get(s.capability);
    if (list) list.push(s);
    else byCap.set(s.capability, [s]);
  }
  const capabilities = Array.from(byCap, ([name, list]) =>
    capabilityOf(name, list),
  ).sort((a, b) =>
    a.hot !== b.hot
      ? a.hot
        ? -1
        : 1
      : a.name < b.name
        ? -1
        : a.name > b.name
          ? 1
          : 0,
  );
  const allCaps = new Set(doc.scenarios.map((s) => s.capability)).size;

  if (doc.scenarios.length === 0)
    return {
      busy: false,
      notice: noticeOf(doc),
      empty: {
        title: NO_SPECS_TITLE,
        text: `${plural(doc.specs.length, "spec file")} read, and none holds a scenario.`,
      },
      chips: [],
      cards: [],
      capabilities: [],
      total: "",
      attention,
    };
  return {
    busy: false,
    notice: noticeOf(doc),
    headline: headlineOf(doc),
    sub: subOf(doc),
    chips,
    cards,
    moreCards:
      left.length > 0
        ? `And ${left.join(", ")}; the chips narrow the list to them.`
        : undefined,
    capabilities,
    total: `${plural(doc.summary.scenarios, "scenario")} in ${plural(allCaps, "capability", "capabilities")}`,
    attention,
  };
}

// capabilityRows are one capability's scenarios, as many as fit one message;
// more counts the rest.
export function capabilityRows(
  doc: ScenariosDocument,
  key: string,
  opts: ScenariosFilter,
): { rows: ScenarioRow[]; more?: number } {
  const list = doc.scenarios.filter(
    (s) => s.capability === key && matches(s, opts),
  );
  const rows: ScenarioRow[] = [];
  // The envelope with the largest count it can carry, then each row and
  // its comma.
  let size = JSON.stringify({
    type: "scenariosCapability",
    key,
    rows: [],
    more: list.length,
  }).length;
  for (const s of list) {
    const row: ScenarioRow = {
      key: keyOf(s),
      requirement: s.requirement,
      title: s.title,
      status: s.status,
      spec: [s.file, s.line],
      clauses: clausesOf(s),
    };
    const add = JSON.stringify(row).length + 1;
    if (size + add >= MESSAGE_BUDGET) break;
    size += add;
    rows.push(row);
  }
  const more = list.length - rows.length;
  return more > 0 ? { rows, more } : { rows };
}

// scenarioTargets are where a scenario's actions go: its spec, the test it
// opens, and each clause's behavior, in the order its card lists them.
export function scenarioTargets(
  doc: ScenariosDocument,
  key: string,
):
  | {
      spec: [string, number];
      test?: ScenarioCard["test"];
      clauses: ScenarioCard["clauses"];
    }
  | undefined {
  const s = doc.scenarios.find((x) => keyOf(x) === key);
  if (!s) return undefined;
  return { spec: [s.file, s.line], test: testOf(s), clauses: clausesOf(s) };
}

// What the tab needs beside the scope's view: the folders to pick from,
// the advice for an older CLI, and the chips pressed.
export interface ScenariosTabInputs extends ScenariosFilter {
  folders?: Picker[];
  // The release that brings the tab, and how to get it.
  floor: string;
  advice: string;
  canUpgrade: boolean;
  canVerify: boolean;
}

// scenariosTabOf lays the tab out from what the scope holds.
export function scenariosTabOf(
  view: { folder?: string; state: ScenariosState; busy: boolean },
  inputs: ScenariosTabInputs,
): ScenariosTab {
  const s = view.state;
  const page = (empty: ScenariosTab["empty"]): ScenariosTab => ({
    folders: inputs.folders,
    busy: view.busy,
    empty,
    chips: [],
    cards: [],
    capabilities: [],
    total: "",
    attention: 0,
  });
  switch (s.kind) {
    case "idle":
      return page({
        title: "Scenarios",
        text: view.folder
          ? "Reading the scenarios of this folder…"
          : "No gotest folder to read scenarios from.",
      });
    case "none":
      return page({
        title: NO_SPECS_TITLE,
        text: s.text,
        action: { act: "readme", label: "Scenarios from OpenSpec" },
      });
    case "older":
      return page({
        title: `The Scenarios tab needs gotest ${inputs.floor}`,
        text: `${s.version ? `This folder's CLI is ${s.version}. ` : ""}It reads gotest scenarios with stale marks, which ${inputs.floor} brings; the rest of the extension works as before. ${inputs.advice}`,
        action: inputs.canUpgrade
          ? { act: "upgrade", label: "Upgrade…" }
          : undefined,
      });
    case "newer":
      return page({
        title: "Update the extension",
        text: `This folder's CLI${s.version ? " " + s.version : ""} writes a scenarios document newer than this extension reads.`,
      });
    case "error":
      return {
        ...failedScenariosTab(s.text),
        folders: inputs.folders,
        busy: view.busy,
      };
    case "doc":
      return {
        ...buildScenariosTab(s.doc, inputs),
        folders: inputs.folders,
        busy: view.busy,
        canVerify: inputs.canVerify,
      };
  }
}
