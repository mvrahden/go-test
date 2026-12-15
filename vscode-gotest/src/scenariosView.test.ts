import { describe, it, expect } from "vitest";
import { readFileSync } from "node:fs";
import * as path from "node:path";
import {
  parseScenariosDocument,
  type Scenario,
  type ScenariosDocument,
  type ScenarioStatus,
} from "./scenariosModel.js";
import {
  buildScenariosTab,
  capabilityRows,
  failedScenariosTab,
  NO_SPECS_TITLE,
  scenarioTargets,
} from "./scenariosView.js";
import { MESSAGE_BUDGET } from "./panel/protocol.js";

// A schema-2 document the CLI wrote for a run of the conformance fixture
// module tests/conformance/testdata/scenarios.
const recorded = parseScenariosDocument(
  readFileSync(
    path.join(__dirname, "..", "testdata", "scenarios", "document.json"),
    "utf-8",
  ),
)!;

const all = { filters: [] as ScenarioStatus[], query: "" };

function scenario(over: Partial<Scenario>): Scenario {
  return {
    capability: "cart",
    file: "specs/cart/spec.md",
    requirement: "Totals",
    title: "A total",
    line: 10,
    status: "verified",
    conditions: [{ keyword: "WHEN", text: "a total", line: 11, its: [] }],
    whens: [],
    clauses: [],
    ...over,
  };
}

// docOf counts the scenarios into the summary, as the CLI does.
function docOf(scenarios: Scenario[]): ScenariosDocument {
  const statuses: Record<string, number> = {};
  for (const s of scenarios) statuses[s.status] = (statuses[s.status] ?? 0) + 1;
  return {
    version: "v1.43.0",
    schema: 2,
    evidence: "input",
    specs: [...new Set(scenarios.map((s) => s.file))],
    summary: { scenarios: scenarios.length, statuses, unstated: 0 },
    scenarios,
    incomplete: [],
    unreadable: [],
  };
}

