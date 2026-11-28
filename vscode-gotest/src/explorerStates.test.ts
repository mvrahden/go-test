// What the Test Explorer shows and the result store keeps when a run is cut
// off, and for containers no event of their own reaches. The tree, the
// controller, the store and the applier are the real ones; VS Code's run is
// the run double, which keeps states as the Test Explorer does.

import { describe, it, expect, vi } from "vitest";
import { readFileSync } from "node:fs";
import * as path from "node:path";

const runs = vi.hoisted(() => [] as FakeTestRun[]);

vi.mock("vscode", async () => {
  const { FakeTestRun } = await import("../test/integration/vscodeTestApi.js");
  const collection = () => {
    const map = new Map<string, any>();
    return {
      get: (id: string) => map.get(id),
      add: (item: any) => map.set(item.id, item),
      delete: (id: string) => map.delete(id),
      forEach: (fn: (i: any) => void) => map.forEach(fn),
      get size() {
        return map.size;
      },
    };
  };
  return {
    workspace: {
      workspaceFolders: [],
      getWorkspaceFolder: () => ({ name: "ws" }),
      getConfiguration: () => ({ get: () => undefined }),
    },
    Uri: { file: (p: string) => ({ fsPath: p }) },
    window: {},
    tests: {
      createTestController: () => ({
        items: collection(),
        createTestItem: (id: string, label: string, uri?: unknown) => {
          const children = collection();
          const item: any = { id, label, uri, tags: [] };
          // VS Code sets parent when an item is added under another.
          item.children = {
            ...children,
            add: (child: any) => {
              child.parent = item;
              children.add(child);
            },
          };
          return item;
        },
        createRunProfile: () => ({}),
        createTestRun: () => {
          const run = new FakeTestRun();
          runs.push(run);
          return run;
        },
        dispose() {},
      }),
    },
    TestRunRequest: class {},
    TestMessage: class {
      constructor(public message: string) {}
    },
    Location: class {},
    TestRunProfileKind: { Run: 1, Debug: 2, Coverage: 3 },
    TestTag: class {
      constructor(public id: string) {}
    },
    Range: class {},
    Position: class {},
    EventEmitter: class {
      event = () => ({ dispose() {} });
      fire() {}
      dispose() {}
    },
  };
});

import { GoTestController } from "./testController.js";
import { DiscoveryCache } from "./discovery.js";
import { TestResultStore } from "./testResultStore.js";
import {
  StreamApplier,
  enqueueDescendants,
  restoreStoredResults,
  startAncestors,
} from "./runnerUtils.js";
import type { TestEvent } from "./outputParser.js";
import type { DiscoverPackage } from "./types.js";
import type { FakeTestRun } from "../test/integration/vscodeTestApi.js";

const MOD = "github.com/mvrahden/go-test";
const LIFECYCLE = `${MOD}/tests/conformance/lifecycle`;
const UNIDIFF = `${MOD}/internal/unidiff`;
const ABOUT = `${MOD}/internal/about`;
const MIGRATE = `${MOD}/tests/conformance/migrate`;

// A real run a reload cut off, trimmed to package events, suites, methods
// and the run's own events.
const sample = readFileSync(
  path.join(__dirname, "..", "testdata", "interrupted", "run.jsonl"),
  "utf-8",
)
  .split("\n")
  .filter(Boolean)
  .map((l) => JSON.parse(l) as TestEvent);

// A run of testdata/stopkeeps stopped after one package died: `died` failed
// by itself before the stop, `waits` ended pass and `sleeps` fail, both marked.
const KEEP = "gotest.stopkeeps";
const DIED = `${KEEP}/died`;
const WAITS = `${KEEP}/waits`;
const SLEEPS = `${KEEP}/sleeps`;
const stopStream = readFileSync(
  path.join(
    __dirname,
    "..",
    "testdata",
    "interrupted",
    "stop-after-exit.jsonl",
  ),
  "utf-8",
)
  .split("\n")
  .filter(Boolean)
  .map((l) => JSON.parse(l) as TestEvent);
