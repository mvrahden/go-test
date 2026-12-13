// The scope asks the folder's CLI for its scenarios document with the
// stream the Now tab keeps, one call at a time, and only when the panel is
// on show and no run is in progress.

import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { readFileSync } from "node:fs";
import * as path from "node:path";
import type { SpawnScript, FakeChild } from "./scriptedSpawn.test-support.js";

const { script, children, caps } = vi.hoisted(() => ({
  script: { once: [], always: undefined, calls: [] } as SpawnScript,
  children: [] as FakeChild[],
  caps: {
    next: undefined as unknown,
    asked: 0,
  },
}));

vi.mock("vscode", () => ({
  workspace: { getConfiguration: () => ({ get: () => undefined }) },
  Uri: { file: (p: string) => ({ fsPath: p }) },
  window: { showWarningMessage: vi.fn(), showErrorMessage: vi.fn() },
}));

vi.mock("./cli.js", async (importOriginal) => {
  const real = await importOriginal<typeof import("./cli.js")>();
  return {
    ...real,
    buildCliCommand: vi.fn(async (args: string[]) => ({ bin: "gotest", args })),
    folderCapabilities: vi.fn(async () => {
      caps.asked++;
      const v = caps.next;
      if (v instanceof Error) throw v;
      return typeof v === "function" ? await (v as () => unknown)() : v;
    }),
    offerCliUpgrade: () => false,
  };
});

vi.mock("node:child_process", async () => {
  const { createScriptedSpawn } =
    await import("./scriptedSpawn.test-support.js");
  const spawn = createScriptedSpawn(script);
  return {
    spawn: (bin: string, args: string[], opts?: Record<string, unknown>) => {
      const child = spawn(bin, args, opts);
      children.push(child);
      return child;
    },
    execFile: (_b: string, _a: string[], _o: unknown, cb: (e: Error) => void) =>
      cb(new Error("no exec")),
  };
});

import {
  ScenariosScope,
  SCENARIOS_DEBOUNCE_MS,
  type ScenariosScopeDeps,
} from "./scenariosScope.js";
import { parseCliCapabilities } from "./cli.js";

const recorded = readFileSync(
  path.join(__dirname, "..", "testdata", "scenarios", "document.json"),
  "utf-8",
);
const current = parseCliCapabilities(
  JSON.stringify({
    version: "v1.43.0",
    commands: ["scenarios"],
    schemas: { scenarios: 2 },
  }),
);
const NO_SPECS =
  "FAIL: reading the spec files: no spec.md under specs, openspec/specs\n";
const WITH_STREAM = [
  "scenarios",
  "--input=-",
  "--check-fresh",
  "--format=json",
  "./...",
];

interface Env {
  stream?: string;
  running: boolean;
  visible: boolean;
  changed: number;
  folders: string[];
}

function scope(over: Partial<Env> = {}) {
  const env: Env = {
    running: false,
    visible: true,
    changed: 0,
    folders: ["/ws"],
    ...over,
  };
  const deps: ScenariosScopeDeps = {
    folders: () => env.folders,
    stream: () => env.stream,
    runRunning: () => env.running,
    visible: () => env.visible,
    onChanged: () => env.changed++,
  };
  return { s: new ScenariosScope(deps), env };
}

// settle lets a CLI call that was started run to its end.
const settle = () => vi.advanceTimersByTimeAsync(50);

const calls = () => script.calls!.map((c) => c.args);

beforeEach(() => {
  vi.useFakeTimers();
  script.once = [];
  script.always = { stdout: [recorded], code: 1 };
  script.calls = [];
  children.length = 0;
  caps.next = current;
  caps.asked = 0;
});

afterEach(() => {
  vi.useRealTimers();
});