describe("buildScenariosTab", () => {
  const tab = buildScenariosTab(recorded, all);

  it("notes the test methods source cannot read, each once, only beside an unbound scenario", () => {
    const incomplete = [
      "CartTestSuite.TestRows: shop/cart_suite_test.go:12:3: Each over entries that are not a literal table",
      "CartTestSuite.TestRows: shop/cart_suite_test.go:19:4: It description is not a string literal",
      "CartTestSuite.TestRows: stock/cart_suite_test.go:7:3: It description is not a string literal",
    ];
    expect(buildScenariosTab({ ...recorded, incomplete }, all).notice).toBe(
      "4 scenarios without a test may still have one: 2 test methods name behaviors only while running, and scenarios are matched to tests by reading the source. Write a behavior's name as plain text, and a table's rows out, to have it matched.",
    );
    expect(
      buildScenariosTab(
        { ...recorded, incomplete: incomplete.slice(0, 2) },
        all,
      ).notice,
    ).toContain(": 1 test method names behaviors only while running,");
    const bound = docOf(
      recorded.scenarios.filter((s) => s.status !== "unbound"),
    );
    expect(
      buildScenariosTab({ ...bound, incomplete }, all).notice,
    ).toBeUndefined();
  });

  it("counts each status on a chip, failing first", () => {
    expect(tab.chips.map((c) => [c.status, c.count])).toEqual([
      ["failing", 2],
      ["ambiguous", 3],
      ["unbound", 4],
      ["stale", 0],
      ["vacuous", 1],
      ["not-run", 2],
      ["verified", 6],
    ]);
    expect(tab.chips.map((c) => c.label)).toEqual([
      "Failing",
      "Unclear match",
      "No test",
      "Out of date",
      "No assertion",
      "Not run",
      "Verified",
    ]);
  });

  it("keeps a bound chip only when a scenario is bound", () => {
    const doc = docOf([
      scenario({ status: "bound" }),
      scenario({ status: "unbound", line: 20 }),
    ]);
    expect(buildScenariosTab(doc, all).chips.at(-1)).toEqual({
      tip: "Matched to a test; no run has judged it yet.",
      status: "bound",
      label: "Has a test",
      count: 1,
    });
  });

  it("asks attention for failing and ambiguous scenarios, as the summary counts them", () => {
    expect(tab.attention).toBe(5);
    const doc = docOf([scenario({ status: "failing" })]);
    doc.summary.statuses = { failing: 7, ambiguous: 2, unbound: 40, stale: 3 };
    expect(buildScenariosTab(doc, all).attention).toBe(9);
  });

  it("shows failing, then ambiguous, then unbound cards, six of them, and counts the rest", () => {
    expect(tab.cards[0].kind).toBe("failing");
    expect(tab.cards[0].title).toBe("A failed payment");
    expect(tab.cards.map((c) => c.kind)).toEqual([
      "failing",
      "failing",
      "ambiguous",
      "ambiguous",
      "ambiguous",
      "unbound",
    ]);
    expect(tab.moreCards).toBe(
      "And 3 more (no test). Use the filters above to list them.",
    );
  });

  it("lays a card's clauses out with their places, toned by their own status", () => {
    const card = tab.cards[0];
    expect(card.where).toBe("checkout / Payment");
    expect(card.spec).toEqual(["specs/checkout/spec.md", 15]);
    expect(card.clauses).toContainEqual({
      keyword: "THEN",
      text: "keeps the order open",
      tone: "fail",
      at: ["checkout/checkout_suite_test.go", 22],
    });
    expect(card.test).toEqual({
      pkg: "scenmod/checkout",
      file: "checkout/checkout_suite_test.go",
      line: 22,
    });
    const tones = buildScenariosTab(
      docOf([
        scenario({
          status: "failing",
          clauses: [
            { keyword: "THEN", text: "a", line: 1, status: "failing", its: [] },
            { keyword: "AND", text: "b", line: 2, status: "verified", its: [] },
            { keyword: "AND", text: "c", line: 3, status: "not-run", its: [] },
            { keyword: "AND", text: "d", line: 4, its: [] },
          ],
        }),
      ]),
      all,
    ).cards[0].clauses.map((c) => c.tone);
    expect(tones).toEqual(["none", "fail", "pass", "none", "none"]);
  });

  it("gives an unbound card the CLI's problem as its reason, and invents none", () => {
    const doc = docOf([
      scenario({
        status: "unbound",
        problem: "a scenario needs a WHEN",
        clauses: [
          {
            keyword: "THEN",
            text: "pays",
            line: 12,
            status: "unbound",
            its: [],
          },
        ],
      }),
      scenario({
        status: "unbound",
        line: 20,
        clauses: [
          {
            keyword: "THEN",
            text: "pays",
            line: 22,
            status: "unbound",
            its: [],
          },
        ],
      }),
    ]);
    const [withProblem, without] = buildScenariosTab(doc, all).cards;
    expect(withProblem.reason).toBe("a scenario needs a WHEN");
    expect(without.reason).toBeUndefined();
    expect(without.clauses.find((c) => c.text === "pays")?.at).toBeUndefined();
  });

  describe("a scenario whose test this build leaves out", () => {
    const need = (kind: string, value: string, text: string) => ({
      kind,
      value,
      text,
    });
    const place = {
      package: "m/ops",
      file: "ops/ops_suite_test.go",
      line: 14,
      path: ["TestOpsTestSuite", "TestDrain", "a node is drained"],
      needs: [
        need("tag", "rehearsal", "behind rehearsal"),
        need("os", "linux", "Linux only"),
      ],
    };
    // As the CLI writes it: unbound, with the file.
    const raw = (leftOut: unknown[], over = {}) => ({
      version: "v1.44.0",
      schema: 2,
      evidence: "none",
      specs: ["specs/ops/spec.md"],
      summary: {
        scenarios: 2,
        statuses: { unbound: 2 },
        unstated: 0,
        leftOut: 1,
      },
      scenarios: [
        { ...scenario({ status: "unbound", line: 6 }), leftOut },
        scenario({ status: "unbound", line: 20 }),
      ],
      incomplete: ["CartTestSuite.TestRows: a_test.go:1:1: why"],
      unreadable: [],
      ...over,
    });
    const doc = parseScenariosDocument(JSON.stringify(raw([place])))!;

    it("is counted apart from those without a test", () => {
      const tab = buildScenariosTab(doc, all);
      const count = (s: ScenarioStatus) =>
        tab.chips.find((c) => c.status === s)?.count;
      expect([count("unbound"), count("left-out")]).toEqual([1, 1]);
      expect(tab.headline).toBe("1 of 2 scenarios has no test");
      expect(tab.notice).toMatch(/^1 scenario without a test may still/);
      expect(tab.attention).toBe(0);
    });

    it("has a card that says what the build lacks and where the test is", () => {
      const card = buildScenariosTab(doc, {
        filters: ["left-out"],
        query: "",
      }).cards[0];
      expect(card.kind).toBe("left-out");
      expect(card.reason).toBe("behind rehearsal, Linux only");
      expect(card.test).toEqual({
        pkg: "m/ops",
        file: "ops/ops_suite_test.go",
        line: 14,
      });
      const row = capabilityRows(doc, "cart", all).rows[0];
      expect([row.status, row.leftOut]).toEqual([
        "left-out",
        "behind rehearsal, Linux only",
      ]);
      const key = "specs/cart/spec.md:6";
      expect(scenarioTargets(doc, key)?.leftOut).toBe(true);
      expect(scenarioTargets(doc, "specs/cart/spec.md:20")?.leftOut).toBe(
        false,
      );
    });

    it("leaves no notice of methods read only while running when every other has a test", () => {
      const only = raw([place]);
      only.scenarios.pop();
      only.summary.statuses.unbound = 1;
      const tab = buildScenariosTab(
        parseScenariosDocument(JSON.stringify(only))!,
        all,
      );
      expect(tab.notice).toBeUndefined();
      expect(tab.headline).toBe(
        "1 of 2 scenarios has its test outside this build",
      );
    });

    it("names a left-out file the CLI could not read", () => {
      const torn = raw([place], {
        incomplete: [],
        leftOutUnread: [
          {
            file: "torn/torn_test.go",
            needs: [need("tag", "torn", "behind torn")],
            why: "undefined: x",
          },
        ],
      });
      expect(
        buildScenariosTab(parseScenariosDocument(JSON.stringify(torn))!, all)
          .notice,
      ).toBe(
        "1 test file outside this build could not be read: torn/torn_test.go (behind torn): undefined: x.",
      );
    });
  });

  it("lists capabilities that need a look first, the rest by name", () => {
    expect(tab.capabilities.map((c) => [c.name, c.hot])).toEqual([
      ["cart", true],
      ["checkout", true],
      ["stock", true],
    ]);
    const doc = docOf([
      scenario({ capability: "b", status: "verified" }),
      scenario({ capability: "a", status: "verified" }),
      scenario({ capability: "z", status: "stale" }),
      scenario({ capability: "c", status: "vacuous" }),
      scenario({ capability: "y", status: "unbound" }),
    ]);
    expect(
      buildScenariosTab(doc, all).capabilities.map((c) => [c.name, c.hot]),
    ).toEqual([
      ["y", true],
      ["z", true],
      ["a", false],
      ["b", false],
      ["c", false],
    ]);
  });

  it("counts a capability's scenarios by their own status, and its requirements", () => {
    const checkout = tab.capabilities.find((c) => c.key === "checkout")!;
    expect(checkout.counts).toBe(
      "2 failing · 1 no assertion · 2 not run · 1 verified",
    );
    expect(checkout.tone).toBe("fail");
    expect(checkout.requirements).toBe(
      new Set(
        recorded.scenarios
          .filter((s) => s.capability === "checkout")
          .map((s) => s.requirement),
      ).size,
    );
    expect(tab.total).toBe("18 scenarios in 3 capabilities");
  });

  it("narrows cards and capabilities to the chips and the search", () => {
    const failing = buildScenariosTab(recorded, {
      filters: ["failing"],
      query: "",
    });
    expect(failing.cards.map((c) => c.kind)).toEqual(["failing", "failing"]);
    expect(failing.capabilities.map((c) => c.key)).toEqual(["checkout"]);
    expect(failing.attention).toBe(5);
    const found = buildScenariosTab(recorded, {
      filters: [],
      query: "PARCELS",
    });
    expect(found.cards.map((c) => c.title)).toEqual(["Parcels"]);
  });

  it("carries capability rows only, so a large document fits one message", () => {
    const big = docOf(
      Array.from({ length: 900 }, (_, i) =>
        scenario({
          title: `Scenario ${i} ${"x".repeat(200)}`,
          line: i + 1,
          status: i % 3 === 0 ? "failing" : "verified",
        }),
      ),
    );
    const t = buildScenariosTab(big, all);
    expect(t.cards).toHaveLength(6);
    expect(JSON.stringify({ type: "scenarios", model: t }).length).toBeLessThan(
      MESSAGE_BUDGET,
    );
  });
});