// The index after the verdict of the package that died.
const afterDied =
  stopStream.findIndex(
    (e) => e.Package === DIED && e.Action === "fail" && !e.Test,
  ) + 1;

const isInterruptMarker = (e: TestEvent) =>
  e.RunLevel === true && e.Package === "interrupted";

function suite(name: string, extra: object = {}) {
  return {
    name,
    parallel: false,
    focused: false,
    excluded: false,
    guarded: false,
    file: "x_test.go",
    line: 1,
    col: 1,
    lifecycle: [],
    fixtures: [],
    methods: [],
    ...extra,
  };
}

function pkg(importPath: string, suites: object[]): DiscoverPackage {
  return {
    importPath,
    dir: `/ws/${importPath.slice(MOD.length + 1)}`,
    modulePath: MOD,
    suites,
  } as unknown as DiscoverPackage;
}

// The three packages of the stopped run, each suite with its methods.
function stopPackages(): DiscoverPackage[] {
  const method = (name: string) => ({
    name,
    focused: false,
    excluded: false,
    parallel: false,
    file: "x_test.go",
    line: 2,
    col: 1,
  });
  const one = (ip: string, suiteName: string, methods: string[]) => ({
    ...pkg(ip, [suite(suiteName, { methods: methods.map(method) })]),
    modulePath: KEEP,
    dir: `/ws/${ip.slice(KEEP.length + 1)}`,
  });
  return [
    one(DIED, "DiedTestSuite", ["TestAFine", "TestBQuits"]),
    one(WAITS, "WaitsTestSuite", ["TestAQuick", "TestBWaits", "TestCAfter"]),
    one(SLEEPS, "SleepsTestSuite", ["TestAQuick", "TestBSleeps"]),
  ];
}

// The sample's packages, with a suite per top-level test it ran.
function samplePackages(): DiscoverPackage[] {
  const suites = new Map<string, Set<string>>();
  for (const e of sample) {
    if (!e.Test || e.Test.includes("/")) continue;
    const names = suites.get(e.Package) ?? new Set();
    names.add(e.Test.replace(/^Test/, ""));
    suites.set(e.Package, names);
  }
  // Siblings the run does not touch, so both packages sit in folders.
  return [LIFECYCLE, UNIDIFF, ABOUT, MIGRATE].map((ip) =>
    pkg(
      ip,
      [...(suites.get(ip) ?? ["OtherTestSuite"])].map((n) => suite(n)),
    ),
  );
}

function setup(
  packages: DiscoverPackage[],
  store = new TestResultStore(undefined),
) {
  const cache = new DiscoveryCache();
  cache.update(packages, true, "/ws");
  const noop = async () => {};
  const controller = new GoTestController(
    cache,
    store,
    {} as never,
    noop,
    noop,
    noop,
    noop,
  );
  controller.rebuild();
  return { controller, store, cache };
}

// A full run's start: every package cleared, started, its tree enqueued.
function startRun(controller: GoTestController, importPaths: string[]) {
  const run = controller.createTestRun({} as never, "run");
  const shown = runs[runs.length - 1].verdicts;
  const items = importPaths.map((ip) => controller.findItem(ip)!);
  for (const item of items) {
    controller.clearResults(item);
    run.started(item);
    enqueueDescendants(run, item);
  }
  startAncestors(run, items);
  return { run, shown };
}

function applier(
  controller: GoTestController,
  run: ReturnType<GoTestController["createTestRun"]>,
  cache: DiscoveryCache,
  stopped = () => false,
  marks = false,
) {
  return new StreamApplier(
    controller,
    run,
    (ip) => cache.getPackage(ip)?.dir,
    "/ws",
    undefined,
    undefined,
    stopped,
    marks,
  );
}

function folderIds(controller: GoTestController): string[] {
  const ids: string[] = [];
  const walk = (c: any) =>
    c.forEach((i: any) => {
      if (/^(dir|module|wsFolder):/.test(i.id)) ids.push(i.id);
      walk(i.children);
    });
  walk(controller.testController.items);
  return ids;
}

