import { describe, it, expect, vi } from "vitest";
import * as vm from "node:vm";
import { readFileSync } from "node:fs";
import * as path from "node:path";

vi.mock("vscode", () => ({}));

import { panelApp } from "./app.js";
import { clientHelpers } from "./helpers.js";
import { renderChange } from "./renderChange.js";
import { renderNow } from "./renderNow.js";
import { renderRuns } from "./renderRuns.js";
import { renderScenarios, type ScenariosUi } from "./renderScenarios.js";
import { renderTree } from "./renderTree.js";
import { treeLogic } from "./tree.js";
import { fakeDom, FakeEl } from "./fakeDom.test-support.js";
import { buildShell, panelScript } from "../shell.js";
import type {
  ChangeTab,
  TreeEntry,
  TreeNode,
  NowModel,
  RunCard,
  RunsTab,
  ScenariosTab,
} from "../protocol.js";
import { parseScenariosDocument } from "../../scenariosModel.js";
import {
  buildScenariosTab,
  capabilityRows,
  NO_SPECS_TITLE,
} from "../../scenariosView.js";

const H = clientHelpers();
const NOW = renderNow(H);
const CHANGE = renderChange(H);
const RUNS = renderRuns(H);
const SCEN = renderScenarios(H);

// The document the CLI wrote for the conformance fixture module, laid out
// as the host lays it out.
const scenariosDoc = parseScenariosDocument(
  readFileSync(
    path.join(
      __dirname,
      "..",
      "..",
      "..",
      "testdata",
      "scenarios",
      "document.json",
    ),
    "utf-8",
  ),
)!;
const scenariosTab = (over: Partial<ScenariosTab> = {}): ScenariosTab => ({
  ...buildScenariosTab(scenariosDoc, { filters: [], query: "" }),
  canVerify: true,
  ...over,
});

const pkgRow = (i: number) => ({
  pkg: `m/p${i}`,
  name: `p${i}`,
  counts: `${i} passed`,
  tone: i === 0 ? ("fail" as const) : ("pass" as const),
  time: "1s",
});

// Two directories: a holds the failed p0, b the rest.
function tree(map = (r: ReturnType<typeof pkgRow>) => r): TreeEntry[] {
  const pk = (i: number) => ({ ...map(pkgRow(i)), kind: "pkg" as const });
  return [
    {
      kind: "dir",
      key: "a",
      name: "a",
      packages: 3,
      counts: "1 failed",
      tone: "fail",
      hot: true,
      children: [0, 1, 2].map(pk),
    },
    {
      kind: "dir",
      key: "b",
      name: "b",
      packages: 11,
      counts: "60 passed",
      tone: "pass",
      hot: false,
      children: Array.from({ length: 11 }, (_, i) => pk(i + 3)),
    },
  ];
}

const OPEN = { open: {}, deep: false, depth: "packages" };

function nowModel(over: Partial<NowModel> = {}): NowModel {
  return {
    rev: 1,
    context: {
      branch: "main",
      commit: "abc",
      fresh: { text: "results are up to date with your files", tone: "pass" },
    },
    chips: [
      { status: "fail", label: "Failed", count: 1 },
      { status: "pass", label: "Passed", count: 12 },
    ],
    cards: [
      {
        key: "k1",
        kind: "failed",
        pkg: "m/a",
        where: "a › Cart",
        name: "adds <one>",
        message: [["Equal failed:"]],
        at: [["cart_test.go:3", "/src/a/cart_test.go", 3]],
        loc: { file: "/src/a/cart_test.go", line: 2 },
        id: "m/a/CartTestSuite/adds",
        pos: [0, 1],
      },
    ],
    total: "13 in 2 suites, 14 packages",
    groups: [],
    tree: tree(),
    filtering: false,
    failed: 1,
    ...over,
  };
}

const changeTab = (over: Partial<ChangeTab> = {}): ChangeTab => ({
  busy: false,
  canAudit: true,
  canChooseBase: true,
  head: "feat/x",
  base: "main",
  evidence: {
    text: "Nothing here has been tested yet: no recorded run matches your current files.",
    picks: [],
    action: { act: "auditRun", label: "Test this change" },
  },
  headline: "2 changes need your decision",
  sub: "1 more is routine.",
  decisions: [
    {
      key: "d1",
      kind: "Removed",
      tone: "fail",
      what: "Cart › <Remove>",
      fact: "gone",
      where: "shop/cart_test.go:32",
      open: "diff",
      accepted: false,
    },
    {
      key: "d2",
      kind: "Budget",
      tone: "warn",
      what: "Cart",
      fact: "10s → 1m",
      where: "shop/cart_test.go:9",
      accepted: false,
    },
  ],
  shown: 1,
  moreText: "1 more: 1 budget",
  accepted: [],
  routine: [
    {
      id: "asserts-by",
      count: 1,
      what: "tests now declare how they assert (AssertsBy)",
      keys: ["r1"],
      accepted: 0,
      rows: [
        {
          key: "r1",
          kind: "Asserts-by",
          tone: "warn",
          what: "Cart › Copies",
          fact: "golden",
          where: "",
          accepted: false,
        },
      ],
    },
  ],
  packages: [{ pkg: "./shop", name: "shop", delta: "+1 added" }],
  lists: [],
  openCount: 2,
  ...over,
});

const card = (over: Partial<RunCard> = {}): RunCard => ({
  key: "r1",
  time: "08:38",
  day: "today",
  title: "Everything",
  who: "You, from this editor",
  counts: "3 passed",
  verdict: "Passed",
  tone: "pass",
  fresh: "2 packages, current",
  freshTone: "pass",
  canOpen: true,
  evidence: "none",
  command: "gotest -json ./...",
  commit: "abc",
  ...over,
});

describe("the Now markup", () => {
  it("draws a card with its where, name, message, the line it names, and its actions, escaped", () => {
    const html = NOW.attention(nowModel(), {
      outputs: {},
      shown: {},
      noSuites: false,
    });
    expect(html).toContain("Needs attention");
    expect(html).toContain("adds &lt;one&gt;");
    expect(html).toContain(
      'data-act="run" data-id="m/a/CartTestSuite/adds" data-pos="0.1"',
    );
    expect(html).toContain('data-act="debug"');
    expect(html).toContain(
      'data-act="goTo" data-file="/src/a/cart_test.go" data-line="2">Open test',
    );
    expect(html).toContain('data-act="fullOutput"');
    expect(html).toContain(
      '<a class="src-link" href="#" data-act="goTo" data-file="/src/a/cart_test.go" data-line="3">cart_test.go:3</a>',
    );
    expect(html).toContain('<article class="card k-failed" data-pkg="m/a"');
  });

  it("shows a card's full output once fetched, and says it is loading before", () => {
    const st = { outputs: {}, shown: { k1: true }, noSuites: false };
    expect(NOW.attention(nowModel(), st)).toContain("Loading the output…");
    const got = { ...st, outputs: { k1: { lines: [["boom <x>"]], more: 3 } } };
    const html = NOW.attention(nowModel(), got);
    expect(html).toContain("boom &lt;x&gt;");
    expect(html).toContain("… 3 more lines");
    expect(html).toContain(">Hide output<");
  });

  it("presses the chips the user chose, and words status in text as well as color", () => {
    // A filter whose word needs it says what it means on hover.
    expect(
      NOW.chips(
        nowModel({
          chips: [
            {
              status: "stale",
              label: "Out of date",
              tip: "Results from <before>.",
              count: 2,
            },
          ],
        }),
        [],
      ),
    ).toContain(
      'aria-pressed="false" data-tip="Results from &lt;before&gt;.">Out of date <strong>2</strong>',
    );
    const html = NOW.chips(nowModel(), ["fail"]);
    expect(html).toContain(
      'data-status="fail" aria-pressed="true">Failed <strong>1</strong>',
    );
    expect(html).toContain('data-status="pass" aria-pressed="false"');
    expect(
      NOW.tree([{ d: "x", k: "block", s: "fail", pos: "0" }], undefined, OPEN),
    ).toContain('<span class="sw s-fail">FAIL</span>');
  });

  it("says the view is out of date when the last render failed, its reason's first line escaped, with a retry", () => {
    const html = NOW.context(
      nowModel({ error: "spec render timed out <x>\n<stack>" }),
    );
    expect(html).toContain("This view is out of date: the last render failed.");
    expect(html).toContain("spec render timed out &lt;x&gt;");
    expect(html).not.toContain("stack");
    expect(html).toContain('data-act="refresh"');
  });

  it("offers the imported streams beside the workspace's runs", () => {
    const html = NOW.context(
      nowModel({
        context: {
          sources: [
            { id: "", label: "Workspace runs", selected: false },
            { id: "file:/x", label: "Imported: ci.jsonl", selected: true },
          ],
        },
      }),
    );
    expect(html).toContain('<select data-change="source">');
    expect(html).toContain(
      '<option value="file:/x" selected>Imported: ci.jsonl</option>',
    );
  });
});