describe("capabilityRows", () => {
  it("lists one capability's scenarios as rows", () => {
    const { rows, more } = capabilityRows(recorded, "checkout", all);
    expect(more).toBeUndefined();
    expect(rows.map((r) => r.title)).toEqual(
      recorded.scenarios
        .filter((s) => s.capability === "checkout")
        .map((s) => s.title),
    );
    expect(rows.find((r) => r.title === "A failed payment")).toMatchObject({
      key: "specs/checkout/spec.md:15",
      requirement: "Payment",
      status: "failing",
      spec: ["specs/checkout/spec.md", 15],
    });
  });

  it("narrows the rows to the chips and the search", () => {
    const { rows } = capabilityRows(recorded, "checkout", {
      filters: ["not-run"],
      query: "",
    });
    expect(rows.map((r) => r.status)).toEqual(["not-run", "not-run"]);
  });

  it("cuts a capability of 900 scenarios to fit one message, and counts what it leaves out", () => {
    const big = docOf(
      Array.from({ length: 900 }, (_, i) =>
        scenario({
          title: `Scenario ${i} ${"x".repeat(200)}`,
          line: i + 1,
          clauses: [
            {
              keyword: "THEN",
              text: "y".repeat(100),
              line: i + 2,
              status: "verified",
              its: [
                {
                  package: "example.com/cart",
                  file: "cart/cart_suite_test.go",
                  line: i,
                  path: ["TestCartTestSuite", "TestTotals", "a total"],
                  status: "verified",
                },
              ],
            },
          ],
        }),
      ),
    );
    const { rows, more } = capabilityRows(big, "cart", all);
    expect(more).toBeGreaterThan(0);
    expect(rows.length + more!).toBe(900);
    expect(
      JSON.stringify({ type: "scenariosCapability", key: "cart", rows, more })
        .length,
    ).toBeLessThan(MESSAGE_BUDGET);
  });
});

describe("failedScenariosTab", () => {
  it("is the tab with the error and nothing else", () => {
    expect(failedScenariosTab("boom")).toEqual({
      busy: false,
      error: "boom",
      chips: [],
      cards: [],
      capabilities: [],
      total: "",
      attention: 0,
    });
  });

  it("names the title of a folder without spec files", () => {
    expect(NO_SPECS_TITLE).toBe("No scenarios in this folder");
  });
});