// play applies the recorded stream under a CLI that marks; the stop is
// asked once stopAt events were applied.
function play(stopAt: number) {
  const { controller, store, cache } = setup(stopPackages());
  const { run, shown } = startRun(controller, [DIED, WAITS, SLEEPS]);
  let applied = 0;
  const a = applier(controller, run, cache, () => applied >= stopAt, true);
  for (const event of stopStream) {
    a.apply([event]);
    applied++;
  }
  const fake = runs[runs.length - 1];
  const painted = (id: string) =>
    fake.painted(controller.findItem(id) as never);
  return { controller, store, shown, a, painted };
}

describe("a stop after a package died", () => {
  function expectDiedKept({ store, shown, painted }: ReturnType<typeof play>) {
    expect(shown.get(DIED)).toBe("failed");
    expect(store.get(DIED)?.status).toBe("fail");
    expect(shown.get(`${DIED}/DiedTestSuite`)).toBe("failed");
    expect(store.get(`${DIED}/DiedTestSuite`)?.status).toBe("fail");
    expect(shown.get(`${DIED}/DiedTestSuite/TestBQuits`)).toBe("errored");
    expect(store.get(`${DIED}/DiedTestSuite/TestBQuits`)?.status).toBe(
      "errored",
    );
    expect(shown.get(`${DIED}/DiedTestSuite/TestAFine`)).toBe("passed");
    expect(store.get(`${DIED}/DiedTestSuite/TestAFine`)?.status).toBe("pass");
    expect(painted(DIED)).toBe("errored");
  }

  function expectMarkedTakenBack({
    store,
    shown,
    painted,
  }: ReturnType<typeof play>) {
    expect(shown.get(WAITS)).toBe("skipped");
    expect(store.get(WAITS)).toBeUndefined();
    expect(shown.get(`${WAITS}/WaitsTestSuite`)).toBe("passed");
    expect(store.get(`${WAITS}/WaitsTestSuite`)?.status).toBe("pass");
    expect(shown.get(`${WAITS}/WaitsTestSuite/TestCAfter`)).toBe("skipped");
    expect(store.get(`${WAITS}/WaitsTestSuite/TestCAfter`)?.status).toBe(
      "skip",
    );
    expect(shown.get(SLEEPS)).toBe("skipped");
    expect(store.get(SLEEPS)).toBeUndefined();
    expect(shown.get(`${SLEEPS}/SleepsTestSuite`)).toBe("skipped");
    expect(store.get(`${SLEEPS}/SleepsTestSuite`)).toBeUndefined();
    expect(shown.get(`${SLEEPS}/SleepsTestSuite/TestBSleeps`)).toBe("skipped");
    expect(store.get(`${SLEEPS}/SleepsTestSuite/TestBSleeps`)).toBeUndefined();
    expect(shown.get(`${SLEEPS}/SleepsTestSuite/TestAQuick`)).toBe("passed");
    expect(store.get(`${SLEEPS}/SleepsTestSuite/TestAQuick`)?.status).toBe(
      "pass",
    );
    // The Test Explorer derives a parent from its children: a finished test's pass shows on its package.
    expect(painted(WAITS)).toBe("passed");
    expect(painted(SLEEPS)).toBe("passed");
  }

  it("keeps the package that died failed and stored, and its cut-short test errored", () => {
    const played = play(afterDied);
    expectDiedKept(played);
    for (const id of folderIds(played.controller)) {
      expect(played.shown.get(id), id).toBe("failed");
    }
    expect(played.a.failed).toBe(true);
    expect(played.a.interrupted).toBe(true);
    expect(played.a.reported.has(DIED)).toBe(true);
    expect(played.a.reported.has(WAITS)).toBe(false);
    expect(played.a.reported.has(SLEEPS)).toBe(false);
  });

  it("takes back the packages the CLI marked, whatever their verdict said", () => {
    expectMarkedTakenBack(play(afterDied));
  });

  it("reads the same when nobody asked for the stop", () => {
    const played = play(Infinity);
    expectDiedKept(played);
    expectMarkedTakenBack(played);
  });

  it("keeps an unmarked package fail that comes after the stop, under a CLI that marks", () => {
    const { controller, store, cache } = setup(stopPackages());
    const { run, shown } = startRun(controller, [DIED]);
    const a = applier(controller, run, cache, () => true, true);
    a.apply([
      { Time: "", Action: "start", Package: DIED },
      { Time: "", Action: "fail", Package: DIED },
    ]);

    expect(shown.get(DIED)).toBe("failed");
    expect(store.get(DIED)?.status).toBe("fail");
    expect(a.reported.has(DIED)).toBe(true);
  });
});

