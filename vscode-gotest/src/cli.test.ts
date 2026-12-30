import { describe, it, expect, vi } from "vitest";

vi.mock("vscode", () => ({
  workspace: {
    workspaceFolders: [],
    getConfiguration: () => ({
      get: () => undefined,
    }),
  },
  Uri: { file: (p: string) => ({ fsPath: p }) },
  window: { showWarningMessage: vi.fn(), showErrorMessage: vi.fn() },
}));

import {
  AUDIT_CLI_VERSION,
  compareVersions,
  escapeRegExp,
  formatCliCommand,
  buildBenchArgs,
  buildFuzzArgs,
  marksInterruptedOf,
  MIN_CLI_VERSION,
  parseCliCapabilities,
  RUNS_CLI_VERSION,
  SCENARIOS_CLI_VERSION,
  scenariosSupportOf,
} from "./cli.js";

// Every other test reads the floor from cli.ts; this one pins its value, so
// raising it is a deliberate edit here too.
describe("MIN_CLI_VERSION", () => {
  it("is v1.45.0", () => {
    expect(MIN_CLI_VERSION).toBe("v1.45.0");
  });

  it("recommends a supported CLI in every upgrade prompt", () => {
    expect(AUDIT_CLI_VERSION).toBe(MIN_CLI_VERSION);
    expect(RUNS_CLI_VERSION).toBe(MIN_CLI_VERSION);
    expect(SCENARIOS_CLI_VERSION).toBe(MIN_CLI_VERSION);
  });
});

describe("compareVersions", () => {
  it("returns 0 for equal versions", () => {
    expect(compareVersions("v1.2.3", "v1.2.3")).toBe(0);
  });

  it("returns positive when first is greater (major)", () => {
    expect(compareVersions("v2.0.0", "v1.9.9")).toBeGreaterThan(0);
  });

  it("returns negative when first is less (minor)", () => {
    expect(compareVersions("v1.2.0", "v1.3.0")).toBeLessThan(0);
  });

  it("returns positive when first has higher patch", () => {
    expect(compareVersions("v1.0.2", "v1.0.1")).toBeGreaterThan(0);
  });

  it("orders a pseudo-version after the release it is built on and before the next", () => {
    const pseudo = "v1.37.1-0.20261109181715-4bfe7da744f4";
    expect(compareVersions(pseudo, "v1.37.0")).toBeGreaterThan(0);
    expect(compareVersions(pseudo, "v1.37.1")).toBeLessThan(0);
    expect(compareVersions(pseudo, "v1.38.0")).toBeLessThan(0);
    expect(
      compareVersions("v1.38.1-0.20261201000000-abcdef012345", "v1.38.0"),
    ).toBeGreaterThan(0);
  });

  it("orders a pre-release before its release", () => {
    expect(compareVersions("v1.38.0-rc.1", "v1.38.0")).toBeLessThan(0);
    expect(compareVersions("v1.38.0", "v1.38.0-rc.1")).toBeGreaterThan(0);
    expect(compareVersions("v1.38.0-rc.2", "v1.38.0-rc.10")).toBeLessThan(0);
    expect(
      compareVersions(
        "v1.38.0-rc.1",
        "v1.38.0-rc.1.0.20261201000000-abcdef012345",
      ),
    ).toBeLessThan(0);
    expect(compareVersions("v1.38.0-1", "v1.38.0-rc")).toBeLessThan(0);
  });

  it("ignores build metadata", () => {
    expect(compareVersions("v1.38.0+incompatible", "v1.38.0")).toBe(0);
  });

  it("handles missing patch component", () => {
    expect(compareVersions("v1.0", "v1.0.0")).toBe(0);
    expect(compareVersions("v1.0", "v1.0.1")).toBeLessThan(0);
  });

  it("strips v prefix correctly", () => {
    expect(compareVersions("1.2.3", "v1.2.3")).toBe(0);
  });
});

describe("escapeRegExp", () => {
  it("escapes special regex characters", () => {
    expect(escapeRegExp("a.b*c")).toBe("a\\.b\\*c");
  });

  it("escapes brackets and parens", () => {
    expect(escapeRegExp("foo[0](bar)")).toBe("foo\\[0\\]\\(bar\\)");
  });

  it("escapes module paths", () => {
    expect(escapeRegExp("github.com/foo/bar")).toBe("github\\.com/foo/bar");
  });
});

describe("buildFuzzArgs", () => {
  it("selects the generated wrapper via --target with a --for budget and no --timeout, which fuzz refuses", () => {
    expect(
      buildFuzzArgs("example.com/pkg", "FooTestSuite", "FuzzParse", "5m"),
    ).toEqual([
      "fuzz",
      "example.com/pkg",
      "--target=FuzzFooTestSuite_FuzzParse",
      "--for=5m",
    ]);
  });

  it("passes --for=0 for an until-stopped session, opting out of the CLI's default budget", () => {
    expect(
      buildFuzzArgs("example.com/pkg", "FooTestSuite", "FuzzParse"),
    ).toEqual([
      "fuzz",
      "example.com/pkg",
      "--target=FuzzFooTestSuite_FuzzParse",
      "--for=0",
    ]);
  });
});

