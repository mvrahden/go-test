import { describe, it, expect } from "vitest";
import { readFileSync } from "node:fs";
import * as path from "node:path";
import { parseScenariosDocument, SCENARIOS_SCHEMA } from "./scenariosModel.js";

// A schema-2 document the CLI wrote for a run of the conformance fixture
// module tests/conformance/testdata/scenarios.
const recordedScenarios = readFileSync(
  path.join(__dirname, "..", "testdata", "scenarios", "document.json"),
  "utf-8",
);

describe("parseScenariosDocument", () => {
  it("reads a recorded document with its 18 scenarios", () => {
    const doc = parseScenariosDocument(recordedScenarios);
    expect(doc).toBeDefined();
    expect(doc!.schema).toBe(SCENARIOS_SCHEMA);
    expect(doc!.evidence).toBe("input");
    expect(doc!.scenarios).toHaveLength(18);
    expect(doc!.summary.scenarios).toBe(18);
    expect(doc!.specs).toContain("specs/checkout/spec.md");
    const failed = doc!.scenarios.find((s) => s.title === "A failed payment");
    expect(failed).toMatchObject({
      capability: "checkout",
      status: "failing",
      clauses: [
        {
          keyword: "THEN",
          status: "failing",
          its: [{ file: "checkout/checkout_suite_test.go", status: "failing" }],
        },
      ],
    });
  });

  it("reads the lists the CLI leaves out as empty", () => {
    const doc = parseScenariosDocument(
      JSON.stringify({
        version: "v1.43.0",
        schema: 2,
        summary: { scenarios: 1, statuses: { unbound: 1 }, unstated: 0 },
        scenarios: [
          {
            capability: "cart",
            file: "specs/cart/spec.md",
            requirement: "Totals",
            title: "A refund",
            line: 3,
            status: "unbound",
            clauses: [{ keyword: "THEN", text: "pays", line: 5 }],
          },
        ],
      }),
    );
    expect(doc?.specs).toEqual([]);
    expect(doc?.incomplete).toEqual([]);
    expect(doc?.unreadable).toEqual([]);
    expect(doc?.evidence).toBe("none");
    expect(doc?.scenarios[0].conditions).toEqual([]);
    expect(doc?.scenarios[0].whens).toEqual([]);
    expect(doc?.scenarios[0].clauses[0].its).toEqual([]);
  });

  it("reads anything else as no document", () => {
    expect(parseScenariosDocument("{}")).toBeUndefined();
    expect(parseScenariosDocument("")).toBeUndefined();
    expect(parseScenariosDocument("not json")).toBeUndefined();
    expect(parseScenariosDocument("{broken")).toBeUndefined();
    expect(parseScenariosDocument("[]")).toBeUndefined();
    expect(
      parseScenariosDocument(JSON.stringify({ schema: 2, summary: {} })),
    ).toBeUndefined();
  });
});