describe("a stream of a CLI without the mark", () => {
  function expectNoFailure(
    controller: GoTestController,
    store: TestResultStore,
    shown: Map<string, string>,
  ) {
    const folders = folderIds(controller);
    expect(folders.length).toBeGreaterThan(0);
    for (const id of [LIFECYCLE, UNIDIFF, ...folders]) {
      expect(shown.get(id), id).not.toBe("failed");
    }
    const kept: string[] = [];
    store.forEach((r, id) => {
      if (r.status === "fail" || r.status === "errored") kept.push(id);
      if (/^(dir|module|wsFolder):/.test(id)) kept.push(id);
    });
    expect(kept).toEqual([]);
    expect(store.get(LIFECYCLE)).toBeUndefined();
    expect(store.get(UNIDIFF)).toBeUndefined();
  }

  it("keeps a fail from before the stop and takes back one after it", () => {
    const { controller, store, cache } = setup(stopPackages());
    const { run, shown } = startRun(controller, [DIED, WAITS, SLEEPS]);
    let applied = 0;
    const a = applier(controller, run, cache, () => applied >= afterDied);
    for (const event of stopStream) {
      const unmarked = { ...event };
      delete unmarked.Interrupted;
      a.apply([unmarked]);
      applied++;
    }

    expect(shown.get(DIED)).toBe("failed");
    expect(store.get(DIED)?.status).toBe("fail");
    expect(shown.get(SLEEPS)).toBe("skipped");
    expect(store.get(SLEEPS)).toBeUndefined();
    expect(shown.get(WAITS)).toBe("passed");
    expect(store.get(WAITS)?.status).toBe("pass");
  });

  it("keeps the package fails an interrupt nobody asked for left", () => {
    const { controller, store, cache } = setup(samplePackages());
    const { run, shown } = startRun(controller, [LIFECYCLE, UNIDIFF]);
    const a = applier(controller, run, cache);
    const marker = sample.findIndex(isInterruptMarker);
    a.apply(sample.slice(0, marker));
    a.apply(sample.slice(marker));

    expect(shown.get(UNIDIFF)).toBe("failed");
    expect(store.get(UNIDIFF)?.status).toBe("fail");
    expect(shown.get(LIFECYCLE)).toBe("failed");
    expect(store.get(LIFECYCLE)?.status).toBe("fail");
    expect(a.interrupted).toBe(true);
    expect(a.failed).toBe(true);
    expect(store.get(`${LIFECYCLE}/EachRowsTestSuite`)?.status).toBe("pass");
  });

  it("records none of them once a stop was asked, before any marker", () => {
    const { controller, store, cache } = setup(samplePackages());
    const { run, shown } = startRun(controller, [LIFECYCLE, UNIDIFF]);
    const a = applier(controller, run, cache, () => true);
    a.apply(sample.filter((e) => !e.RunLevel));

    expectNoFailure(controller, store, shown);
    expect(a.reported.has(UNIDIFF)).toBe(false);
  });

  it("keeps a package a test of failed, and its folders' failure", () => {
    const { controller, store, cache } = setup(samplePackages());
    const { run, shown } = startRun(controller, [LIFECYCLE, UNIDIFF]);
    const a = applier(controller, run, cache);
    const marker = sample.findIndex(isInterruptMarker);
    const failing: TestEvent = {
      Time: "",
      Action: "fail",
      Package: UNIDIFF,
      Test: "TestUnidiffTestSuite",
      Gotest: { Subtest: "TestUnidiffTestSuite" },
    };
    const unidiffFail = sample.findIndex(
      (e) => e.Package === UNIDIFF && e.Action === "fail" && !e.Test,
    );
    a.apply([
      ...sample.slice(0, unidiffFail),
      failing,
      ...sample.slice(unidiffFail, marker),
    ]);
    a.apply(sample.slice(marker));

    expect(store.get(UNIDIFF)?.status).toBe("fail");
    expect(shown.get(UNIDIFF)).toBe("failed");
    expect(shown.get(`dir:internal`)).toBe("failed");
    expect(store.get(LIFECYCLE)?.status).toBe("fail");
    expect(a.failed).toBe(true);
  });
});