describe("buildBenchArgs", () => {
  it("scopes to the suite via -bench=, matching the generated wrapper name", () => {
    expect(buildBenchArgs("example.com/pkg", "FooTestSuite")).toEqual([
      "bench",
      "example.com/pkg",
      "-bench=^BenchmarkFooTestSuite$",
    ]);
  });

  it("scopes to a single method via go test's sub-benchmark slash pattern", () => {
    expect(
      buildBenchArgs("example.com/pkg", "FooTestSuite", "BenchmarkParse"),
    ).toEqual([
      "bench",
      "example.com/pkg",
      "-bench=^BenchmarkFooTestSuite$/^BenchmarkParse$",
    ]);
  });

  it("does not pass -run, since it matches the same wrapper name and AND-composes with -bench", () => {
    const args = buildBenchArgs(
      "example.com/pkg",
      "FooTestSuite",
      "BenchmarkParse",
    );
    expect(args).not.toContain("-run");
  });
});

describe("formatCliCommand", () => {
  it("joins bin and args", () => {
    expect(formatCliCommand({ bin: "gotest", args: ["run", "./..."] })).toBe(
      "gotest run ./...",
    );
  });

  it("handles empty args", () => {
    expect(formatCliCommand({ bin: "gotest", args: [] })).toBe("gotest ");
  });
});

describe("parseCliCapabilities", () => {
  it("reads what version --json says the CLI has", () => {
    const caps = parseCliCapabilities(
      JSON.stringify({
        version: "v1.41.1-0.20261125120000-abcdef123456",
        goVersion: "go1.27.4",
        platform: "linux/amd64",
        commands: ["audit", "spec"],
        schemas: { audit: 1, other: "x" },
      }) + "\n",
    );
    expect(caps).toEqual({
      json: true,
      version: "v1.41.1-0.20261125120000-abcdef123456",
      commands: ["audit", "spec"],
      schemas: { audit: 1 },
    });
  });

  it("reads a CLI that predates --json by its version line", () => {
    expect(
      parseCliCapabilities("gotest v1.41.0 go1.26.0 linux/amd64\n"),
    ).toEqual({ json: false, version: "v1.41.0", commands: [], schemas: {} });
    expect(parseCliCapabilities("")).toBeUndefined();
    expect(parseCliCapabilities("{broken")).toBeUndefined();
  });

  it("says a CLI marks interrupted packages from schema 1 of events", () => {
    expect(
      marksInterruptedOf(
        parseCliCapabilities(
          '{"version":"v1.42.0","commands":[],"schemas":{"audit":1,"events":1}}',
        ),
      ),
    ).toBe(true);
    expect(
      marksInterruptedOf(
        parseCliCapabilities(
          '{"version":"v1.42.0","commands":[],"schemas":{"audit":1}}',
        ),
      ),
    ).toBe(false);
    expect(
      marksInterruptedOf(
        parseCliCapabilities("gotest v1.41.0 go1.26.0 linux/amd64\n"),
      ),
    ).toBe(false);
    expect(marksInterruptedOf(undefined)).toBe(false);
  });
});

describe("scenariosSupportOf", () => {
  const caps = (commands: string[], schemas: Record<string, number>) =>
    parseCliCapabilities(
      JSON.stringify({ version: "v1.43.0", commands, schemas }),
    );

  it("says ok for a CLI that writes schema 2 of the scenarios document", () => {
    expect(scenariosSupportOf(caps(["scenarios"], { scenarios: 2 }))).toBe(
      "ok",
    );
  });

  it("says older for a scenarios command below schema 2, or of no schema", () => {
    expect(scenariosSupportOf(caps(["scenarios"], { scenarios: 1 }))).toBe(
      "older",
    );
    expect(scenariosSupportOf(caps(["scenarios"], {}))).toBe("older");
  });

  it("says newer for a schema past 2", () => {
    expect(scenariosSupportOf(caps(["scenarios"], { scenarios: 3 }))).toBe(
      "newer",
    );
  });

  it("says none without the scenarios command", () => {
    expect(scenariosSupportOf(caps(["audit"], { scenarios: 2 }))).toBe("none");
    expect(
      scenariosSupportOf(
        parseCliCapabilities("gotest v1.41.0 go1.26.0 linux/amd64\n"),
      ),
    ).toBe("none");
    expect(scenariosSupportOf(undefined)).toBe("none");
  });
});