describe("the Change markup", () => {
  const ui = {
    allDecisions: false,
    showAccepted: false,
    review: {},
    open: {},
    rows: {},
    lists: {},
  };

  it("escapes the review and routes its actions by host-owned keys", () => {
    const html = CHANGE.body(
      changeTab({
        review: {
          checks: "source",
          changes: "one helper",
          next: "Inspect <check>",
          evidence: "<missing>",
          canRun: true,
          rerun: "go tool gotest -run '^<row>$'",
          links: [
            { key: "helper:abc", label: "<helper>", diff: true, canOpen: true },
            {
              key: "scenario:0",
              label: "<scenario>",
              diff: false,
              canOpen: true,
            },
          ],
        },
      }),
      ui,
    );
    for (const action of [
      "chooseArtifact",
      "fullAudit",
      "openDiff",
      "openSource",
      "run",
    ])
      expect(html).toContain(`data-act="${action}"`);
    for (const label of ["check", "missing", "row", "helper", "scenario"]) {
      expect(html).not.toContain("<" + label + ">");
      expect(html).toContain("&lt;" + label + "&gt;");
    }
    expect(html).toContain('data-key="review"');
    expect(html).toContain('data-key="scenario:0"');
  });

  it("opens on the sentence, shows the first decisions and counts the rest", () => {
    const html = CHANGE.body(changeTab(), ui);
    expect(html).toContain("<h1>2 changes need your decision</h1>");
    expect(html).toContain("Cart › &lt;Remove&gt;");
    expect(html).not.toContain("10s → 1m");
    expect(html).toContain("1 more: 1 budget");
    expect(CHANGE.body(changeTab(), { ...ui, allDecisions: true })).toContain(
      "10s → 1m",
    );
  });

  it("gives a decision its kind, Diff and Accept, keyed by its row", () => {
    const html = CHANGE.decision(changeTab().decisions[0]);
    expect(html).toContain('<span class="kind t-fail">Removed</span>');
    expect(html).toContain(
      'data-act="openDiff" data-key="d1" data-scope="change">Diff',
    );
    expect(html).toContain(
      'data-act="accept" data-key="d1" data-scope="change" aria-pressed="false">Accept',
    );
    expect(
      CHANGE.decision({ ...changeTab().decisions[0], accepted: true }),
    ).toContain(">Reopen<");
  });

  it("groups the routine rows with Review and Accept all", () => {
    const html = CHANGE.body(changeTab(), ui);
    expect(html).toContain("Routine, accept as a group");
    expect(html).toContain(
      'data-act="acceptAll" data-key="asserts-by" data-scope="change">Accept all',
    );
    expect(html).not.toContain("Cart › Copies");
    expect(
      CHANGE.body(changeTab(), { ...ui, review: { "asserts-by": true } }),
    ).toContain("Cart › Copies");
  });

  it("folds what it counts behind one kind of row: the rest of the decisions, the accepted ones, the document's other lists", () => {
    const m = changeTab({
      accepted: [{ ...changeTab().decisions[1], key: "d9", accepted: true }],
      lists: [{ title: "Notes", items: ["a <note>"] }],
    });
    const fold = (act: string, open: boolean, extra = "") =>
      `<button type="button" class="fold" data-act="${act}"${extra} aria-expanded="${open}"><span class="chev-slot"><svg class="chev${open ? " open" : ""}"`;
    const closed = CHANGE.body(m, ui);
    expect(closed).toContain(fold("allDecisions", false));
    expect(closed).toContain('<span class="link-text">Show all 2</span>');
    expect(closed).toContain(fold("showAccepted", false));
    expect(closed).toContain(fold("changeList", false, ' data-list="Notes"'));
    expect(closed).toContain("Notes · 1");
    expect(closed).not.toContain("a &lt;note&gt;");
    const open = CHANGE.body(m, {
      ...ui,
      showAccepted: true,
      lists: { Notes: true },
    });
    expect(open).toContain(fold("showAccepted", true));
    expect(open).toContain(fold("changeList", true, ' data-list="Notes"'));
    expect(open).toContain("<li>a &lt;note&gt;</li>");
  });

  it("names an icon by its label, which the page shows as its tooltip, and never by a title", () => {
    const html = H.ibtn("run", "Run <it>", "run", { key: "k" });
    expect(html).toBe(
      `<button type="button" class="ibtn" data-act="run" data-key="k" aria-label="Run &lt;it&gt;">${/<svg.*<\/svg>/.exec(html)![0]}</button>`,
    );
    const page = buildShell({
      nonce: "n",
      cspSource: "x",
      has: { change: true, scenarios: true, runs: true },
    });
    expect(page).toContain(".ibtn::after { content: attr(aria-label);");
    // A filter says what its status means the same way.
    expect(page).toContain(
      ".chip[data-tip]::after, .pick[data-tip]::after { content: attr(data-tip);",
    );
    // Actions that end a row lie over it: shown, they take no room from its text.
    expect(page).toContain(".ractions.kb:last-child { position: absolute;");
    expect(page).toMatch(
      /\.ibtn:hover::after, \.ibtn:focus-visible::after, \.chip\[data-tip\]:hover::after, \.chip\[data-tip\]:focus-visible::after, \.pick\[data-tip\]:hover::after \{ opacity: 1;/,
    );
  });

  it("draws a package and its behaviors as the Now list draws rows, their actions its icons", () => {
    const closed = CHANGE.body(changeTab(), ui);
    expect(closed).toContain(
      '<div class="ti k-pkg pin lv-1"><button type="button" class="tr" data-act="changePackage" data-pkg="./shop" aria-expanded="false"><span class="chev-slot"><svg class="chev"',
    );
    const rows = [
      {
        key: "b:0",
        suite: "Cart",
        sign: "+",
        change: "added" as const,
        text: "copies <it>",
        where: "c.go:1",
        canOpen: true,
        canRun: true,
      },
    ];
    const open = CHANGE.body(changeTab(), {
      ...ui,
      open: { "./shop": true },
      rows: { "./shop": rows },
    });
    expect(open).toContain('<div class="ti k-pkg pin lv-1 is-open">');
    expect(open).toContain(
      '<div class="ti k-leaf lv-2"><div class="tr static"><span class="chev-slot"></span><span class="sign c-added"',
    );
    expect(open).toContain(
      'class="ibtn" data-act="run" data-key="b:0" data-scope="change" aria-label="Run copies &lt;it&gt;"',
    );
    expect(open).toContain(
      'class="ibtn" data-act="openSource" data-key="b:0" data-scope="change" aria-label="Open the source of copies &lt;it&gt;"',
    );
    expect(
      CHANGE.behavior({ ...rows[0], canOpen: false, canRun: false }),
    ).not.toContain('class="ibtn"');
  });

  it("says which evidence is in use, or that nothing is proven yet with a run to prove it", () => {
    const ctx = CHANGE.context(changeTab());
    expect(ctx).toContain("Nothing here has been tested yet");
    expect(ctx).toContain(
      'data-act="auditRun" data-scope="change">Test this change',
    );
    expect(ctx).toContain("compared with");
    const stopping = CHANGE.context(changeTab({ busy: "run" }));
    expect(stopping).toContain('data-act="cancel"');
  });

  it("shows a state without a document as its own page, with its action", () => {
    const html = CHANGE.body(
      changeTab({
        empty: {
          title: "Choose a base",
          text: "No remote.",
          action: { act: "chooseBase", label: "Choose a base…" },
        },
      }),
      ui,
    );
    expect(html).toContain("<h1>Choose a base</h1>");
    expect(html).toContain('data-act="chooseBase" data-scope="change"');
  });
});

describe("the Runs markup", () => {
  const ui = { expanded: {}, command: {}, earlier: false };

  it("draws a record's card: time, title, who, counts, verdict, freshness and actions", () => {
    const html = RUNS.card(card(), ui);
    for (const s of [
      "08:38",
      "Everything",
      "You, from this editor · 3 passed",
      "Passed",
      "2 packages, current",
      "Open results",
      "Use in Change",
      ">Command<",
    ])
      expect(html).toContain(s);
    expect(RUNS.card(card({ evidence: "auto" }), ui)).toContain(
      "Used in Change (newest up-to-date run)",
    );
    expect(RUNS.card(card({ canOpen: false }), ui)).not.toContain(
      "Open results",
    );
  });

  it("reveals the command line, and a folded card's runs, on request", () => {
    expect(RUNS.card(card(), { ...ui, command: { r1: true } })).toContain(
      '<code class="cmd">gotest -json ./...</code>',
    );
    const folded = card({
      runs: [card({ key: "a" }), card({ key: "b", verdict: "Failed" })],
    });
    expect(RUNS.card(folded, ui)).toContain("Show the 2 runs");
    expect(RUNS.card(folded, { ...ui, expanded: { r1: true } })).toContain(
      "Failed",
    );
  });

  it("puts each run in progress on top with its counts and a Stop", () => {
    const html = RUNS.running([
      {
        id: 7,
        kind: "fuzz",
        label: "Fuzzing: m/a FuzzX",
        elapsed: "0:42",
        stopping: false,
      },
    ]);
    expect(html).toContain("Running now");
    expect(html).toContain('data-act="stopSession" data-session="7"');
    expect(
      RUNS.running([
        { id: 7, kind: "run", label: "x", elapsed: "0:01", stopping: true },
      ]),
    ).toContain("Stopping…");
  });

  it("keeps the records of other commits folded", () => {
    const m: RunsTab = {
      busy: false,
      headline: "h",
      cards: [card()],
      earlier: [card({ key: "old", title: "Old run" })],
    };
    expect(RUNS.body(m, ui)).not.toContain("Old run");
    expect(RUNS.body(m, { ...ui, earlier: true })).toContain("Old run");
  });
});

describe("the Scenarios markup", () => {
  const ui = (over: Partial<ScenariosUi> = {}): ScenariosUi => ({
    open: {},
    rows: {},
    scn: {},
    ...over,
  });

  it("opens on the headline, then the chips with their counts, pressed ones marked", () => {
    const html = SCEN.body(scenariosTab(), ["failing"], ui());
    expect(html).toContain(
      "<h1>5 of 18 scenarios failing or matched unclearly</h1>",
    );
    expect(html.indexOf("<h1>")).toBeLessThan(html.indexOf('class="chip'));
    expect(html).toContain(
      'data-act="scenarioChip" data-status="failing" aria-pressed="true" data-tip="A test of the scenario failed.">Failing <strong>2</strong>',
    );
    expect(html).toContain(
      'data-status="verified" aria-pressed="false" data-tip="Every clause has a test, and each passed.">Verified <strong>6</strong>',
    );
  });

  it("draws a card per scenario that needs a look: where, title, each clause with its mark, and its actions", () => {
    const m = scenariosTab();
    const first = m.cards[0];
    expect(first.title).toBe("A failed payment");
    const html = SCEN.card(first);
    expect(html).toContain('<span class="badge k-failing">FAILING</span>');
    expect(html).toContain("checkout / Payment");
    expect(html).toContain('<div class="card-name">A failed payment</div>');
    expect(html).toMatch(
      /<span class="ic s-fail"[^>]*>✗<\/span><span class="sr">failing<\/span><span class="kw">THEN<\/span>/,
    );
    for (const op of ["openSpec", "openTest", "showInNow", "run"])
      expect(html).toContain(
        `data-act="scenariosAct" data-op="${op}" data-key="${first.key}"`,
      );
    // The button is the action that does something, as on a Now card.
    expect(html).toContain(
      `<button type="button" class="btn" data-act="scenariosAct" data-op="run" data-key="${first.key}">Run</button>`,
    );
    expect(html).toContain(
      `<button type="button" class="link" data-act="scenariosAct" data-op="openSpec" data-key="${first.key}">Open spec</button>`,
    );
    // A clause whose behavior is declared somewhere opens that place, and
    // shows it in Now: the list's icons, named for a reader.
    for (const [op, words] of [
      ["openTest", "Open the test of keeps the order open"],
      ["showInNow", "Show keeps the order open in Now"],
    ])
      expect(html).toContain(
        `class="ibtn" data-act="scenariosAct" data-op="${op}" data-key="${first.key}" data-clause="1" aria-label="${words}">`,
      );
    expect(SCEN.body(m, [], ui())).toContain(
      "And 3 more (no test). Use the filters above to list them.",
    );
  });

  it("shows an unbound card's reason in the CLI's words, and none it did not write", () => {
    const unbound = scenariosTab().cards.find((c) => c.kind === "unbound")!;
    expect(SCEN.card(unbound)).not.toContain('class="reason');
    const html = SCEN.card({ ...unbound, reason: "two groups state <it>" });
    expect(html).toContain(
      '<div class="reason t-warn">two groups state &lt;it&gt;</div>',
    );
  });

  it("opens the test of a scenario outside this build, and offers no run of it", () => {
    const m = scenariosTab();
    const card = m.cards.find((c) => c.test)!;
    const html = SCEN.card({
      ...card,
      kind: "left-out",
      clauses: card.clauses.map(({ at: _, ...c }) => c),
      reason: "behind rehearsal",
    });
    expect(html).toContain("NOT IN THIS BUILD");
    expect(html).toContain("behind rehearsal");
    expect(html).toContain('data-op="openTest"');
    expect(html).not.toContain('data-op="run"');
    expect(html).not.toContain('data-op="showInNow"');

    const cap = m.capabilities[0];
    const row = {
      key: "specs/ops/spec.md:6",
      requirement: "R",
      title: "A drain",
      status: "left-out" as const,
      spec: ["specs/ops/spec.md", 6] as [string, number],
      clauses: [{ keyword: "WHEN", text: "drained", tone: "none" as const }],
      leftOut: "behind rehearsal",
    };
    const opened = SCEN.capability(cap, {
      open: { [cap.key]: true },
      rows: { [cap.key]: { rows: [row] } },
      scn: { [row.key]: true },
    });
    expect(opened).toContain("not in this build");
    expect(opened).toContain("behind rehearsal");
    expect(opened).toContain('data-op="openTest"');
    expect(opened).not.toContain('data-op="showInNow"');
  });

  it("lists the capabilities, an opened one with its scenarios under their requirements, each status a word", () => {
    const m = scenariosTab();
    expect(m.capabilities.map((c) => c.name)).toEqual([
      "cart",
      "checkout",
      "stock",
    ]);
    const closed = SCEN.body(m, [], ui());
    expect(closed).toContain(
      'data-act="scenariosCap" data-key="checkout" aria-expanded="false"',
    );
    expect(closed).toContain("18 scenarios in 3 capabilities");
    const loading = SCEN.body(m, [], ui({ open: { checkout: true } }));
    expect(loading).toContain('aria-expanded="true"');
    expect(loading).toContain("Loading…");
    const rows = capabilityRows(scenariosDoc, "checkout", {
      filters: [],
      query: "",
    });
    const html = SCEN.body(
      m,
      [],
      ui({ open: { checkout: true }, rows: { checkout: rows } }),
    );
    // A requirement is a line above its scenarios.
    expect(html).toContain(
      '<div class="ti k-req lv-2"><div class="tr static"><span class="chev-slot"></span><span class="lbl suite">Payment</span></div></div>',
    );
    expect(html).toContain(
      '<span class="sw s-fail">FAILING</span><span class="lbl">A failed payment</span>',
    );
    // A scenario's row opens its spec and its first declared behavior, and
    // shows it in Now.
    expect(html).toMatch(
      /A failed payment<\/span><\/button><span class="ractions kb">.*?data-op="openSpec".*?data-op="openTest"[^>]*data-clause="\d+".*?data-op="showInNow"[^>]*data-clause="\d+"/,
    );
    expect(html).toContain(
      '<span class="sw s-none">not run</span><span class="lbl">A gateway that is down</span>',
    );
    expect(html).toContain(
      '<span class="sw s-pass">verified</span><span class="lbl">A paid order</span>',
    );
    // A failing scenario is open by itself, as a failed branch is in Now;
    // the rest open by hand, and a row closed by hand stays closed.
    const failing = rows.rows.find((r) => r.status === "failing")!;
    const verified = rows.rows.find((r) => r.status === "verified")!;
    const rowOf = (h: string, key: string) =>
      new RegExp(
        `data-act="scenarioRow" data-key="${key}" aria-expanded="(true|false)"`,
      ).exec(h)![1];
    expect(rowOf(html, failing.key)).toBe("true");
    expect(rowOf(html, verified.key)).toBe("false");
    expect(html).toMatch(
      /<div class="ti k-clause lv-4"><div class="tr static"><span class="chev-slot"><\/span><span class="ic s-fail"/,
    );
    const turned = SCEN.body(
      m,
      [],
      ui({
        open: { checkout: true },
        rows: { checkout: rows },
        scn: { [failing.key]: false, [verified.key]: true },
      }),
    );
    expect(rowOf(turned, failing.key)).toBe("false");
    expect(rowOf(turned, verified.key)).toBe("true");
    // Two scenarios of it fail: one closed by hand leaves the other's clause.
    const failedClauses = (h: string) =>
      h.match(/k-clause lv-4">.{0,80}class="ic s-fail"/g)?.length ?? 0;
    expect([failedClauses(html), failedClauses(turned)]).toEqual([2, 1]);
    expect(
      SCEN.body(
        m,
        [],
        ui({
          open: { checkout: true },
          rows: { checkout: { ...rows, more: 4 } },
        }),
      ),
    ).toContain("4 more scenarios");
  });

  it("shows a module without spec files as its own page, linking to how scenarios are written", () => {
    const html = SCEN.body(
      scenariosTab({
        empty: {
          title: NO_SPECS_TITLE,
          text: "no spec.md under specs/",
          action: { act: "readme", label: "Scenarios from OpenSpec" },
        },
      }),
      [],
      ui(),
    );
    expect(html).toContain(`<h1>${NO_SPECS_TITLE}</h1>`);
    expect(html).toContain("no spec.md under specs/");
    expect(html).toContain('data-act="readme" data-scope="scenarios"');
    expect(html).not.toContain('class="chip');
  });

  it("says a read that failed with the CLI's text, and offers the folder picker", () => {
    expect(
      SCEN.body(scenariosTab({ error: "exit 2: <boom>" }), [], ui()),
    ).toContain("exit 2: &lt;boom&gt;");
    const ctx = SCEN.context(
      scenariosTab({
        folders: [
          { path: "/a", label: "a", selected: false },
          { path: "/b", label: "b", selected: true },
        ],
      }),
    );
    expect(ctx).toContain(
      '<select data-change="folder" data-scope="scenarios">',
    );
  });
});

// A stand-in observer: the test says which rows came into view.
class FakeIO {
  static last: FakeIO | undefined;
  seen = new Set<FakeEl>();
  constructor(readonly cb: (entries: unknown[]) => void) {
    FakeIO.last = this;
  }
  observe(el: FakeEl) {
    this.seen.add(el);
  }
  unobserve(el: FakeEl) {
    this.seen.delete(el);
  }
  show(els: FakeEl[]) {
    this.cb(els.map((target) => ({ target, isIntersecting: true })));
  }
}

function app(
  saved: unknown = null,
  initial: { tab?: "now" | "change" | "scenarios" | "runs" } = {},
) {
  const dom = fakeDom();
  dom.setState(saved);
  (dom.window as { IntersectionObserver?: unknown }).IntersectionObserver =
    FakeIO;
  const a = panelApp({
    vscode: dom.vscode,
    document: dom.document,
    window: dom.window,
    initial: {
      ...initial,
      has: { change: true, scenarios: true, runs: true },
    },
    NOW,
    CHANGE,
    RUNS,
    SCEN,
    TREE: treeLogic(),
    TREEVIEW: renderTree(H),
  });
  return { dom, a };
}

const click = (a: ReturnType<typeof panelApp>, el: FakeEl) =>
  a.onClick({ target: el, preventDefault() {} });

const button = (data: Record<string, string>, parent?: FakeEl) => {
  const b = new FakeEl("button");
  Object.assign(b.dataset, data);
  if (parent) parent.appendChild(b);
  return b;
};

describe("the webview's app", () => {
  it("tells the host what it keeps once it starts: the tab, opened packages, search and chips", () => {
    const { dom } = app({
      tab: "runs",
      open: ["m/p1"],
      search: "cart",
      filters: ["fail"],
      changeOpen: ["./shop"],
      scenarioFilters: ["failing"],
    });
    expect(dom.posted).toEqual([
      {
        type: "ready",
        tab: "runs",
        changeOpen: ["./shop"],
        search: "cart",
        filters: ["fail"],
        scenarioFilters: ["failing"],
      },
      { type: "search", text: "cart" },
    ]);
    expect(dom.el("search").value).toBe("cart");
  });

  it("switches tabs at once, from what it kept, and tells the host after", () => {
    const { dom, a } = app();
    a.receive({ type: "change", model: changeTab() });
    dom.posted.length = 0;
    click(a, button({ act: "tab", tab: "change" }));
    expect(dom.el("tab-change").hidden).toBe(false);
    expect(dom.el("tab-now").hidden).toBe(true);
    expect(dom.el("change-body").innerHTML).toContain(
      "2 changes need your decision",
    );
    expect(dom.el("primary").textContent).toBe("Test this change");
    expect(dom.posted).toEqual([{ type: "tab", tab: "change" }]);
    expect(dom.state()!.tab).toBe("change");
  });

  it("shows a small updating mark while the host fetches for the tab on show, never blanking it", () => {
    const { dom, a } = app();
    a.receive({ type: "now", model: nowModel() });
    a.receive({ type: "busy", tab: "now", busy: true });
    expect(dom.el("updating").hidden).toBe(false);
    expect(dom.el("now-ctx").innerHTML).toContain(
      "results are up to date with your files",
    );
    a.receive({ type: "busy", tab: "now", busy: false });
    expect(dom.el("updating").hidden).toBe(true);
  });

  it("puts the counts on the tabs as text with a label", () => {
    const { dom, a } = app();
    a.receive({ type: "badges", now: 3, change: 22, scenarios: 0 });
    expect(dom.el("badge-now").textContent).toBe("3");
    expect(dom.el("badge-now").getAttribute("aria-label")).toBe("3 failed");
    expect(dom.el("badge-change").textContent).toBe("22");
    a.receive({ type: "badges", now: 0, change: 0, scenarios: 0 });
    expect(dom.el("badge-now").textContent).toBe("");
  });

  it("puts the scenarios failing or matched unclearly on the Scenarios label, and nothing at zero", () => {
    const { dom, a } = app();
    a.receive({ type: "badges", now: 0, change: 0, scenarios: 5 });
    expect(dom.el("badge-scenarios").textContent).toBe("5");
    expect(dom.el("badge-scenarios").getAttribute("aria-label")).toBe(
      "5 failing or matched unclearly",
    );
    a.receive({ type: "badges", now: 0, change: 0, scenarios: 0 });
    expect(dom.el("badge-scenarios").textContent).toBe("");
  });

  it("offers Verify on the Scenarios tab, disabled with nothing bound", () => {
    const { dom, a } = app(null, { tab: "scenarios" });
    a.receive({ type: "scenarios", model: scenariosTab() });
    expect(dom.el("tab-scenarios").hidden).toBe(false);
    expect(dom.el("primary").textContent).toBe("Run scenario tests");
    expect(dom.el("primary").disabled).toBe(false);
    dom.posted.length = 0;
    click(a, button({ act: "primary" }));
    expect(dom.posted).toEqual([{ type: "scenariosAct", act: "verify" }]);
    a.receive({
      type: "scenarios",
      model: scenariosTab({ canVerify: false }),
    });
    expect(dom.el("primary").disabled).toBe(true);
  });

  it("shows a run on its way on the Scenarios tab, Verify off until it ends; a watch is no run", () => {
    const { dom, a } = app(null, { tab: "scenarios" });
    a.receive({ type: "scenarios", model: scenariosTab() });
    const item = (label: string, kind: string) => ({
      id: 7,
      kind,
      label,
      elapsed: "0:03",
      stopping: false,
    });
    // The run has its own element: its ticks redraw neither the rows the
    // user opened nor the folder picker.
    dom.el("scenarios-body").innerHTML = "the rows as they stood";
    dom.el("scenarios-ctx").innerHTML = "the picker as it stood";
    a.receive({ type: "running", items: [item("Tests: 2 items", "run")] });
    expect(dom.el("primary").disabled).toBe(true);
    const block = dom.el("scenarios-running");
    expect(block.innerHTML).toContain("Tests: 2 items");
    expect(block.innerHTML).toContain('data-act="stopSession"');
    expect(dom.el("scenarios-body").innerHTML).toBe("the rows as they stood");
    expect(dom.el("scenarios-ctx").innerHTML).toBe("the picker as it stood");
    a.receive({ type: "running", items: [item("Watching: ./...", "watch")] });
    expect(dom.el("primary").disabled).toBe(false);
    expect(block.innerHTML).not.toContain("Running now");
    // A run of the changed packages and a coverage run are test runs too.
    for (const kind of ["run --changed", "coverage"]) {
      a.receive({ type: "running", items: [item("a run", kind)] });
      expect(dom.el("primary").disabled).toBe(true);
    }
    a.receive({ type: "running", items: [] });
    expect(dom.el("primary").disabled).toBe(false);
  });

  it("keeps a scenario's row as the user left it across a redraw, a failing one open by itself", () => {
    const { dom, a } = app(null, { tab: "scenarios" });
    a.receive({ type: "scenarios", model: scenariosTab() });
    click(a, button({ act: "scenariosCap", key: "checkout" }));
    const rows = capabilityRows(scenariosDoc, "checkout", {
      filters: [],
      query: "",
    });
    a.receive({ type: "scenariosCapability", key: "checkout", ...rows });
    const failing = rows.rows.find((r) => r.status === "failing")!;
    const verified = rows.rows.find((r) => r.status === "verified")!;
    const open = (key: string) =>
      new RegExp(
        `data-act="scenarioRow" data-key="${key}" aria-expanded="(true|false)"`,
      ).exec(dom.el("scenarios-body").innerHTML)![1];
    // The row a click lands on says how it stands: closed, or open.
    const row = (key: string, isOpen: boolean) => {
      const ti = new FakeEl("div");
      ti.className = `ti k-scn lv-3${isOpen ? " is-open" : ""}`;
      return button({ act: "scenarioRow", key }, ti);
    };
    expect([open(failing.key), open(verified.key)]).toEqual(["true", "false"]);
    click(a, row(verified.key, false));
    click(a, row(failing.key, true));
    expect([open(failing.key), open(verified.key)]).toEqual(["false", "true"]);
    // Another capability opening, and the model arriving again, redraw the
    // tab: the rows stay as they were left.
    click(a, button({ act: "scenariosCap", key: "cart" }));
    a.receive({ type: "scenarios", model: scenariosTab() });
    a.receive({ type: "scenariosCapability", key: "checkout", ...rows });
    expect([open(failing.key), open(verified.key)]).toEqual(["false", "true"]);
  });

  it("asks for a capability's rows when it opens, and again after a refresh for the ones still open", () => {
    const { dom, a } = app(null, { tab: "scenarios" });
    a.receive({ type: "scenarios", model: scenariosTab() });
    dom.posted.length = 0;
    click(a, button({ act: "scenariosCap", key: "checkout" }));
    expect(dom.posted).toEqual([{ type: "scenariosOpen", key: "checkout" }]);
    a.receive({
      type: "scenariosCapability",
      key: "checkout",
      ...capabilityRows(scenariosDoc, "checkout", { filters: [], query: "" }),
    });
    expect(dom.el("scenarios-body").innerHTML).toContain(
      "A gateway that is down",
    );
    dom.posted.length = 0;
    a.receive({ type: "scenarios", model: scenariosTab() });
    expect(dom.posted).toEqual([{ type: "scenariosOpen", key: "checkout" }]);
    // Closed, it is not asked for again.
    click(a, button({ act: "scenariosCap", key: "checkout" }));
    dom.posted.length = 0;
    a.receive({ type: "scenarios", model: scenariosTab() });
    expect(dom.posted).toEqual([]);
  });

  it("tells the host the chips pressed, and routes a card's action by its scenario and clause", () => {
    const { dom, a } = app(null, { tab: "scenarios" });
    a.receive({ type: "scenarios", model: scenariosTab() });
    dom.posted.length = 0;
    click(a, button({ act: "scenarioChip", status: "failing" }));
    click(a, button({ act: "scenarioChip", status: "unbound" }));
    click(a, button({ act: "scenarioChip", status: "failing" }));
    click(
      a,
      button({ act: "scenariosAct", op: "showInNow", key: "s:3", clause: "1" }),
    );
    click(a, button({ act: "scenariosAct", op: "openSpec", key: "s:3" }));
    click(a, button({ act: "readme", scope: "scenarios" }));
    expect(dom.posted).toEqual([
      { type: "scenariosFilter", filters: ["failing"] },
      { type: "scenariosFilter", filters: ["failing", "unbound"] },
      { type: "scenariosFilter", filters: ["unbound"] },
      { type: "scenariosAct", act: "showInNow", key: "s:3", clause: 1 },
      { type: "scenariosAct", act: "openSpec", key: "s:3" },
      { type: "scenariosAct", act: "readme" },
    ]);
  });

  it("keeps the opened capabilities, the chips and the scroll of the Scenarios tab across a reload", () => {
    const first = app(null, { tab: "scenarios" });
    first.a.receive({ type: "scenarios", model: scenariosTab() });
    click(first.a, button({ act: "scenariosCap", key: "cart" }));
    click(first.a, button({ act: "scenarioChip", status: "unbound" }));
    first.dom.el("tab-scenarios").scrollTop = 240;
    click(first.a, button({ act: "tab", tab: "now" }));
    const kept = first.dom.state()!;
    expect(kept.scenariosOpen).toEqual(["cart"]);
    expect(kept.scenarioFilters).toEqual(["unbound"]);
    const { dom, a } = app(kept);
    expect(dom.posted[0]).toMatchObject({
      type: "ready",
      scenarioFilters: ["unbound"],
    });
    // Drawn from what it kept, the open capability asks for its rows.
    click(a, button({ act: "tab", tab: "scenarios" }));
    expect(dom.el("scenarios-body").innerHTML).toContain(
      'data-key="cart" aria-expanded="true"',
    );
    expect(dom.el("tab-scenarios").scrollTop).toBe(240);
    a.receive({ type: "scenarios", model: scenariosTab() });
    expect(dom.posted).toContainEqual({ type: "scenariosOpen", key: "cart" });
  });

  const list = (dom: ReturnType<typeof fakeDom>) =>
    dom.el("now-packages").innerHTML;
  // A click on a row's line, as the tree's line element under its row.
  const rowLine = (key: string, data: Record<string, string> = {}) => {
    const ti = new FakeEl("div");
    ti.dataset.key = key;
    const tr = new FakeEl("div");
    tr.className = "tr";
    Object.assign(tr.dataset, data);
    ti.appendChild(tr);
    return tr;
  };
  const clickRow = (
    a: ReturnType<typeof panelApp>,
    key: string,
    mods: object = {},
  ) => a.onClick({ target: rowLine(key), preventDefault() {}, ...mods });
  const key = (
    a: ReturnType<typeof panelApp>,
    dom: ReturnType<typeof fakeDom>,
    rowKey: string,
    k: string,
    mods: object = {},
  ) => {
    const ti = new FakeEl("div");
    ti.dataset.key = rowKey;
    ti.setAttribute("role", "treeitem");
    let prevented = false;
    a.onKey({
      key: k,
      target: ti,
      preventDefault: () => (prevented = true),
      ...mods,
    });
    void dom;
    return prevented;
  };
  const SUITES: TreeNode[] = [
    {
      d: "Cart",
      k: "suite",
      s: "fail",
      pos: "0",
      id: "m/p0/CartTestSuite",
      n: "1 failed",
      nt: "fail",
      c: [
        {
          d: "adds",
          k: "block",
          s: "fail",
          pos: "0.0",
          id: "m/p0/CartTestSuite/adds",
          loc: ["/a_test.go", 3],
        },
      ],
    },
    {
      d: "Stock",
      k: "suite",
      s: "pass",
      pos: "1",
      c: [{ d: "counts", k: "block", s: "pass", pos: "1.0" }],
    },
  ];

  it("draws the list as a tree: directories open, packages closed, one tab stop", () => {
    const { dom, a } = app();
    a.receive({ type: "now", model: nowModel() });
    const html = list(dom);
    expect(html.match(/role="treeitem"/g)).toHaveLength(16);
    expect(html).toMatch(
      /<div class="ti k-dir lv-1" role="treeitem" aria-level="1" aria-expanded="true" aria-label="a" tabindex="0" data-key="d:a">/,
    );
    expect(html).toMatch(
      /class="ti k-pkg lv-2" role="treeitem" aria-level="2" aria-expanded="false" aria-label="p0" tabindex="-1" data-key="p:m\/p0"/,
    );
    expect(html.match(/tabindex="0"/g)).toHaveLength(1);
    expect(html).toContain('aria-label="Open everything below a"');
    expect(html).not.toContain('class="deep');
  });

  it("opens a package on a click of its row, asking for its rows when they come into view", () => {
    const { dom, a } = app();
    a.receive({ type: "now", model: nowModel() });
    dom.posted.length = 0;
    clickRow(a, "p:m/p0");
    expect(dom.state()!.tree).toMatchObject({
      open: { "p:m/p0": true },
      focus: "p:m/p0",
    });
    expect(list(dom)).toContain("Loading the rows…");
    // Opened by hand: asked at once.
    expect(dom.posted).toEqual([{ type: "openPackage", pkg: "m/p0" }]);
    a.receive({ type: "package", pkg: "m/p0", rev: 1, nodes: SUITES });
    expect(list(dom)).toContain('data-key="n:m/p0:0"');
    expect(list(dom)).toContain('<span class="counts t-fail">1 failed</span>');
    // A suite opens whole: its rows show at once.
    clickRow(a, "n:m/p0:0");
    expect(list(dom)).toContain('data-key="n:m/p0:0.0"');
    expect(list(dom)).toContain('<span class="sw s-fail">FAIL</span>');
  });

  it("asks only for the packages in view when the whole list opens to Behaviors, and levels stay unpressed", () => {
    const { dom, a } = app();
    a.receive({ type: "now", model: nowModel() });
    dom.posted.length = 0;
    click(a, button({ act: "level", level: "behaviors" }));
    expect(dom.state()!.tree).toMatchObject({ level: "behaviors", open: {} });
    const lazy = dom.el("now-packages").querySelectorAll("[data-lazy]");
    expect(lazy).toHaveLength(14);
    expect(FakeIO.last!.seen.size).toBe(14);
    expect(dom.posted).toEqual([]);
    FakeIO.last!.show([lazy[0], lazy[1]]);
    expect(dom.posted).toEqual([
      { type: "openPackage", pkg: "m/p0" },
      { type: "openPackage", pkg: "m/p1" },
    ]);
    a.receive({ type: "package", pkg: "m/p0", rev: 1, nodes: SUITES });
    expect(list(dom)).toContain('data-key="n:m/p0:1.0"');
    expect(list(dom)).not.toContain("aria-pressed");
    // A toggle after the level is free.
    clickRow(a, "p:m/p0");
    expect(list(dom)).not.toContain('data-key="n:m/p0:0"');
  });

  it("opens or closes everything below a row with Alt-click, Shift+Arrow and its action", () => {
    const { dom, a } = app();
    a.receive({ type: "now", model: nowModel() });
    a.receive({ type: "package", pkg: "m/p0", rev: 1, nodes: SUITES });
    clickRow(a, "p:m/p0", { altKey: true });
    expect(dom.state()!.tree).toMatchObject({ deep: { "m/p0": true } });
    expect(list(dom)).toContain('data-key="n:m/p0:1.0"');
    expect(list(dom)).toContain('aria-label="Close everything below p0"');
    expect(key(a, dom, "p:m/p0", "ArrowLeft", { shiftKey: true })).toBe(true);
    expect(list(dom)).toContain('data-key="n:m/p0:0"');
    expect(list(dom)).not.toContain('data-key="n:m/p0:0.0"');
    click(a, button({ act: "treeAct", op: "openBelow" }, rowLine("d:a")));
    expect(dom.state()!.tree).toMatchObject({
      deep: { "m/p0": true, "m/p1": true, "m/p2": true },
    });
  });

  it("moves the focus with the arrow keys and keeps it on its row when rows arrive", () => {
    const { dom, a } = app();
    a.receive({ type: "now", model: nowModel() });
    expect(key(a, dom, "d:a", "ArrowDown")).toBe(true);
    expect(dom.state()!.tree).toMatchObject({ focus: "p:m/p0" });
    key(a, dom, "p:m/p0", "ArrowRight");
    a.receive({ type: "package", pkg: "m/p0", rev: 1, nodes: SUITES });
    expect(list(dom)).toMatch(/tabindex="0" data-key="p:m\/p0"/);
    key(a, dom, "p:m/p0", "ArrowRight");
    expect(dom.state()!.tree).toMatchObject({ focus: "n:m/p0:0" });
    // Closing the package gives the focus back to it.
    key(a, dom, "n:m/p0:0", "ArrowLeft");
    key(a, dom, "p:m/p0", "ArrowLeft");
    expect(list(dom)).toMatch(/tabindex="0" data-key="p:m\/p0"/);
  });

  it("copies a branch as Markdown through the host, at every level, with Ctrl/Cmd+C or its action", () => {
    const { dom, a } = app();
    a.receive({ type: "now", model: nowModel() });
    a.receive({ type: "package", pkg: "m/p0", rev: 1, nodes: SUITES });
    clickRow(a, "p:m/p0");
    clickRow(a, "n:m/p0:0");
    dom.posted.length = 0;
    key(a, dom, "d:a", "c", { ctrlKey: true });
    key(a, dom, "p:m/p0", "c", { metaKey: true });
    key(a, dom, "n:m/p0:0", "c", { ctrlKey: true });
    expect(key(a, dom, "n:m/p0:0.0", "c", { ctrlKey: true })).toBe(false);
    click(a, button({ act: "treeAct", op: "copy" }, rowLine("n:m/p0:1")));
    expect(dom.posted).toEqual([
      { type: "copy", label: "a/", pkgs: ["m/p0", "m/p1", "m/p2"] },
      { type: "copy", label: "p0", pkgs: ["m/p0"] },
      { type: "copy", label: "Cart", pkg: "m/p0", pos: "0" },
      { type: "copy", label: "Stock", pkg: "m/p0", pos: "1" },
    ]);
  });

  it("runs a directory's packages, a package, and a row by its item", () => {
    const { dom, a } = app();
    a.receive({ type: "now", model: nowModel() });
    a.receive({ type: "package", pkg: "m/p0", rev: 1, nodes: SUITES });
    clickRow(a, "p:m/p0");
    dom.posted.length = 0;
    click(a, button({ act: "treeAct", op: "run" }, rowLine("d:a")));
    click(a, button({ act: "treeAct", op: "run" }, rowLine("p:m/p0")));
    click(a, button({ act: "treeAct", op: "debug" }, rowLine("n:m/p0:0")));
    expect(dom.posted).toEqual([
      { type: "run", ids: ["m/p0", "m/p1", "m/p2"] },
      { type: "run", id: "m/p0" },
      { type: "debug", id: "m/p0/CartTestSuite", pkg: "m/p0", pos: "0" },
    ]);
  });

  it("shows a row's actions as a menu on right-click, Copy with its shortcut, and leaves the rest of the page its own menu", () => {
    const { dom, a } = app();
    a.receive({ type: "now", model: nowModel() });
    let prevented = false;
    const line = rowLine("p:m/p0");
    line.closest = ((sel: string) =>
      sel === "#now-packages .tr" || sel === ".tr"
        ? line
        : FakeEl.prototype.closest.call(line, sel)) as never;
    dom.fire("contextmenu", {
      target: line,
      clientX: 10,
      clientY: 20,
      preventDefault: () => (prevented = true),
    });
    expect(prevented).toBe(true);
    const menu = dom.el("ctxmenu");
    expect(menu.hidden).toBe(false);
    const items = [...menu.innerHTML.matchAll(/data-op="(\w+)"/g)].map(
      (m) => m[1],
    );
    expect(items).toEqual(["openBelow", "closeBelow", "copy", "run"]);
    expect(menu.innerHTML).toContain("Ctrl+C");
    dom.posted.length = 0;
    click(a, button({ act: "ctxItem", op: "copy", key: "p:m/p0" }));
    expect(menu.hidden).toBe(true);
    expect(dom.posted).toEqual([{ type: "copy", label: "p0", pkgs: ["m/p0"] }]);
    let elsewhere = false;
    dom.fire("contextmenu", {
      target: new FakeEl("div"),
      preventDefault: () => (elsewhere = true),
    });
    expect(elsewhere).toBe(false);
  });

  it("reveals a behavior of a package not loaded yet: opens the way, asks for its rows, then focuses it", () => {
    const { dom, a } = app();
    a.receive({ type: "now", model: nowModel() });
    dom.posted.length = 0;
    click(a, button({ act: "reveal", pkg: "m/p0", pos: "0.0" }));
    expect(dom.posted).toEqual([{ type: "openPackage", pkg: "m/p0" }]);
    expect(dom.state()!.tree).toMatchObject({
      focus: "n:m/p0:0.0",
      open: { "d:a": true, "p:m/p0": true, "n:m/p0:0": true },
    });
    a.receive({ type: "package", pkg: "m/p0", rev: 1, nodes: SUITES });
    expect(list(dom)).toMatch(/tabindex="0" data-key="n:m\/p0:0.0"/);
    expect(dom.focused).toBe("n:m/p0:0.0");
  });

  it("says what a copy did in a line that goes by itself", () => {
    const { dom, a } = app();
    a.receive({ type: "toast", text: "Copied p0 as Markdown: 2 behaviors." });
    expect(dom.el("toast").hidden).toBe(false);
    expect(dom.el("toast").textContent).toBe(
      "Copied p0 as Markdown: 2 behaviors.",
    );
    dom.flushTimers();
    expect(dom.el("toast").hidden).toBe(true);
  });

  it("keeps a package's rows when a new summary comes, and asks for them again in view", () => {
    const { dom, a } = app({
      tree: { open: { "p:m/p0": true }, deep: {}, level: "packages" },
    });
    a.receive({ type: "now", model: nowModel() });
    a.receive({
      type: "package",
      pkg: "m/p0",
      rev: 1,
      nodes: [{ d: "kept", k: "block", s: "pass", pos: "0" }],
    });
    dom.posted.length = 0;
    a.receive({
      type: "now",
      model: {
        ...nowModel({
          tree: tree((r) => ({ ...r, counts: "live " + r.counts })),
        }),
        rev: 2,
      },
    });
    expect(list(dom)).toContain("live 0 passed");
    expect(list(dom)).toContain("kept");
    const lazy = dom.el("now-packages").querySelectorAll("[data-lazy]");
    expect(lazy).toHaveLength(0);
    // Out of date rows are asked for again once in view.
    expect(dom.posted).toEqual([]);
    FakeIO.last!.show([...FakeIO.last!.seen]);
    expect(dom.posted).toEqual([{ type: "openPackage", pkg: "m/p0" }]);
  });

  it("shows what a search finds, open in place under its folders, and the list as it was once cleared", () => {
    const { dom, a } = app({ tree: { open: {}, deep: {}, level: "suites" } });
    a.receive({ type: "now", model: nowModel() });
    const box = dom.el("search");
    box.value = "adds";
    a.onInput({ target: box });
    dom.flushTimers();
    expect(dom.posted.at(-1)).toEqual({ type: "search", text: "adds" });
    expect(dom.el("now-packages").hidden).toBe(true);
    expect(dom.el("now-found").innerHTML).toContain("Searching…");
    a.receive({
      type: "found",
      query: "other",
      rev: 1,
      results: [],
      total: 0,
      shown: 0,
    });
    expect(dom.el("now-found").innerHTML).toContain("Searching…");
    a.receive({
      type: "found",
      query: "adds",
      rev: 1,
      results: [
        {
          pkg: "m/p4",
          nodes: [
            {
              d: "Cart",
              k: "suite",
              s: "pass",
              pos: "0",
              c: [{ d: "adds <it>", k: "block", s: "pass", pos: "0.0" }],
            },
          ],
        },
      ],
      total: 40,
      shown: 1,
    });
    const found = dom.el("now-found").innerHTML;
    expect(found).toContain("40 matches; the first 1 show.");
    expect(found).toContain('b <span class="dim">1 of 11 packages</span>');
    expect(found).toContain("adds &lt;it&gt;");
    expect(found).toMatch(/data-pos="0" open>/);
    expect(found).not.toContain("p5");
    // What it found is drawn with the list's rows, under its directory and
    // package, and its actions are the list's icons.
    expect(found).toContain(
      '<div class="ti k-dir lv-1"><div class="tr static"><span class="chev-slot"></span><span class="lbl dir-name">b ',
    );
    expect(found).toContain('<div class="ti k-pkg lv-2" data-pkg="m/p4">');
    expect(found).toContain(
      '<details class="ti k-suite lv-3 s-pass" data-pos="0" open><summary class="tr"><span class="chev-slot"><svg class="chev"',
    );
    expect(found).toContain(
      'class="ibtn" data-act="copyNode" data-label="Cart" aria-label="Copy Cart as Markdown"',
    );
    // Copy on a found branch copies it, as the list's own Copy does.
    const pkgRow = new FakeEl("div");
    pkgRow.dataset.pkg = "m/p4";
    const suiteRow = new FakeEl("details");
    suiteRow.dataset.pos = "0";
    pkgRow.appendChild(suiteRow);
    dom.posted.length = 0;
    click(a, button({ act: "copyNode", label: "Cart" }, suiteRow));
    expect(dom.posted).toEqual([
      { type: "copy", label: "Cart", pkg: "m/p4", pos: "0" },
    ]);
    box.value = "";
    a.onInput({ target: box });
    dom.flushTimers();
    expect(dom.el("now-packages").hidden).toBe(false);
    expect(dom.el("now-found").hidden).toBe(true);
    expect((dom.state()!.tree as { level: string }).level).toBe("suites");
  });

  it("asks a search again of a new summary and of other chips", () => {
    const { dom, a } = app({ search: "adds" });
    expect(dom.posted.at(-1)).toEqual({ type: "search", text: "adds" });
    a.receive({ type: "now", model: nowModel() });
    dom.posted.length = 0;
    a.receive({ type: "now", model: { ...nowModel(), rev: 2 } });
    click(a, button({ act: "chip", status: "fail" }));
    expect(dom.posted).toEqual([
      { type: "search", text: "adds" },
      { type: "filters", filters: ["fail"] },
      { type: "search", text: "adds" },
    ]);
  });

  it("offers Run all tests first in More actions, then Rerun failed, then the rest", () => {
    const { dom, a } = app();
    click(a, button({ act: "menu" }));
    const menu = dom.el("menu").innerHTML;
    const items = [...menu.matchAll(/data-item="([^"]+)">([^<]+)</g)].map(
      (m) => m[2],
    );
    expect(items).toEqual([
      "Run all tests",
      "Rerun failed",
      "Refresh",
      "Copy as Markdown",
      "Clear results",
    ]);
    expect(menu.indexOf('role="separator"')).toBeGreaterThan(
      menu.indexOf("Rerun failed"),
    );
    expect(menu.indexOf('role="separator"')).toBeLessThan(
      menu.indexOf("Refresh"),
    );
    dom.posted.length = 0;
    click(a, button({ act: "menuItem", item: "runTests" }));
    expect(dom.posted).toEqual([{ type: "runTests" }]);
  });

  it("offers Refresh in the Scenarios tab's More actions, after a separator, and asks the host for it", () => {
    const { dom, a } = app(null, { tab: "scenarios" });
    click(a, button({ act: "menu" }));
    const menu = dom.el("menu").innerHTML;
    const items = [...menu.matchAll(/data-item="([^"]+)">([^<]+)</g)].map(
      (m) => [m[1], m[2]],
    );
    expect(items).toEqual([
      ["runTests", "Run all tests"],
      ["runChanged", "Run changed packages"],
      ["scenariosRefresh", "Refresh"],
    ]);
    expect(menu.indexOf('role="separator"')).toBeGreaterThan(
      menu.indexOf("Run changed packages"),
    );
    expect(menu.indexOf('role="separator"')).toBeLessThan(
      menu.indexOf("scenariosRefresh"),
    );
    dom.posted.length = 0;
    click(a, button({ act: "menuItem", item: "scenariosRefresh" }));
    expect(dom.posted).toEqual([{ type: "scenariosRefresh" }]);
  });

  it("sends a card's Rerun and Debug with the row's item, package and place", () => {
    const { dom, a } = app();
    const tree = new FakeEl("div");
    tree.dataset.pkg = "m/a";
    const row = new FakeEl("div");
    Object.assign(row.dataset, { pos: "0.1", id: "m/a/S/x" });
    tree.appendChild(row);
    dom.posted.length = 0;
    click(a, button({ act: "run" }, row));
    click(a, button({ act: "debug" }, row));
    expect(dom.posted).toEqual([
      { type: "run", pkg: "m/a", pos: "0.1", id: "m/a/S/x" },
      { type: "debug", pkg: "m/a", pos: "0.1", id: "m/a/S/x" },
    ]);
  });

  it("asks for a card's output once, and narrows by a chip through the host", () => {
    const { dom, a } = app();
    a.receive({ type: "now", model: nowModel() });
    const art = new FakeEl("article");
    art.dataset.pkg = "m/a";
    dom.posted.length = 0;
    const b = button({ act: "fullOutput", key: "k1", pos: "0.1" }, art);
    click(a, b);
    a.receive({ type: "output", key: "k1", lines: [["boom"]] });
    expect(dom.el("now-attention").innerHTML).toContain("boom");
    click(a, b);
    click(a, b);
    expect(dom.posted).toEqual([
      { type: "output", key: "k1", pkg: "m/a", pos: "0.1" },
    ]);
    click(a, button({ act: "chip", status: "fail" }));
    expect(dom.posted.at(-1)).toEqual({ type: "filters", filters: ["fail"] });
    expect(dom.el("now-chips").innerHTML).toContain('aria-pressed="true"');
  });

  it("searches after the typing settles", () => {
    const { dom, a } = app();
    const box = dom.el("search");
    box.value = "cart";
    a.onInput({ target: box });
    expect(
      dom.posted.filter((m) => (m as { type: string }).type === "search"),
    ).toEqual([]);
    dom.flushTimers();
    expect(dom.posted.at(-1)).toEqual({ type: "search", text: "cart" });
    expect(dom.state()!.search).toBe("cart");
    box.value = "";
    a.onInput({ target: box });
    dom.flushTimers();
    expect(dom.posted.at(-1)).toEqual({ type: "search", text: "cart" });
  });

  it("routes a Change or Runs button by its scope, and a run's Stop by its session", () => {
    const { dom, a } = app();
    dom.posted.length = 0;
    click(a, button({ act: "accept", key: "d1", scope: "change" }));
    click(a, button({ act: "open", key: "r1", scope: "runs" }));
    click(a, button({ act: "stopSession", session: "7" }));
    expect(dom.posted).toEqual([
      { type: "change", act: "accept", key: "d1" },
      { type: "runs", act: "open", key: "r1" },
      { type: "stopSession", id: 7 },
    ]);
  });

  it("takes Change evidence to the Runs tab, and asks for a package's behaviors when one opens", () => {
    const { dom, a } = app(null, { tab: "change" });
    a.receive({ type: "change", model: changeTab() });
    dom.posted.length = 0;
    click(a, button({ act: "changePackage", pkg: "./shop" }));
    expect(dom.posted).toEqual([
      { type: "change", act: "changePackage", key: "./shop" },
    ]);
    a.receive({
      type: "changePackage",
      pkg: "./shop",
      rows: [
        {
          key: "b:0",
          suite: "Cart",
          sign: "+",
          change: "added",
          text: "copies",
          where: "c.go:1",
          canOpen: false,
          canRun: false,
        },
      ],
    });
    expect(dom.el("change-body").innerHTML).toContain("copies");
    click(a, button({ act: "evidence", scope: "change" }));
    expect(dom.el("tab-runs").hidden).toBe(false);
  });

  it("opens one of the document's other lists, and keeps it open across a redraw", () => {
    const { dom, a } = app(null, { tab: "change" });
    const model = changeTab({ lists: [{ title: "Notes", items: ["a note"] }] });
    a.receive({ type: "change", model });
    expect(dom.el("change-body").innerHTML).not.toContain("<li>a note</li>");
    click(a, button({ act: "changeList", list: "Notes" }));
    expect(dom.el("change-body").innerHTML).toContain("<li>a note</li>");
    a.receive({ type: "change", model });
    expect(dom.el("change-body").innerHTML).toContain("<li>a note</li>");
    click(a, button({ act: "changeList", list: "Notes" }));
    expect(dom.el("change-body").innerHTML).not.toContain("<li>a note</li>");
  });

  it("gives every row that opens, on every tab, the one arrow, and no other way to open", () => {
    const { dom, a } = app(null, { tab: "now" });
    a.receive({
      type: "now",
      model: nowModel({ noSuites: { text: "1 package", names: ["m/x"] } }),
    });
    a.receive({ type: "package", pkg: "m/p0", rev: 1, nodes: SUITES });
    clickRow(a, "p:m/p0");
    const now =
      dom.el("now-packages").innerHTML + dom.el("now-attention").innerHTML;
    const box = dom.el("search");
    box.value = "adds";
    a.onInput({ target: box });
    dom.flushTimers();
    a.receive({
      type: "found",
      query: "adds",
      rev: 1,
      results: [{ pkg: "m/p0", nodes: SUITES }],
      total: 1,
      shown: 1,
    });
    const found = dom.el("now-found").innerHTML;
    a.receive({
      type: "change",
      model: changeTab({
        accepted: [{ ...changeTab().decisions[1], accepted: true }],
        lists: [{ title: "Notes", items: ["a note"] }],
      }),
    });
    a.receive({ type: "tab", tab: "change" });
    click(a, button({ act: "changePackage", pkg: "./shop" }));
    const change = dom.el("change-body").innerHTML;
    a.receive({ type: "scenarios", model: scenariosTab() });
    a.receive({ type: "tab", tab: "scenarios" });
    click(a, button({ act: "scenariosCap", key: "checkout" }));
    a.receive({
      type: "scenariosCapability",
      key: "checkout",
      ...capabilityRows(scenariosDoc, "checkout", { filters: [], query: "" }),
    });
    const scenarios = dom.el("scenarios-body").innerHTML;
    a.receive({
      type: "runs",
      model: { cards: [card()], earlier: [card({ key: "e1" })] } as RunsTab,
    });
    a.receive({ type: "tab", tab: "runs" });
    const runs = dom.el("runs-body").innerHTML;
    const ARROW = '<span class="chev-slot"><svg class="chev';
    const seen: Record<string, number> = {};
    for (const html of [now, found, change, scenarios, runs]) {
      // No glyph for an arrow, and no details but the list's own rows.
      expect(html).not.toMatch(/[▸▾▶▼]/);
      expect(html.replace(/<details class="ti /g, "")).not.toContain(
        "<details",
      );
      for (const m of html.matchAll(
        /<(\w+)([^>]*) aria-expanded="(?:true|false)"[^>]*>/g,
      )) {
        const cls = / class="([^"]*)"/.exec(m[2])?.[1] ?? "";
        const kind = cls.split(" ")[0];
        seen[kind] = (seen[kind] ?? 0) + 1;
        const after = html.slice(m.index + m[0].length);
        // A link in a line of actions names what it does next; every other
        // thing that opens is a row with the arrow first.
        if (kind === "link") continue;
        expect(["ti", "tr", "tr-main", "fold"]).toContain(kind);
        expect(
          kind === "ti" ? after.replace(/^<div class="tr[^"]*">/, "") : after,
        ).toMatch(new RegExp(`^${ARROW}`));
      }
      // A found branch opens as a details does: the same arrow, turned by it.
      for (const m of html.matchAll(
        /<details class="ti [^>]*><summary class="tr">/g,
      ))
        expect(html.slice(m.index + m[0].length)).toMatch(
          new RegExp(`^${ARROW}`),
        );
    }
    expect(Object.keys(seen).sort()).toEqual([
      "fold",
      "link",
      "ti",
      "tr",
      "tr-main",
    ]);
  });

  it("follows the host to a tab, and draws the Running block there", () => {
    const { dom, a } = app();
    a.receive({ type: "tab", tab: "runs" });
    a.receive({
      type: "running",
      items: [
        {
          id: 1,
          kind: "run",
          label: "Tests: 3 items",
          elapsed: "0:03",
          stopping: false,
        },
      ],
    });
    expect(dom.el("tab-runs").hidden).toBe(false);
    expect(dom.el("runs-running").innerHTML).toContain("Tests: 3 items");
  });

  it("draws what it kept at once after a reload, before the host answers", () => {
    const first = app();
    first.a.receive({ type: "now", model: nowModel() });
    const kept = first.dom.state();
    const { dom } = app(kept);
    expect(dom.el("now-ctx").innerHTML).toContain(
      "results are up to date with your files",
    );
  });
});