describe("ScenariosScope", () => {
  it("asks with the kept stream on stdin and --check-fresh", async () => {
    const { s } = scope({ stream: '{"Action":"start"}\n' });
    s.ensure();
    await settle();
    expect(calls()).toEqual([WITH_STREAM]);
    expect(children[0].written.join("")).toBe('{"Action":"start"}\n');
    const v = s.view();
    expect(v.folder).toBe("/ws");
    expect(v.state.kind).toBe("doc");
    if (v.state.kind === "doc") expect(v.state.doc.scenarios).toHaveLength(18);
  });

  it("asks from source alone without a kept stream", async () => {
    const { s } = scope({ stream: "" });
    s.ensure();
    await settle();
    expect(calls()).toEqual([["scenarios", "--format=json", "./..."]]);
    expect(children[0].written).toEqual([]);
  });

  it("reads a document whether the CLI exits 0 or 1", async () => {
    script.once = [{ stdout: [recorded], code: 0 }];
    const { s } = scope();
    s.ensure();
    await settle();
    expect(s.view().state.kind).toBe("doc");
    s.invalidate("run");
    await vi.advanceTimersByTimeAsync(SCENARIOS_DEBOUNCE_MS + 50);
    expect(calls()).toHaveLength(2);
    expect(s.view().state.kind).toBe("doc");
  });

  it("says a module without spec files in the CLI's words, and waits for a spec file", async () => {
    script.always = { stdout: [], stderr: NO_SPECS, code: 2 };
    const { s } = scope();
    s.ensure();
    await settle();
    expect(s.view().state).toEqual({
      kind: "none",
      text: "reading the spec files: no spec.md under specs, openspec/specs",
    });

    s.invalidate("run");
    s.invalidate("file", "/ws/shop/cart.go");
    await vi.advanceTimersByTimeAsync(SCENARIOS_DEBOUNCE_MS + 50);
    s.ensure();
    await settle();
    expect(calls()).toHaveLength(1);

    s.invalidate("file", "/ws/specs/cart/spec.md");
    await vi.advanceTimersByTimeAsync(SCENARIOS_DEBOUNCE_MS + 50);
    expect(calls()).toHaveLength(2);
    s.invalidate("file", "/ws/.gotest.yml");
    await vi.advanceTimersByTimeAsync(SCENARIOS_DEBOUNCE_MS + 50);
    expect(calls()).toHaveLength(3);
  });

  it("shows any other failure as an error with the CLI's text", async () => {
    script.always = {
      stdout: [],
      stderr: "FAIL: --input: no such file\n",
      code: 2,
    };
    const { s } = scope();
    s.ensure();
    await settle();
    expect(s.view().state).toEqual({
      kind: "error",
      text: "FAIL: --input: no such file",
    });
    script.always = { stdout: ["not a document"], code: 1 };
    s.invalidate("run");
    await vi.advanceTimersByTimeAsync(SCENARIOS_DEBOUNCE_MS + 50);
    expect(s.view().state.kind).toBe("error");
  });

  it("asks once a burst of changes has settled for a second", async () => {
    const { s } = scope();
    s.ensure();
    await settle();
    s.invalidate("file", "/ws/a_test.go");
    await vi.advanceTimersByTimeAsync(400);
    s.invalidate("file", "/ws/b_test.go");
    await vi.advanceTimersByTimeAsync(400);
    s.invalidate("file", "/ws/specs/x/spec.md");
    await vi.advanceTimersByTimeAsync(SCENARIOS_DEBOUNCE_MS - 10);
    expect(calls()).toHaveLength(1);
    await vi.advanceTimersByTimeAsync(60);
    expect(calls()).toHaveLength(2);
  });

  it("asks nothing while the panel is hidden, and asks on the next look", async () => {
    const { s, env } = scope();
    s.ensure();
    await settle();
    env.visible = false;
    s.invalidate("run");
    await vi.advanceTimersByTimeAsync(SCENARIOS_DEBOUNCE_MS * 3);
    expect(calls()).toHaveLength(1);
    env.visible = true;
    s.ensure();
    await settle();
    expect(calls()).toHaveLength(2);
    s.ensure();
    await settle();
    expect(calls()).toHaveLength(2);
  });

  it("waits for a run to end before asking, then asks once", async () => {
    const { s, env } = scope();
    s.ensure();
    await settle();
    env.running = true;
    s.invalidate("file", "/ws/specs/cart/spec.md");
    await vi.advanceTimersByTimeAsync(SCENARIOS_DEBOUNCE_MS * 3);
    s.ensure();
    await settle();
    expect(calls()).toHaveLength(1);
    env.running = false;
    s.invalidate("run");
    await vi.advanceTimersByTimeAsync(SCENARIOS_DEBOUNCE_MS * 3);
    expect(calls()).toHaveLength(2);
  });

  it("makes one call at a time, and a newer request replaces a queued one", async () => {
    let release!: () => void;
    caps.next = () =>
      new Promise((r) => {
        release = () => r(current);
      });
    const { s, env } = scope({ stream: "first\n" });
    s.ensure();
    await settle();
    expect(s.view().busy).toBe(true);
    caps.next = current;
    env.stream = "second\n";
    s.invalidate("run");
    await vi.advanceTimersByTimeAsync(SCENARIOS_DEBOUNCE_MS + 10);
    env.stream = "third\n";
    s.invalidate("run");
    await vi.advanceTimersByTimeAsync(SCENARIOS_DEBOUNCE_MS + 10);
    expect(calls()).toHaveLength(0);
    release();
    await settle();
    await settle();
    expect(calls()).toHaveLength(2);
    expect(children.map((c) => c.written.join(""))).toEqual([
      "third\n",
      "third\n",
    ]);
    expect(s.view().busy).toBe(false);
  });

  it("asks again on refresh though nothing changed", async () => {
    const { s } = scope();
    s.ensure();
    await settle();
    s.ensure();
    await settle();
    expect(calls()).toHaveLength(1);
    s.refresh();
    await settle();
    expect(calls()).toHaveLength(2);
    expect(s.view().state.kind).toBe("doc");
  });

  it("asks nothing on refresh during a run, and asks once the run ends", async () => {
    const { s, env } = scope();
    s.ensure();
    await settle();
    env.running = true;
    s.refresh();
    await vi.advanceTimersByTimeAsync(SCENARIOS_DEBOUNCE_MS * 3);
    expect(calls()).toHaveLength(1);
    env.running = false;
    s.invalidate("run");
    await vi.advanceTimersByTimeAsync(SCENARIOS_DEBOUNCE_MS + 50);
    expect(calls()).toHaveLength(2);
  });

  it("keeps a refresh during a run in a module without spec files, so the run's end asks", async () => {
    script.always = { stdout: [], stderr: NO_SPECS, code: 2 };
    const { s, env } = scope();
    s.ensure();
    await settle();
    expect(s.view().state.kind).toBe("none");
    env.running = true;
    s.refresh();
    await settle();
    expect(calls()).toHaveLength(1);
    env.running = false;
    // A run's end alone does not mark a module without spec files.
    s.invalidate("run");
    await vi.advanceTimersByTimeAsync(SCENARIOS_DEBOUNCE_MS + 50);
    expect(calls()).toHaveLength(2);
  });

  it("queues exactly one more call for refreshes while one runs", async () => {
    let release!: () => void;
    caps.next = () =>
      new Promise((r) => {
        release = () => r(current);
      });
    const { s } = scope();
    s.ensure();
    await settle();
    expect(s.view().busy).toBe(true);
    caps.next = current;
    s.refresh();
    s.refresh();
    s.refresh();
    await settle();
    expect(calls()).toHaveLength(0);
    release();
    await settle();
    await settle();
    await settle();
    expect(caps.asked).toBe(2);
    expect(calls()).toHaveLength(2);
    expect(s.view().busy).toBe(false);
  });

  it("does nothing on refresh with no folder", async () => {
    const { s, env } = scope({ folders: [] });
    s.refresh();
    await settle();
    expect(caps.asked).toBe(0);
    expect(calls()).toEqual([]);
    expect(env.changed).toBe(0);
  });

  it("names the CLI's version when it writes no schema the tab reads", async () => {
    caps.next = parseCliCapabilities(
      JSON.stringify({
        version: "v1.42.0",
        commands: ["scenarios"],
        schemas: { scenarios: 1 },
      }),
    );
    const { s } = scope();
    s.ensure();
    await settle();
    expect(s.view().state).toEqual({ kind: "older", version: "v1.42.0" });
    expect(calls()).toEqual([]);

    caps.next = parseCliCapabilities(
      JSON.stringify({
        version: "v1.50.0",
        commands: ["scenarios"],
        schemas: { scenarios: 3 },
      }),
    );
    s.invalidate("run");
    await vi.advanceTimersByTimeAsync(SCENARIOS_DEBOUNCE_MS + 50);
    expect(s.view().state).toEqual({ kind: "newer", version: "v1.50.0" });

    caps.next = parseCliCapabilities("gotest v1.41.0 go1.26.0 linux/amd64\n");
    s.invalidate("run");
    await vi.advanceTimersByTimeAsync(SCENARIOS_DEBOUNCE_MS + 50);
    expect(s.view().state).toEqual({ kind: "older", version: "v1.41.0" });
    expect(calls()).toEqual([]);
  });

  it("shows a CLI that cannot be resolved as an error", async () => {
    caps.next = new Error("no go binary");
    const { s } = scope();
    s.ensure();
    await settle();
    expect(s.view().state).toEqual({ kind: "error", text: "no go binary" });
  });

  it("verifies the distinct packages of every bound behavior", async () => {
    const { s } = scope();
    expect(s.packagesToVerify()).toEqual([]);
    s.ensure();
    await settle();
    const doc = JSON.parse(recorded) as {
      scenarios: { clauses: { its?: { package: string }[] }[] }[];
    };
    const want = new Set(
      doc.scenarios.flatMap((sc) =>
        sc.clauses.flatMap((c) => (c.its ?? []).map((p) => p.package)),
      ),
    );
    expect(s.packagesToVerify()).toEqual([...want].sort());
    expect(s.packagesToVerify()).toEqual(["scenmod/checkout", "scenmod/shop"]);
  });

  it("leaves out a package whose group states a scenario no behavior is bound in", async () => {
    const place = (pkg: string, line: number) => ({
      package: pkg,
      file: "a_test.go",
      line,
      path: ["TestA", "a group"],
    });
    script.always = {
      stdout: [
        JSON.stringify({
          schema: 2,
          summary: { scenarios: 2, statuses: {}, unstated: 0 },
          scenarios: [
            {
              status: "unbound",
              whens: [place("m/grouponly", 3)],
              clauses: [{ keyword: "THEN", text: "x", line: 4 }],
            },
            {
              status: "verified",
              whens: [place("m/b", 3)],
              clauses: [
                { keyword: "THEN", text: "y", line: 5, its: [place("m/b", 4)] },
                { keyword: "AND", text: "z", line: 6, its: [place("m/b", 5)] },
              ],
            },
          ],
        }),
      ],
      code: 0,
    };
    const { s } = scope();
    s.ensure();
    await settle();
    expect(s.packagesToVerify()).toEqual(["m/b"]);
  });
});
