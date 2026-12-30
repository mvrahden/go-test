// The host sets the webview's document once and from then on posts small,
// coalesced messages: a hidden panel gets nothing, a tab not on show only its
// badge, and a run in progress updates the Now tab from its events without
// rendering through the CLI until it ends.

import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import type { SpawnScript, FakeChild } from "../scriptedSpawn.test-support.js";

const { script, children, panels, editor, cli, config, runs } = vi.hoisted(
  () => ({
    script: { once: [], always: undefined, calls: [] } as SpawnScript,
    children: [] as FakeChild[],
    panels: [] as unknown[],
    editor: {
      showTextDocument: vi.fn(async (..._a: unknown[]) => undefined),
      openExternal: vi.fn(async (..._a: unknown[]) => true),
    },
    cli: {
      pinnedBelow: vi.fn(
        async (..._a: unknown[]): Promise<unknown> => undefined,
      ),
      offerCliUpgrade: vi.fn((..._a: unknown[]) => false),
    },
    // Settings by "section.key"; unset reads as undefined.
    config: {} as Record<string, unknown>,
    // Whether a folder holds run records, for the freshness check.
    runs: { recorded: false },
  }),
);

vi.mock("vscode", () => ({
  workspace: {
    workspaceFolders: [{ uri: { fsPath: "/ws" } }],
    getConfiguration: (section?: string) => ({
      get: (key: string) => config[section ? `${section}.${key}` : key],
    }),
  },
  Uri: {
    file: (p: string) => ({ fsPath: p }),
    parse: (u: string) => ({ url: u }),
    joinPath: () => ({}),
  },
  Range: class {
    constructor(...a: number[]) {
      Object.assign(this, { a });
    }
  },
  ViewColumn: { One: 1, Beside: 2 },
  window: {
    createWebviewPanel: () => panels.shift(),
    visibleTextEditors: [],
    showTextDocument: editor.showTextDocument,
  },
  commands: { executeCommand: vi.fn() },
  env: { clipboard: { writeText: vi.fn() }, openExternal: editor.openExternal },
}));

vi.mock("../cli.js", () => ({
  buildCliCommand: vi.fn(async (args?: string[]) => ({
    bin: "gotest",
    args: args ?? ["spec"],
  })),
  hasRuns: async () => runs.recorded,
  offerCliUpgrade: cli.offerCliUpgrade,
  pinnedBelow: cli.pinnedBelow,
  cliPackagePath: () => "github.com/mvrahden/go-test/cmd/gotest",
  SCENARIOS_CLI_VERSION: "v1.43.0",
  stripGoRunExitEcho: (s: string) => s,
}));

vi.mock("../gomod.js", () => ({ readModulePath: async () => undefined }));

vi.mock("node:child_process", async () => {
  const { createScriptedSpawn } =
    await import("../scriptedSpawn.test-support.js");
  const spawn = createScriptedSpawn(script);
  return {
    spawn: (bin: string, args: string[], opts?: Record<string, unknown>) => {
      const child = spawn(bin, args, opts);
      children.push(child);
      return child;
    },
    // git, for the branch: no checkout here.
    execFile: (_b: string, _a: string[], _o: unknown, cb: (e: Error) => void) =>
      cb(new Error("no git")),
  };
});

import { readFileSync } from "node:fs";
import * as path from "node:path";
import { PanelHost, sessionLabel } from "./host.js";
import { COALESCE_MS } from "./poster.js";
import { parseScenariosDocument } from "../scenariosModel.js";
import type { ScenariosState } from "../scenariosScope.js";
import { NO_SPECS_TITLE } from "../scenariosView.js";
import { LiveRuns } from "../liveProgress.js";
import { Sessions } from "../sessions.js";
import {
  MESSAGE_BUDGET,
  type HostMessage,
  type NowModel,
  type PackageRow,
  type TreeEntry,
} from "./protocol.js";

const channel = {
  info: vi.fn(),
  warn: vi.fn(),
  error: vi.fn(),
  debug: vi.fn(),
} as never;

const specDoc = (pkg: string, failed = 0, out = "    s_test.go:3: boom\n") =>
  JSON.stringify({
    packages: [
      {
        path: pkg,
        status: failed ? "fail" : "pass",
        duration: 1,
        stats: {
          suites: 1,
          behaviors: 2,
          tests: 0,
          passed: 2 - failed,
          failed,
          skipped: 0,
        },
        nodes: [
          {
            name: "TestSTestSuite",
            display: "S",
            kind: "suite",
            status: failed ? "fail" : "pass",
            duration: 1,
            focused: false,
            excluded: false,
            external: false,
            output: [],
            children: [
              {
                name: "a",
                display: "a",
                kind: "block",
                status: failed ? "fail" : "pass",
                duration: 0,
                focused: false,
                excluded: false,
                external: false,
                output: [out],
                children: [],
              },
              {
                name: "b",
                display: "b",
                kind: "block",
                status: "pass",
                duration: 0,
                focused: false,
                excluded: false,
                external: false,
                output: [],
                children: [],
              },
            ],
          },
        ],
      },
    ],
    stats: {
      suites: 1,
      behaviors: 2,
      tests: 0,
      passed: 2 - failed,
      failed,
      skipped: 0,
    },
  });

const line = (e: object) =>
  JSON.stringify({ Package: "m/a", Time: "2026-11-25T10:00:00Z", ...e });

interface FakePanel {
  visible: boolean;
  htmlSets: number;
  webview: {
    html: string;
    cspSource: string;
    postMessage: ReturnType<typeof vi.fn>;
    onDidReceiveMessage: (fn: (m: unknown) => void) => void;
    asWebviewUri: (u: unknown) => unknown;
  };
  send?: (m: unknown) => void;
  seen?: (e: { webviewPanel: { visible: boolean } }) => void;
  onDidChangeViewState: (
    fn: (e: { webviewPanel: { visible: boolean } }) => void,
  ) => void;
  onDidDispose: () => void;
  reveal: () => void;
  dispose: () => void;
  viewColumn: number;
}