describe("a reload after a stop", () => {
  it("shows the package that died failed again, and paints no package the stop took back", () => {
    const { store } = play(afterDied);
    const again = setup(stopPackages(), store);
    restoreStoredResults(again.controller, store);
    const run = runs[runs.length - 1];
    const shown = run.verdicts;

    expect(shown.get(DIED)).toBe("failed");
    expect(shown.get(`${DIED}/DiedTestSuite`)).toBe("failed");
    expect(shown.get(`${DIED}/DiedTestSuite/TestBQuits`)).toBe("errored");
    expect(run.painted(again.controller.findItem(DIED) as never)).toBe(
      "errored",
    );
    expect(shown.get(WAITS)).toBeUndefined();
    expect(shown.get(SLEEPS)).toBeUndefined();
    expect(shown.get(`${SLEEPS}/SleepsTestSuite`)).toBeUndefined();
    expect(shown.get(`${SLEEPS}/SleepsTestSuite/TestAQuick`)).toBe("passed");
    for (const id of folderIds(again.controller)) {
      expect(shown.get(id), id).toBe("failed");
    }
    expect(store.get(DIED)?.status).toBe("fail");
  });
});

describe("restoring a store", () => {
  it("keeps every stored package verdict and drops a folder's own", () => {
    const store = new TestResultStore(undefined);
    store.record(UNIDIFF, "fail", 0);
    store.record("dir:internal", "fail");
    store.record("dir:tests/conformance", "fail");
    store.record(LIFECYCLE, "fail", 0);
    store.record(`${LIFECYCLE}/EachRowsTestSuite`, "fail", 10);
    store.record(ABOUT, "fail", 0);
    const packages = samplePackages().map((p) =>
      p.importPath === ABOUT ? { ...p, broken: true } : p,
    );
    const { controller } = setup(packages, store);

    restoreStoredResults(controller, store);
    const shown = runs[runs.length - 1].verdicts;

    // A package fail that took no time over no failed test is kept.
    expect(store.get(UNIDIFF)?.status).toBe("fail");
    expect(shown.get(UNIDIFF)).toBe("failed");
    expect(store.get("dir:internal")).toBeUndefined();
    expect(store.get("dir:tests/conformance")).toBeUndefined();
    expect(store.get(LIFECYCLE)?.status).toBe("fail");
    expect(shown.get(LIFECYCLE)).toBe("failed");
    expect(store.get(ABOUT)?.status).toBe("fail");
    expect(shown.get("dir:tests/conformance")).toBe("failed");
    expect(shown.get("dir:internal")).toBe("failed");
  });

  it("derives no package from its tests when the store holds no verdict for it", () => {
    const store = new TestResultStore(undefined);
    store.record(`${LIFECYCLE}/EachRowsTestSuite`, "pass", 10);
    const { controller } = setup(samplePackages(), store);

    restoreStoredResults(controller, store);
    const shown = runs[runs.length - 1].verdicts;

    expect(shown.get(`${LIFECYCLE}/EachRowsTestSuite`)).toBe("passed");
    expect(shown.get(LIFECYCLE)).toBeUndefined();
    expect(shown.get("dir:tests/conformance")).toBeUndefined();
  });
});