describe("the panel's document", () => {
  it("embeds what the host gives it so no text can close the script", () => {
    const html = buildShell({
      nonce: "abc",
      cspSource: "vscode-resource:",
      has: { change: true, scenarios: true, runs: false },
    });
    expect(html).toContain("script-src 'nonce-abc'");
    expect(html.match(/<\/script>/g)).toHaveLength(1);
    expect(
      panelScript({
        tab: "now",
        has: { change: true, scenarios: true, runs: true },
      }),
    ).not.toMatch(/<\/script/i);
  });

  it("reads Now, Change, Scenarios, Runs on its tab bar, a tab without its scope hidden", () => {
    const html = buildShell({
      nonce: "abc",
      cspSource: "vscode-resource:",
      has: { change: true, scenarios: true, runs: true },
    });
    const labels = [...html.matchAll(/role="tab"[^>]*>(\w+)/g)].map(
      (m) => m[1],
    );
    expect(labels).toEqual(["Now", "Change", "Scenarios", "Runs"]);
    expect(html).toContain('id="badge-scenarios"');
    const without = buildShell({
      nonce: "abc",
      cspSource: "vscode-resource:",
      has: { change: true, scenarios: false, runs: true },
    });
    expect(without).toMatch(/id="tab-btn-scenarios"[^>]* hidden>/);
  });

  it("runs on the webview's globals alone, drawing every tab from the host's messages", () => {
    const dom = fakeDom();
    const context = vm.createContext({
      acquireVsCodeApi: () => dom.vscode,
      document: dom.document,
      window: dom.window,
    });
    vm.runInContext(
      panelScript({
        tab: "now",
        has: { change: true, scenarios: true, runs: true },
      }),
      context,
    );
    expect(dom.posted[0]).toMatchObject({ type: "ready", tab: "now" });
    dom.send({ type: "now", model: nowModel() });
    dom.send({
      type: "package",
      pkg: "m/p0",
      rev: 1,
      nodes: [
        {
          d: "row <x>",
          k: "suite",
          s: "fail",
          pos: "0",
          c: [
            {
              d: "leaf",
              k: "block",
              s: "pass",
              pos: "0.0",
              tags: [{ text: "NOT RUN" }],
            },
          ],
        },
      ],
    });
    dom.send({ type: "change", model: changeTab() });
    dom.send({
      type: "runs",
      model: {
        busy: false,
        headline: "One run",
        cards: [card({ runs: [card()] })],
        earlier: [],
      },
    });
    dom.send({
      type: "running",
      items: [
        { id: 1, kind: "run", label: "x", elapsed: "0:01", stopping: false },
      ],
    });
    dom.send({ type: "scenarios", model: scenariosTab() });
    dom.send({ type: "tab", tab: "change" });
    dom.send({ type: "tab", tab: "scenarios" });
    expect(dom.el("scenarios-body").innerHTML).toContain(
      "5 of 18 scenarios failing or matched unclearly",
    );
    dom.send({ type: "tab", tab: "runs" });
    expect(dom.el("now-ctx").innerHTML).toContain(
      "results are up to date with your files",
    );
    expect(dom.el("change-body").innerHTML).toContain(
      "2 changes need your decision",
    );
    expect(dom.el("runs-body").innerHTML).toContain("One run");
    expect(dom.el("runs-running").innerHTML).toContain("Running now");
  });
});