function fakePanel(visible = true): FakePanel {
  let html = "";
  const p: FakePanel = {
    visible,
    htmlSets: 0,
    webview: {
      get html() {
        return html;
      },
      set html(v: string) {
        html = v;
        p.htmlSets++;
      },
      cspSource: "vscode-resource:",
      postMessage: vi.fn(async () => true),
      onDidReceiveMessage: (fn) => {
        p.send = fn;
      },
      asWebviewUri: (u) => u,
    },
    onDidChangeViewState: (fn) => {
      p.seen = fn;
    },
    onDidDispose: () => {},
    reveal: () => {},
    dispose: () => {},
    viewColumn: 2,
  };
  return p;
}

// firstRow is the first package row of a summary's tree.
const firstRow = (m: NowModel): PackageRow => {
  const walk = (list: TreeEntry[]): PackageRow[] =>
    list.flatMap((e) => (e.kind === "pkg" ? [e] : walk(e.children)));
  return walk(m.tree)[0];
};

const posts = (p: FakePanel): HostMessage[] =>
  p.webview.postMessage.mock.calls.map(([m]) => m as HostMessage);
const ofType = (p: FakePanel, t: HostMessage["type"]) =>
  posts(p).filter((m) => m.type === t);

async function setup(visible = true) {
  const live = new LiveRuns();
  const sessions = new Sessions();
  const fake = fakePanel(visible);
  panels.push(fake);
  const panel = new PanelHost(
    channel,
    undefined,
    undefined,
    undefined,
    undefined,
    live,
    sessions,
  );
  await panel.show();
  fake.send!({ type: "ready", tab: "now", open: [], search: "", filters: [] });
  return { panel, fake, live, sessions };
}