describe("a package's verdict", () => {
  it("resolves a suite that holds only fuzz targets once they passed", () => {
    const fuzzer = {
      name: "FuzzName",
      focused: false,
      excluded: false,
      parallel: false,
      file: "x_test.go",
      line: 2,
      col: 1,
    };
    const p = pkg(`${MOD}/pkg/gotest`, [
      suite("FNameTestSuite", { fuzzers: [fuzzer] }),
      suite("PlainTestSuite", {
        methods: [{ ...fuzzer, name: "TestNeverRan" }],
      }),
    ]);
    const { controller, cache } = setup([p]);
    const { run, shown } = startRun(controller, [p.importPath]);
    const a = applier(controller, run, cache);
    const at = (Action: TestEvent["Action"], Test?: string): TestEvent => ({
      Time: "",
      Action,
      Package: p.importPath,
      Test,
      Gotest: Test ? { Subtest: Test } : undefined,
    });
    a.apply([
      at("start"),
      at("run", "FuzzFNameTestSuite_FuzzName"),
      at("pass", "FuzzFNameTestSuite_FuzzName"),
    ]);
    const suiteId = `${p.importPath}/FNameTestSuite`;
    expect(shown.get(`${suiteId}/FuzzName`)).toBe("passed");
    expect(shown.get(suiteId)).toBe("enqueued");

    a.apply([at("pass")]);
    expect(shown.get(suiteId)).toBe("passed");
    expect(shown.get(`${p.importPath}/PlainTestSuite/TestNeverRan`)).toBe(
      "skipped",
    );
    expect(shown.get(`${p.importPath}/PlainTestSuite`)).toBe("skipped");
  });
});

describe("a narrowed run's folders", () => {
  const GOTEST = `${MOD}/pkg/gotest`;
  const LINT_A = `${MOD}/pkg/lint/a`;
  const LINT_B = `${MOD}/pkg/lint/b`;
  const at = (
    Package: string,
    Action: TestEvent["Action"],
    Test?: string,
  ): TestEvent => ({
    Time: "",
    Action,
    Package,
    Test,
    Gotest: Test ? { Subtest: Test } : undefined,
  });

  function narrowed(listed: string[]) {
    const store = new TestResultStore(undefined);
    // What earlier runs left: verdicts below, and a folder's own stale fail.
    store.record(LINT_A, "pass", 5);
    store.record(LINT_B, "pass", 5);
    store.record("dir:lint", "fail");
    store.record("dir:pkg", "fail");
    const { controller, cache } = setup(
      [GOTEST, LINT_A, LINT_B].map((ip) => pkg(ip, [suite("STestSuite")])),
      store,
    );
    expect(controller.findItem("dir:lint")).toBeDefined();
    const { run, shown } = startRun(controller, listed);
    return { a: applier(controller, run, cache), shown };
  }

  it("derive from what their children show, not from a stored result of their own", () => {
    const { a, shown } = narrowed([GOTEST]);
    a.apply([
      at(GOTEST, "run", "TestSTestSuite"),
      at(GOTEST, "pass", "TestSTestSuite"),
      at(GOTEST, "pass"),
    ]);
    expect(shown.get("dir:pkg")).toBe("passed");
  });

  it("stay running while a listed package below them has not finished", () => {
    const { a, shown } = narrowed([GOTEST, LINT_A]);
    a.apply([at(GOTEST, "pass")]);
    expect(shown.get("dir:pkg")).toBe("started");
    expect(shown.get("dir:lint")).toBe("started");

    a.apply([at(LINT_A, "pass")]);
    expect(shown.get("dir:lint")).toBe("passed");
    expect(shown.get("dir:pkg")).toBe("passed");
  });
});