describe("the panel's host", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.useFakeTimers();
    children.length = 0;
    panels.length = 0;
    script.once = [];
    script.always = { stdout: [specDoc("m/a", 1)], code: 1 };
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("sets the webview's document once, across tab switches, refreshes and a run", async () => {
    const { panel, fake, live } = await setup();
    await panel.refresh({
      stream: line({ Action: "pass" }) + "\n",
      folder: "/ws",
      at: Date.now(),
    });
    for (const tab of ["change", "runs", "now", "runs", "now"])
      fake.send!({ type: "tab", tab });
    fake.send!({ type: "refresh" });
    const run = live.start("run: m/a");
    run.note(JSON.parse(line({ Action: "run", Test: "TestSTestSuite" })));
    await vi.advanceTimersByTimeAsync(2000);
    run.end();
    await panel.refresh({
      stream: line({ Action: "fail" }) + "\n",
      folder: "/ws",
      at: Date.now(),
    });
    await panel.show("runs");
    panel.clear();
    await vi.advanceTimersByTimeAsync(1000);
    expect(fake.htmlSets).toBe(1);
    expect(fake.webview.html).toContain("Content-Security-Policy");
    expect(ofType(fake, "now").length).toBeGreaterThan(0);
  });

  it("restores a panel with one document, on the tab and with the packages the webview kept", async () => {
    const fake = fakePanel();
    const panel = new PanelHost(
      channel,
      undefined,
      undefined,
      undefined,
      undefined,
      new LiveRuns(),
      new Sessions(),
    );
    await panel.restorePanel(fake as never, {
      tab: "runs",
      open: ["m/a"],
      search: "x",
    });
    expect(fake.htmlSets).toBe(1);
    expect(fake.webview.html).toContain('"tab":"runs"');
  });

  it("posts the Now summary at most once per interval while news keeps coming", async () => {
    const { fake, live } = await setup();
    await vi.advanceTimersByTimeAsync(COALESCE_MS);
    const before = ofType(fake, "now").length;
    const run = live.start("run: m/a");
    for (let i = 0; i < 100; i++) {
      run.note(
        JSON.parse(line({ Action: "run", Test: `TestSTestSuite/T${i}` })),
      );
      await vi.advanceTimersByTimeAsync(10);
    }
    await vi.advanceTimersByTimeAsync(COALESCE_MS);
    const sent = ofType(fake, "now").length - before;
    // 1s of events: at most one post per interval, and the last state lands.
    expect(sent).toBeGreaterThanOrEqual(2);
    // A quarter-second interval: about four posts in a second.
    expect(sent).toBeLessThanOrEqual(5);
    const last = ofType(fake, "now").at(-1) as Extract<
      HostMessage,
      { type: "now" }
    >;
    expect(firstRow(last.model).counts).toContain("running");
    run.end();
  });

  it("posts nothing to a hidden panel, and catches up when it is seen", async () => {
    const { fake, live } = await setup(false);
    const run = live.start("run: m/a");
    run.note(JSON.parse(line({ Action: "run", Test: "TestSTestSuite" })));
    await vi.advanceTimersByTimeAsync(5 * COALESCE_MS);
    expect(fake.webview.postMessage).not.toHaveBeenCalled();
    fake.visible = true;
    fake.seen!({ webviewPanel: { visible: true } });
    await vi.advanceTimersByTimeAsync(COALESCE_MS);
    expect(ofType(fake, "now").length).toBe(1);
    run.end();
  });

  it("tells a tab not on show only its badge", async () => {
    const { fake, live } = await setup();
    fake.send!({ type: "tab", tab: "runs" });
    await vi.advanceTimersByTimeAsync(COALESCE_MS);
    fake.webview.postMessage.mockClear();
    const run = live.start("run: m/a");
    run.note(JSON.parse(line({ Action: "run", Test: "TestSTestSuite/a" })));
    run.note(JSON.parse(line({ Action: "fail", Test: "TestSTestSuite/a" })));
    await vi.advanceTimersByTimeAsync(5 * COALESCE_MS);
    expect(ofType(fake, "now")).toEqual([]);
    expect(ofType(fake, "badges").at(-1)).toEqual({
      type: "badges",
      now: 1,
      change: 0,
      scenarios: 0,
    });
    fake.send!({ type: "tab", tab: "now" });
    await vi.advanceTimersByTimeAsync(COALESCE_MS);
    expect(ofType(fake, "now").length).toBe(1);
    run.end();
  });

  it("shows a run's failure at once without the CLI, and renders through the CLI once when it ends", async () => {
    script.always = { stdout: [specDoc("m/a", 0)], code: 0 };
    const { panel, fake, live } = await setup();
    await panel.refresh({
      stream: line({ Action: "pass" }) + "\n",
      folder: "/ws",
      at: Date.now(),
    });
    const spawned = children.length;
    const run = live.start("run: m/a");
    for (const e of [
      { Action: "run", Test: "TestSTestSuite" },
      { Action: "run", Test: "TestSTestSuite/a" },
      {
        Action: "output",
        Test: "TestSTestSuite/a",
        Output: "    s_test.go:3: boom\n",
      },
      { Action: "fail", Test: "TestSTestSuite/a" },
    ])
      run.note(JSON.parse(line(e)));
    await vi.advanceTimersByTimeAsync(10_000);
    expect(children.length).toBe(spawned);
    const mid = ofType(fake, "now").at(-1) as Extract<
      HostMessage,
      { type: "now" }
    >;
    expect(mid.model.cards.map((c) => [c.name, c.live])).toEqual([["a", true]]);
    expect(mid.model.context.live?.[0]).toMatch(
      /^Running run: m\/a · 0:\d\d · 0 passed · 1 failed$/,
    );
    run.end();
    script.always = { stdout: [specDoc("m/a", 1)], code: 1 };
    await panel.refresh({
      stream: line({ Action: "fail" }) + "\n",
      folder: "/ws",
      at: Date.now(),
    });
    expect(children.length).toBe(spawned + 1);
    await vi.advanceTimersByTimeAsync(COALESCE_MS);
    const after = ofType(fake, "now").at(-1) as Extract<
      HostMessage,
      { type: "now" }
    >;
    expect(after.model.cards.map((c) => [c.name, c.live ?? false])).toEqual([
      ["a", false],
    ]);
    expect(after.model.context.live).toBeUndefined();
  });

  it("draws a failure whose line holds a carriage return", async () => {
    script.always = {
      stdout: [
        specDoc(
          "m/a",
          1,
          "    s_test.go:3: download 10%\rdownload 100% then failed\n",
        ),
      ],
      code: 1,
    };
    const { panel, fake } = await setup();
    await panel.refresh({
      stream: line({ Action: "fail" }) + "\n",
      folder: "/ws",
      at: Date.now(),
    });
    await vi.advanceTimersByTimeAsync(COALESCE_MS);
    const now = ofType(fake, "now").at(-1) as Extract<
      HostMessage,
      { type: "now" }
    >;
    expect(now.model.error).toBeUndefined();
    const card = now.model.cards.find((c) => c.kind === "failed");
    expect(card?.message?.map((l) => l.join(""))).toEqual([
      "download 10%",
      "download 100% then failed",
    ]);
  });

  it("shows the error on the Now tab when its model throws", async () => {
    const fake = fakePanel(true);
    panels.push(fake);
    const cache = {
      onDidUpdate: () => ({ dispose() {} }),
      getPackage: () => {
        throw new Error("boom");
      },
      getWorkspaceDir: () => undefined,
      packagesForWorkspace: () => [],
      packages: [],
    };
    const panel = new PanelHost(
      channel,
      cache as never,
      undefined,
      undefined,
      undefined,
      new LiveRuns(),
      new Sessions(),
    );
    await panel.show();
    fake.send!({
      type: "ready",
      tab: "now",
      open: [],
      search: "",
      filters: [],
    });
    await panel.refresh({
      stream: line({ Action: "fail" }) + "\n",
      folder: "/ws",
      at: Date.now(),
    });
    await vi.advanceTimersByTimeAsync(COALESCE_MS);

    expect(ofType(fake, "now").at(-1)).toEqual({
      type: "now",
      model: {
        rev: expect.any(Number),
        error: "Could not draw this tab: boom",
        context: {},
        chips: [],
        cards: [],
        total: "",
        groups: [],
        tree: [],
        filtering: false,
        failed: 0,
      },
    });
    const logged = vi
      .mocked((channel as { error: (m: string) => void }).error)
      .mock.calls.map((c) => String(c[0]));
    expect(
      logged.some((m) => m.includes("[panel] now:") && m.includes("boom")),
    ).toBe(true);
  });

  it("sends a package's rows only when they are asked for, and a row's output on request", async () => {
    const { panel, fake } = await setup();
    await panel.refresh({
      stream: line({ Action: "fail" }) + "\n",
      folder: "/ws",
      at: Date.now(),
    });
    expect(ofType(fake, "package")).toEqual([]);
    fake.send!({ type: "openPackage", pkg: "m/a" });
    const [pkgMsg] = ofType(fake, "package") as Extract<
      HostMessage,
      { type: "package" }
    >[];
    expect(pkgMsg.nodes[0].c!.map((n) => n.d)).toEqual(["a", "b"]);
    // A new render posts a new summary; the webview asks for rows again.
    const nows = ofType(fake, "now").length;
    fake.send!({ type: "refresh" });
    await vi.waitFor(() =>
      expect(ofType(fake, "now").length).toBeGreaterThan(nows),
    );
    expect(ofType(fake, "package")).toHaveLength(1);
    fake.send!({ type: "output", key: "k", pkg: "m/a", pos: "0.0" });
    expect(ofType(fake, "output").at(-1)).toMatchObject({
      type: "output",
      key: "k",
      lines: [["    s_test.go:3: boom"]],
    });
    for (const m of posts(fake))
      if (m.type !== "package")
        expect(JSON.stringify(m).length).toBeLessThan(MESSAGE_BUDGET);
  });

  it("narrows the summary and the opened rows to a search and the chips", async () => {
    const { panel, fake } = await setup();
    await panel.refresh({
      stream: line({ Action: "fail" }) + "\n",
      folder: "/ws",
      at: Date.now(),
    });
    fake.send!({ type: "openPackage", pkg: "m/a" });
    fake.send!({ type: "filters", filters: ["fail", "bogus"] });
    fake.send!({ type: "openPackage", pkg: "m/a" });
    const last = ofType(fake, "package").at(-1) as Extract<
      HostMessage,
      { type: "package" }
    >;
    expect(last.nodes[0].c!.map((n) => n.d)).toEqual(["a"]);
    await vi.advanceTimersByTimeAsync(COALESCE_MS);
    const now = ofType(fake, "now").at(-1) as Extract<
      HostMessage,
      { type: "now" }
    >;
    expect(firstRow(now.model).matches).toBe(1);
    // A search is answered with what it finds, the chips still narrowing.
    fake.send!({ type: "search", text: "B" });
    const found = ofType(fake, "found").at(-1) as Extract<
      HostMessage,
      { type: "found" }
    >;
    expect([found.query, found.total, found.results]).toEqual(["B", 0, []]);
    fake.send!({ type: "filters", filters: [] });
    fake.send!({ type: "search", text: "B" });
    const again = ofType(fake, "found").at(-1) as Extract<
      HostMessage,
      { type: "found" }
    >;
    expect(
      again.results.map((r) => [r.pkg, r.nodes[0].c!.map((n) => n.d)]),
    ).toEqual([["m/a", ["b"]]]);
    // Opened rows are not narrowed by a search: only the chips narrow them.
    fake.send!({ type: "openPackage", pkg: "m/a" });
    const rows = ofType(fake, "package").at(-1) as Extract<
      HostMessage,
      { type: "package" }
    >;
    expect(rows.nodes[0].c!.map((n) => n.d)).toEqual(["a", "b"]);
  });

  it("runs a row by its item and notes the ids above it; Rerun failed runs the narrowest failed rows", async () => {
    const { panel, fake } = await setup();
    const run = vi.fn(async () => {});
    panel.setActions({ run, debug: vi.fn(async () => {}) });
    await panel.refresh({
      stream: line({ Action: "fail" }) + "\n",
      folder: "/ws",
      at: Date.now(),
    });
    fake.send!({ type: "run", id: "m/a/STestSuite/a", pkg: "m/a", pos: "0.0" });
    expect(run).toHaveBeenLastCalledWith(["m/a/STestSuite/a"]);
    expect(panel.ancestorsOf("m/a/STestSuite/a")).toEqual([
      "m/a",
      "m/a/STestSuite",
    ]);
    fake.send!({ type: "rerunFailed" });
    expect(run).toHaveBeenLastCalledWith(["m/a/STestSuite/a"]);
  });

  it("reveals a Test Explorer item's row, or the nearest row the list holds", async () => {
    const { panel, fake } = await setup();
    await panel.refresh({
      stream: line({ Action: "fail" }) + "\n",
      folder: "/ws",
      at: Date.now(),
    });
    expect(await panel.reveal("m/a/STestSuite/b")).toBe(true);
    expect(ofType(fake, "reveal").at(-1)).toEqual({
      type: "reveal",
      pkg: "m/a",
      pos: "0.1",
    });
    // Past the rows it knows, the item shows as its nearest row.
    expect(await panel.reveal("m/a/STestSuite/b/deeper")).toBe(true);
    expect(ofType(fake, "reveal").at(-1)).toEqual({
      type: "reveal",
      pkg: "m/a",
      pos: "0.1",
    });
    expect(await panel.reveal("other/pkg/XTestSuite")).toBe(false);
    expect(ofType(fake, "toast").at(-1)).toEqual({
      type: "toast",
      text: "other/pkg/XTestSuite is not in the list yet: run it first.",
    });
  });

  it("reveals once a new panel's page is ready", async () => {
    const live = new LiveRuns();
    const fake = fakePanel();
    panels.push(fake);
    const panel = new PanelHost(
      channel,
      undefined,
      undefined,
      undefined,
      undefined,
      live,
      new Sessions(),
    );
    (panel as unknown as { lastSpecData: unknown }).lastSpecData = JSON.parse(
      specDoc("m/a", 1),
    );
    await panel.reveal("m/a/STestSuite");
    expect(ofType(fake, "reveal")).toEqual([]);
    fake.send!({ type: "ready", tab: "now", search: "", filters: [] });
    expect(ofType(fake, "reveal")).toEqual([
      { type: "reveal", pkg: "m/a", pos: "0" },
    ]);
  });

  it("stops a session from the Running block, and redraws the block while one runs", async () => {
    const { fake, sessions } = await setup();
    fake.send!({ type: "tab", tab: "runs" });
    const stop = vi.fn();
    sessions.add({ kind: "fuzz", folder: "/ws", target: "m/a FuzzX", stop });
    await vi.advanceTimersByTimeAsync(3000 + COALESCE_MS);
    const running = ofType(fake, "running") as Extract<
      HostMessage,
      { type: "running" }
    >[];
    expect(running.length).toBeGreaterThanOrEqual(3);
    expect(running.at(-1)!.items[0]).toMatchObject({
      kind: "fuzz",
      label: "Fuzzing: m/a FuzzX",
      elapsed: "0:03",
      stopping: false,
    });
    fake.send!({ type: "stopSession", id: running.at(-1)!.items[0].id });
    expect(stop).toHaveBeenCalledOnce();
    const tally = { passed: 10, failed: 1, skipped: 2 };
    sessions.add({
      kind: "run",
      folder: "/ws",
      target: "3 items",
      stop: () => {},
      progress: { tally },
    });
    await vi.advanceTimersByTimeAsync(COALESCE_MS);
    const last = ofType(fake, "running").at(-1) as Extract<
      HostMessage,
      { type: "running" }
    >;
    expect(last.items.map((i) => [i.label, i.counts, i.stopping])).toEqual([
      ["Fuzzing: m/a FuzzX", undefined, true],
      ["Tests: 3 items", "10 passed · 1 failed · 2 skipped", false],
    ]);
  });

  it("sends the Running block to the Scenarios tab too, and to no other", async () => {
    const { fake, sessions } = await setup();
    const sent = () => ofType(fake, "running").length;
    sessions.add({ kind: "run", folder: "/ws", target: "m/a", stop() {} });
    await vi.advanceTimersByTimeAsync(COALESCE_MS);
    expect(sent()).toBe(0);
    fake.send!({ type: "tab", tab: "scenarios" });
    await vi.advanceTimersByTimeAsync(COALESCE_MS);
    expect(sent()).toBeGreaterThan(0);
  });
});

describe("the panel's Scenarios tab", () => {
  const doc = parseScenariosDocument(
    readFileSync(
      path.join(
        __dirname,
        "..",
        "..",
        "testdata",
        "scenarios",
        "document.json",
      ),
      "utf-8",
    ),
  )!;
  const docState = (): ScenariosState => ({ kind: "doc", doc, at: 1 });

  // A scope that holds what the test gives it.
  function fakeScope(state: ScenariosState, pkgs = ["scenmod/checkout"]) {
    const s = {
      state,
      busy: false,
      folder: "/ws",
      view: vi.fn(() => ({ folder: s.folder, state: s.state, busy: s.busy })),
      ensure: vi.fn(),
      invalidate: vi.fn(),
      select: vi.fn(),
      dispose: vi.fn(),
      packagesToVerify: vi.fn(() => pkgs),
    };
    return s;
  }

  async function open(state: ScenariosState, pkgs?: string[]) {
    const fake = fakePanel();
    panels.push(fake);
    const panel = new PanelHost(
      channel,
      undefined,
      undefined,
      undefined,
      undefined,
      new LiveRuns(),
      new Sessions(),
    );
    const scope = fakeScope(state, pkgs);
    panel.setScenariosScope(scope as never);
    const run = vi.fn(async (_ids: string[]) => {});
    const itemAt = vi.fn(
      (_f: string, _l: number): string | undefined => undefined,
    );
    panel.setActions({ run, debug: vi.fn(async () => {}), itemAt });
    await panel.showScenarios();
    fake.send!({
      type: "ready",
      tab: "scenarios",
      search: "",
      filters: [],
      scenarioFilters: [],
    });
    await vi.advanceTimersByTimeAsync(COALESCE_MS);
    const model = () =>
      (ofType(fake, "scenarios").at(-1) as Extract<
        HostMessage,
        { type: "scenarios" }
      >)!.model;
    return { panel, fake, scope, run, itemAt, model };
  }

  beforeEach(() => {
    vi.clearAllMocks();
    vi.useFakeTimers();
    panels.length = 0;
    script.once = [];
    script.always = { stdout: [specDoc("m/a", 0)], code: 0 };
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("draws the tab from the scope's document and puts its failing and ambiguous on the label", async () => {
    const { fake, scope, model } = await open(docState());
    expect(fake.webview.html).toContain('id="tab-btn-scenarios"');
    expect(fake.webview.html).not.toMatch(/id="tab-btn-scenarios"[^>]* hidden/);
    expect(scope.ensure).toHaveBeenCalled();
    expect(model().headline).toBe(
      "5 of 18 scenarios failing or matched unclearly",
    );
    expect(model().canVerify).toBe(true);
    expect(ofType(fake, "badges").at(-1)).toMatchObject({ scenarios: 5 });
  });

  it("runs the packages that hold a bound behavior on Verify, and offers no Verify with none bound", async () => {
    const { fake, run } = await open(docState(), [
      "scenmod/checkout",
      "scenmod/shop",
    ]);
    fake.send!({ type: "scenariosAct", act: "verify" });
    await vi.advanceTimersByTimeAsync(0);
    expect(run).toHaveBeenCalledWith(["scenmod/checkout", "scenmod/shop"]);
    const none = await open(docState(), []);
    expect(none.model().canVerify).toBe(false);
    none.fake.send!({ type: "scenariosAct", act: "verify" });
    await vi.advanceTimersByTimeAsync(0);
    expect(none.run).not.toHaveBeenCalled();
  });

  it("sends an opened capability's rows, narrowed by the chips the webview pressed", async () => {
    const { fake, model } = await open(docState());
    const rowsOf = () =>
      (ofType(fake, "scenariosCapability").at(-1) as Extract<
        HostMessage,
        { type: "scenariosCapability" }
      >)!;
    fake.send!({ type: "scenariosOpen", key: "checkout" });
    expect(rowsOf().key).toBe("checkout");
    expect(rowsOf().rows).toHaveLength(6);
    fake.send!({ type: "scenariosFilter", filters: ["failing", "bogus"] });
    await vi.advanceTimersByTimeAsync(COALESCE_MS);
    expect(model().cards.map((c) => c.kind)).toEqual(["failing", "failing"]);
    fake.send!({ type: "scenariosOpen", key: "checkout" });
    expect(rowsOf().rows.map((r) => r.status)).toEqual(["failing", "failing"]);
  });

  it("shows a clause in Now through the item discovery holds at its place, else opens the file there", async () => {
    const { panel, fake, itemAt } = await open(docState());
    const reveal = vi.spyOn(panel, "reveal").mockResolvedValue(true);
    const key = "specs/checkout/spec.md:15";
    itemAt.mockReturnValueOnce(
      "scenmod/checkout/TestPaymentTestSuite/TestPayment/a payment fails/keeps the order open",
    );
    fake.send!({ type: "scenariosAct", act: "showInNow", key, clause: 1 });
    await vi.advanceTimersByTimeAsync(0);
    // The host resolves against the folder, so Windows adds a drive.
    const testFile = path.resolve("/ws", "checkout/checkout_suite_test.go");
    expect(itemAt).toHaveBeenLastCalledWith(testFile, 22);
    expect(reveal).toHaveBeenCalledWith(
      "scenmod/checkout/TestPaymentTestSuite/TestPayment/a payment fails/keeps the order open",
    );
    fake.send!({ type: "scenariosAct", act: "showInNow", key, clause: 1 });
    await vi.advanceTimersByTimeAsync(0);
    expect(reveal).toHaveBeenCalledTimes(1);
    expect(editor.showTextDocument).toHaveBeenLastCalledWith(
      { fsPath: testFile },
      expect.objectContaining({ selection: { a: [21, 0, 21, 0] } }),
    );
    // Open test on a clause goes to the behavior's line, whatever discovery holds.
    itemAt.mockReturnValueOnce("an item discovery holds");
    fake.send!({ type: "scenariosAct", act: "openTest", key, clause: 1 });
    await vi.advanceTimersByTimeAsync(0);
    expect(reveal).toHaveBeenCalledTimes(1);
    expect(editor.showTextDocument).toHaveBeenCalledTimes(2);
    expect(editor.showTextDocument).toHaveBeenLastCalledWith(
      { fsPath: testFile },
      expect.objectContaining({ selection: { a: [21, 0, 21, 0] } }),
    );
    fake.send!({ type: "scenariosAct", act: "openSpec", key });
    await vi.advanceTimersByTimeAsync(0);
    expect(editor.showTextDocument).toHaveBeenLastCalledWith(
      { fsPath: path.resolve("/ws", "specs/checkout/spec.md") },
      expect.objectContaining({ selection: { a: [14, 0, 14, 0] } }),
    );
  });

  it("says plainly that a module holds no spec file, with the way to write one", async () => {
    const { fake, model } = await open({
      kind: "none",
      text: "no spec.md under specs/ or openspec/specs/",
    });
    expect(model().empty).toEqual({
      title: NO_SPECS_TITLE,
      text: "no spec.md under specs/ or openspec/specs/",
      action: { act: "readme", label: "Scenarios from OpenSpec" },
    });
    expect(model().error).toBeUndefined();
    fake.send!({ type: "scenariosAct", act: "readme" });
    expect(editor.openExternal).toHaveBeenCalledWith({
      url: "https://github.com/mvrahden/go-test/blob/main/docs/specification.md#scenarios-from-openspec",
    });
  });

  it("gives an older CLI the go get that brings the tab, with Upgrade when go.mod pins it", async () => {
    const offer = { pin: "v1.42.0" };
    cli.pinnedBelow.mockResolvedValue(offer);
    const { fake, model } = await open({ kind: "older", version: "v1.42.0" });
    await vi.advanceTimersByTimeAsync(COALESCE_MS);
    expect(cli.pinnedBelow).toHaveBeenCalledWith("/ws", "v1.43.0", channel);
    expect(model().empty!.text).toContain("This folder's CLI is v1.42.0.");
    expect(model().empty!.text).toContain(
      "Run: go get -tool github.com/mvrahden/go-test/cmd/gotest@v1.43.0",
    );
    expect(model().empty!.action).toEqual({
      act: "upgrade",
      label: "Upgrade…",
    });
    fake.send!({ type: "scenariosAct", act: "upgrade" });
    expect(cli.offerCliUpgrade).toHaveBeenCalledWith(offer);
    cli.pinnedBelow.mockResolvedValue(undefined);
    const unpinned = await open({ kind: "older" });
    await vi.advanceTimersByTimeAsync(COALESCE_MS);
    expect(unpinned.model().empty!.action).toBeUndefined();
  });

  it("asks the scope again when a run ends, and for the folder picked", async () => {
    const { panel, fake, scope } = await open(docState());
    await panel.refresh({
      stream: line({ Action: "pass" }) + "\n",
      folder: "/ws",
      at: Date.now(),
    });
    expect(scope.invalidate).toHaveBeenCalledWith("run");
    fake.send!({ type: "scenariosAct", act: "folder", folder: "/other" });
    expect(scope.select).toHaveBeenCalledWith("/other");
    panel.scenarioFileChanged("/ws/specs/cart/spec.md");
    expect(scope.invalidate).toHaveBeenCalledWith(
      "file",
      "/ws/specs/cart/spec.md",
    );
  });
});

describe("the panel's tabs, kept current while it is on show", () => {
  // Scopes that record what they are told; busy is set by the test.
  function scopes() {
    const busy = {
      change: false as false | "static" | "run",
      runs: false,
      scenarios: false,
    };
    const change = {
      view: vi.fn(() => ({
        state: { kind: "idle" },
        busy: busy.change,
        folders: [],
        evidence: [],
      })),
      ensure: vi.fn(),
      runFinished: vi.fn(),
      evidenceMoved: vi.fn(async () => {}),
      select: vi.fn(),
      act: vi.fn(async () => {}),
      dispose: vi.fn(),
    };
    const runs = {
      folder: "/ws" as string | undefined,
      view: vi.fn(() => ({
        state: { kind: "idle" },
        busy: busy.runs,
        folders: [],
        now: new Date(0),
        exists: () => true,
        chosen: () => false,
      })),
      ensure: vi.fn(),
      invalidate: vi.fn(),
      follow: vi.fn(),
      select: vi.fn(),
      act: vi.fn(async (_m: unknown) => {}),
      doc: vi.fn(() => undefined),
      listed: vi.fn(async () => undefined),
      dispose: vi.fn(),
    };
    const scenarios = {
      folder: "/ws",
      view: vi.fn(() => ({
        folder: "/ws",
        state: { kind: "none", text: "" },
        busy: busy.scenarios,
      })),
      ensure: vi.fn(),
      invalidate: vi.fn(),
      refresh: vi.fn(),
      select: vi.fn(),
      packagesToVerify: vi.fn(() => []),
      dispose: vi.fn(),
    };
    return { busy, change, runs, scenarios };
  }

  async function open(visible = true, tab = "now") {
    const fake = fakePanel(visible);
    panels.push(fake);
    const live = new LiveRuns();
    const panel = new PanelHost(
      channel,
      undefined,
      undefined,
      undefined,
      undefined,
      live,
      new Sessions(),
    );
    const s = scopes();
    panel.setChangeScope(s.change as never);
    panel.setRunsScope(s.runs as never);
    panel.setScenariosScope(s.scenarios as never);
    await panel.show();
    fake.send!({ type: "ready", tab, search: "", filters: [] });
    await vi.advanceTimersByTimeAsync(COALESCE_MS);
    return { panel, fake, live, ...s };
  }

  const piece = (folder = "/ws", pkg = "m/a", at = Date.now()) => ({
    stream:
      JSON.stringify({
        Package: pkg,
        Time: "2026-11-25T10:00:00Z",
        Action: "fail",
      }) + "\n",
    folder,
    at,
  });

  const nowOf = (fake: FakePanel) =>
    (ofType(fake, "now").at(-1) as Extract<HostMessage, { type: "now" }>).model;

  const seen = async (fake: FakePanel) => {
    fake.visible = true;
    fake.seen!({ webviewPanel: { visible: true } });
    await vi.advanceTimersByTimeAsync(COALESCE_MS);
  };

  beforeEach(() => {
    vi.clearAllMocks();
    vi.useFakeTimers();
    children.length = 0;
    panels.length = 0;
    script.once = [];
    script.calls = [];
    script.always = { stdout: [specDoc("m/a", 1)], code: 1 };
    for (const k of Object.keys(config)) delete config[k];
    runs.recorded = false;
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("tells Change and Runs of a finished run as on show whenever the panel is, whichever tab is selected", async () => {
    const shown = await open(true, "now");
    await shown.panel.refresh(piece());
    expect(shown.change.runFinished).toHaveBeenCalledWith(["/ws"], true);
    expect(shown.runs.invalidate).toHaveBeenCalledWith(["/ws"], true);
    const hidden = await open(false, "now");
    await hidden.panel.refresh(piece());
    expect(hidden.change.runFinished).toHaveBeenCalledWith(["/ws"], false);
    expect(hidden.runs.invalidate).toHaveBeenCalledWith(["/ws"], false);
  });

  it("merges and renders a run read from its record as an editor run, without asking Runs to list again", async () => {
    const { panel, fake, change, runs, scenarios } = await open();
    const spawned = children.length;
    await panel.refresh(piece(), { listed: true });
    expect(children.length).toBe(spawned + 1);
    await vi.advanceTimersByTimeAsync(COALESCE_MS);
    expect(nowOf(fake).cards.map((c) => [c.kind, c.name])).toEqual([
      ["failed", "a"],
    ]);
    expect(change.runFinished).toHaveBeenCalledWith(["/ws"], true);
    expect(scenarios.invalidate).toHaveBeenCalledWith("run");
    expect(runs.invalidate).not.toHaveBeenCalled();
  });

  it("drops a freshness check begun before a run was merged: its child is stopped and its verdict not shown", async () => {
    runs.recorded = true;
    const { panel, fake } = await open();
    await panel.refresh(piece());
    // The check the render asks for judges m/a out of date, and waits.
    script.once = [
      {
        stdout: [
          JSON.stringify({ packages: [{ path: "m/a", freshness: "stale" }] }),
        ],
        neverExits: true,
      },
    ];
    await vi.waitFor(async () => {
      await vi.advanceTimersByTimeAsync(0);
      expect(script.calls!.at(-1)!.args).toContain("--render-only");
    });
    const check = children.at(-1)!;
    const killed = vi.spyOn(check, "kill");
    // A run read with the list not redrawn: no newer check follows it.
    config["gotest.panel.autoRefresh"] = false;
    await panel.refresh(piece(), { listed: true });
    expect(killed).toHaveBeenCalledWith("SIGTERM");
    // Were it still counted, its answer would land now.
    check.stdout.end();
    check.stderr.end();
    await vi.advanceTimersByTimeAsync(COALESCE_MS);
    expect(nowOf(fake).context.fresh).toBeUndefined();
    expect(firstRow(nowOf(fake)).stale).toBeFalsy();
  });

  it("tells Runs and Change of a burst of edits once it settles, each once and with every folder edited", async () => {
    const { panel, change, runs } = await open();
    panel.sourceChanged("/ws");
    await vi.advanceTimersByTimeAsync(500);
    panel.sourceChanged("/other");
    await vi.advanceTimersByTimeAsync(500);
    expect(runs.invalidate).not.toHaveBeenCalled();
    expect(change.runFinished).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(250);
    expect(runs.invalidate.mock.calls).toEqual([[["/ws", "/other"], true]]);
    expect(change.runFinished.mock.calls).toEqual([[["/ws", "/other"], true]]);
    const hidden = await open(false);
    hidden.panel.sourceChanged("/ws");
    await vi.advanceTimersByTimeAsync(750);
    expect(hidden.runs.invalidate.mock.calls).toEqual([[["/ws"], false]]);
    expect(hidden.change.runFinished.mock.calls).toEqual([[["/ws"], false]]);
  });

  it("answers a moved HEAD: Scenarios read again, Runs and Change told as of an edit, and Now drawn again for a folder it shows", async () => {
    const { panel, change, runs, scenarios } = await open();
    await panel.refresh(piece());
    vi.clearAllMocks();
    const spawned = children.length;
    panel.treeMoved("/other");
    await vi.advanceTimersByTimeAsync(0);
    expect(children.length).toBe(spawned);
    panel.treeMoved("/ws");
    expect(scenarios.invalidate).toHaveBeenCalledWith("file");
    await vi.advanceTimersByTimeAsync(0);
    expect(children.length).toBe(spawned + 1);
    expect(runs.invalidate).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(750);
    expect(runs.invalidate.mock.calls).toEqual([[["/other", "/ws"], true]]);
    expect(change.runFinished.mock.calls).toEqual([[["/other", "/ws"], true]]);
  });

  it("follows the folders anew when they change, and has every tab fetch while the panel is on show", async () => {
    const { panel, fake, change, runs, scenarios } = await open(true, "runs");
    // Not before the kept runs are read: the records are judged by them.
    panel.foldersChanged();
    expect(runs.follow).not.toHaveBeenCalled();
    await panel.load();
    expect(runs.follow).toHaveBeenCalledOnce();
    vi.clearAllMocks();
    panel.foldersChanged();
    await vi.advanceTimersByTimeAsync(COALESCE_MS);
    expect(runs.follow).toHaveBeenCalledOnce();
    for (const s of [change, runs, scenarios])
      expect(s.ensure).toHaveBeenCalledOnce();
    expect(ofType(fake, "runs")).toHaveLength(1);
    expect(ofType(fake, "badges")).toHaveLength(1);
    const hidden = await open(false);
    await hidden.panel.load();
    vi.clearAllMocks();
    hidden.panel.foldersChanged();
    expect(hidden.runs.follow).toHaveBeenCalledOnce();
    for (const s of [hidden.change, hidden.runs, hidden.scenarios])
      expect(s.ensure).not.toHaveBeenCalled();
  });

  it("tells a panel seen again, and a page loaded again, each tab's latest busy state, so Updating… cannot stick", async () => {
    const { panel, fake, busy } = await open(false);
    busy.runs = true;
    panel.runsChanged();
    busy.runs = false;
    panel.runsChanged();
    busy.change = "static";
    panel.changeChanged();
    expect(fake.webview.postMessage).not.toHaveBeenCalled();
    await seen(fake);
    const told = () =>
      (ofType(fake, "busy") as Extract<HostMessage, { type: "busy" }>[])
        .filter((m) => m.tab !== "now")
        .map((m) => [m.tab, m.busy]);
    expect(told()).toEqual([
      ["runs", false],
      ["change", true],
    ]);
    fake.webview.postMessage.mockClear();
    fake.send!({ type: "ready", tab: "now", search: "", filters: [] });
    expect(told()).toEqual([
      ["runs", false],
      ["change", true],
    ]);
  });

  it("has every tab fetch when the panel is seen and when its page is ready, and only the tab switched to on a switch", async () => {
    const { fake, change, runs, scenarios } = await open(false);
    for (const s of [change, runs, scenarios])
      expect(s.ensure).toHaveBeenCalled();
    vi.clearAllMocks();
    await seen(fake);
    for (const s of [change, runs, scenarios])
      expect(s.ensure).toHaveBeenCalledOnce();
    vi.clearAllMocks();
    fake.send!({ type: "tab", tab: "runs" });
    expect(runs.ensure).toHaveBeenCalledOnce();
    expect(change.ensure).not.toHaveBeenCalled();
    expect(scenarios.ensure).not.toHaveBeenCalled();
  });

  it("tells Change its evidence moved when the runs change, as on show whenever the panel is", async () => {
    const shown = await open(true, "now");
    shown.panel.runsChanged();
    expect(shown.change.evidenceMoved).toHaveBeenCalledWith(true);
    const hidden = await open(false);
    hidden.panel.runsChanged();
    expect(hidden.change.evidenceMoved).toHaveBeenCalledWith(false);
  });

  it("refreshes the Scenarios scope when the page asks", async () => {
    const { fake, scenarios } = await open(true, "scenarios");
    fake.send!({ type: "scenariosRefresh" });
    expect(scenarios.refresh).toHaveBeenCalledOnce();
  });

  it("stays on Runs when opening a run opens nothing, and moves to Now when it opens the run", async () => {
    const { panel, fake, runs } = await open(true, "runs");
    fake.webview.postMessage.mockClear();
    fake.send!({ type: "runs", act: "open", id: "r1" });
    await vi.advanceTimersByTimeAsync(0);
    expect(runs.act).toHaveBeenCalledWith(
      expect.objectContaining({ act: "open" }),
    );
    panel.runsChanged();
    await vi.advanceTimersByTimeAsync(COALESCE_MS);
    expect(ofType(fake, "runs")).toHaveLength(1);
    expect(ofType(fake, "tab")).toEqual([]);
    runs.act.mockImplementation(() =>
      panel.openStream("ci", "CI run", piece()),
    );
    fake.webview.postMessage.mockClear();
    fake.send!({ type: "runs", act: "open", id: "r1" });
    await vi.advanceTimersByTimeAsync(COALESCE_MS);
    expect(ofType(fake, "tab")).toEqual([{ type: "tab", tab: "now" }]);
    fake.webview.postMessage.mockClear();
    panel.runsChanged();
    await vi.advanceTimersByTimeAsync(COALESCE_MS);
    expect(ofType(fake, "runs")).toEqual([]);
    expect(ofType(fake, "now")).toHaveLength(1);
  });

  it("words a finished run's live line by whether the list redraws itself", async () => {
    for (const [auto, tail] of [
      [true, "updating the list"],
      [false, "Refresh to see it in the list"],
    ] as const) {
      config["gotest.panel.autoRefresh"] = auto;
      const { fake, live } = await open();
      const run = live.start("run: m/a");
      run.note(JSON.parse(line({ Action: "run", Test: "TestSTestSuite" })));
      run.end();
      await vi.advanceTimersByTimeAsync(COALESCE_MS);
      expect(nowOf(fake).context.live?.[0]).toMatch(
        new RegExp(`^Finished run: m/a · .* · ${tail}$`),
      );
    }
  });

  it("says the panel is on show on any tab, and when each folder's newest kept run ended", async () => {
    const { panel, fake } = await open(true, "now");
    expect(panel.panelVisible()).toBe(true);
    fake.send!({ type: "tab", tab: "change" });
    expect(panel.panelVisible()).toBe(true);
    fake.visible = false;
    expect(panel.panelVisible()).toBe(false);
    expect(panel.newestKept("/ws")).toBeUndefined();
    await panel.refresh([
      piece("/ws", "m/a", 1000),
      piece("/ws", "m/c", 3000),
      piece("/other", "m/b", 5000),
    ]);
    expect(panel.newestKept("/ws")).toBe(3000);
    expect(panel.newestKept("/other")).toBe(5000);
  });
});

describe("sessionLabel", () => {
  it("names each kind of session in words, and one it does not know by its kind", () => {
    expect(
      [
        ["run", "3 items"],
        ["run --changed", "changed packages"],
        ["coverage", "m/a"],
        ["watch", "./..."],
        ["bench", "m/a"],
        ["fuzz", "m/a FuzzX"],
        ["prepare", "/w/a"],
        ["audit", "against main"],
        ["audit --run", "against main"],
        ["other", "x"],
      ].map(([kind, target]) => sessionLabel(kind, target)),
    ).toEqual([
      "Tests: 3 items",
      "Tests of changed packages",
      "Tests with coverage: m/a",
      "Watching: ./...",
      "Benchmarks: m/a",
      "Fuzzing: m/a FuzzX",
      "Preparing to debug: /w/a",
      "Comparing tests against main",
      "Comparing tests, with a test run, against main",
      "other: x",
    ]);
  });
});
