// The Change tab audits a folder again when its evidence moved: a run chosen
// or dropped in Runs, or a newer run that matches the tree.

import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import * as path from "node:path";
import type { EvidencePick } from "./runsModel.js";

const { cli } = vi.hoisted(() => ({
  // The arguments of each audit, and the document every audit prints.
  cli: { audits: [] as string[][], doc: "", baseline: false },
}));

vi.mock("vscode", () => ({
  Uri: { file: (p: string) => ({ fsPath: p }) },
  workspace: {
    getConfiguration: () => ({ get: (_k: string, d?: unknown) => d }),
  },
  window: { showOpenDialog: vi.fn() },
  commands: {},
}));

vi.mock("./git.js", () => ({
  BASE_SCHEME: "gotest-base",
  baseQuery: () => "",
  gitToplevel: async (folder: string) => folder,
  defaultBranch: async () => "main",
  mergeBase: async () => "abc123",
  listRefs: async () => [],
}));

vi.mock("./eventsFiles.js", () => ({ coverProfileFor: () => undefined }));

vi.mock("./cli.js", () => ({
  AUDIT_CLI_VERSION: "v1.0.0",
  queryCliCapabilities: async () => ({
    json: true,
    version: "v1.43.0",
    commands: ["audit"],
    schemas: { audit: 1, reviewBaseline: cli.baseline ? 1 : undefined },
  }),
  // Each audit is a real child that prints the prepared document.
  buildCliCommand: async (args: string[]) => {
    cli.audits.push(args);
    return {
      bin: process.execPath,
      args: [
        "-e",
        "process.stdout.write(require('fs').readFileSync(process.argv[1], 'utf8'))",
        cli.doc,
      ],
    };
  },
  offerCliUpgrade: () => false,
  pinnedBelow: async () => undefined,
  cliPackagePath: () => "github.com/mvrahden/go-test/cmd/gotest",
  stripGoRunExitEcho: (s: string) => s,
}));

import { window } from "vscode";
import { ChangeScope } from "./changeScope.js";

const log = {
  info: () => {},
  warn: () => {},
  error: () => {},
  debug: () => {},
  trace: () => {},
} as never;

function memento() {
  const data = new Map<string, unknown>();
  return {
    get: <T>(k: string) => data.get(k) as T | undefined,
    update: async (k: string, v: unknown) => void data.set(k, v),
  };
}

describe("ChangeScope when the evidence moves", () => {
  let tmp: string;
  let shown: string;
  let other: string;
  let chosen: Map<string, EvidencePick[]>;
  // The newest run that matches the tree, and a gate its answer waits on.
  let newest: EvidencePick | undefined;
  let gate: Promise<void> | undefined;
  let looks: number;
  let scope: ChangeScope;

  const pick = (id: string): EvidencePick => {
    const file = path.join(tmp, `${id}.events.jsonl`);
    writeFileSync(file, "");
    return { id, file, label: id };
  };
  const audits = () => cli.audits.length;
  const evidenceOf = (n: number) =>
    cli.audits[n].filter((a) => a.startsWith("--evidence="));
  const idle = () =>
    vi.waitFor(() => expect(scope.view().busy).toBe(false), {
      timeout: 5000,
    });
  // audited runs the folder's audit to its end.
  const audited = async (folder: string, mode?: "run") => {
    await scope.audit(folder, mode);
    expect(scope.view().busy).toBe(false);
    expect(scope.view().state.kind).toBe("doc");
  };

  beforeEach(() => {
    tmp = mkdtempSync(path.join(tmpdir(), "gotest-change-evidence-"));
    shown = path.join(tmp, "shown");
    other = path.join(tmp, "other");
    mkdirSync(shown);
    mkdirSync(other);
    cli.audits = [];
    cli.baseline = false;
    cli.doc = path.join(tmp, "audit.json");
    writeFileSync(
      cli.doc,
      JSON.stringify({
        version: "dev",
        schema: 1,
        base: { ref: "main", commit: "aaaa1111" },
        head: { commit: "bbbb2222" },
        modules: [],
        moduleDirs: [],
        summary: {},
        findings: [],
        behaviors: [],
      }),
    );
    chosen = new Map();
    newest = undefined;
    gate = undefined;
    looks = 0;
    scope = new ChangeScope({
      log,
      memento: memento(),
      folders: () => [shown, other],
      evidence: {
        list: (f: string) => chosen.get(f) ?? [],
      } as never,
      defaultEvidence: async () => {
        looks++;
        await gate;
        return newest;
      },
      changed: () => {},
    });
  });

  afterEach(async () => {
    await idle();
    scope.dispose();
    rmSync(tmp, { recursive: true, force: true });
  });

  it("uses discovery by default and respects a compact override and missing files", async () => {
    cli.baseline = true;
    newest = pick("head");
    await audited(shown);
    expect(scope.view().discovery).toBe(true);
    expect(cli.audits[0].some((a) => a.startsWith("--baseline="))).toBe(false);
    await scope.act({ act: "toggleDiscovery" });
    expect(cli.audits[1]).toContain("--baseline=off");
    expect(scope.view().discovery).toBe(false);
    await scope.act({ act: "toggleDiscovery" });
    const file = path.join(tmp, "clean run.baseline");
    writeFileSync(file, "test");
    vi.mocked(window.showOpenDialog).mockResolvedValue([
      { fsPath: file },
    ] as never);
    await scope.act({ act: "chooseArtifact" });
    expect(cli.audits[3]).toContain("--baseline=" + file);
    rmSync(file);
    await audited(shown);
    expect(cli.audits[4]).toContain("--baseline=off");
    await scope.act({ act: "clearArtifact" });
    expect(cli.audits[5].some((a) => a.startsWith("--baseline="))).toBe(false);
    expect(scope.view().discovery).toBe(true);
  });

  it("keeps the selected base separate from the head and handles an expired file", async () => {
    newest = pick("head");
    const base = pick("old run");
    vi.mocked(window.showOpenDialog).mockResolvedValue([
      { fsPath: base.file },
    ] as never);
    await audited(shown);
    await scope.act({ act: "chooseArtifact" });
    expect(cli.audits[1]).toContain("--base-evidence=" + base.file);
    expect(evidenceOf(1)).toEqual(["--evidence=" + newest.file]);
    await audited(shown, "run");
    expect(cli.audits[2]).toContain("--base-evidence=" + base.file);
    expect(evidenceOf(2)).toEqual([]);
    rmSync(base.file);
    await audited(shown);
    expect(scope.view().artifact?.missing).toBe(true);
    expect(cli.audits[3]).not.toContain("--base-evidence=" + base.file);
    await scope.act({ act: "clearArtifact" });
    expect(scope.view().artifact).toBeUndefined();
  });

  it("audits the shown folder at once when a run is chosen after its audit", async () => {
    await audited(shown);
    expect(evidenceOf(0)).toEqual([]);
    const r = pick("r1");
    chosen.set(shown, [r]);
    await scope.evidenceMoved(true);
    await vi.waitFor(() => expect(audits()).toBe(2));
    await idle();
    expect(evidenceOf(1)).toEqual([`--evidence=${r.file}`]);
  });

  it("audits again when a chosen run is dropped", async () => {
    chosen.set(shown, [pick("r1")]);
    await audited(shown);
    chosen.delete(shown);
    await scope.evidenceMoved(true);
    await vi.waitFor(() => expect(audits()).toBe(2));
    await idle();
    expect(evidenceOf(1)).toEqual([]);
  });

  it("only marks the folder when the panel is not on show, and the next look audits it", async () => {
    await audited(shown);
    chosen.set(shown, [pick("r1")]);
    await scope.evidenceMoved(false);
    expect(scope.view().busy).toBe(false);
    expect(audits()).toBe(1);
    scope.ensure();
    await vi.waitFor(() => expect(audits()).toBe(2));
  });

  it("only marks a folder that is not the one on show, and audits it once it is shown", async () => {
    await scope.audit(other);
    scope.select(other);
    expect(scope.view().state.kind).toBe("doc");
    scope.select(shown);
    chosen.set(other, [pick("r1")]);
    await scope.evidenceMoved(true);
    expect(audits()).toBe(1);
    scope.select(other);
    expect(scope.view().busy).toBe(false);
    scope.ensure();
    await vi.waitFor(() => expect(audits()).toBe(2));
    await idle();
  });

  it("audits again with none chosen when a newer run matches the tree, and not for the same run", async () => {
    const first = pick("r1");
    newest = first;
    await audited(shown);
    expect(evidenceOf(0)).toEqual([`--evidence=${first.file}`]);

    await scope.evidenceMoved(true);
    expect(scope.view().busy).toBe(false);
    scope.ensure();
    expect(audits()).toBe(1);

    const second = pick("r2");
    newest = second;
    await scope.evidenceMoved(true);
    await vi.waitFor(() => expect(audits()).toBe(2));
    await idle();
    expect(evidenceOf(1)).toEqual([`--evidence=${second.file}`]);
  });

  it("does nothing when none was chosen or kept before and none is now", async () => {
    await audited(shown);
    await scope.evidenceMoved(true);
    expect(scope.view().busy).toBe(false);
    scope.ensure();
    expect(audits()).toBe(1);
  });

  it("does nothing for a folder never audited", async () => {
    expect(scope.view().state.kind).toBe("idle");
    chosen.set(shown, [pick("r1")]);
    newest = pick("r2");
    await scope.evidenceMoved(true);
    expect(audits()).toBe(0);
    expect(scope.view().busy).toBe(false);
  });

  it("does nothing for a folder whose audit is running: that audit takes the evidence", async () => {
    await audited(shown);
    const r = pick("r1");
    chosen.set(shown, [r]);
    const running = scope.audit(shown);
    await scope.evidenceMoved(true);
    await running;
    await idle();
    expect(audits()).toBe(2);
    expect(evidenceOf(1)).toEqual([`--evidence=${r.file}`]);
    scope.ensure();
    expect(audits()).toBe(2);
  });

  it("does not audit twice when an audit begins while it looks for the newest run", async () => {
    newest = pick("r1");
    await audited(shown);
    newest = pick("r2");
    let open!: () => void;
    gate = new Promise((r) => (open = r));
    const moved = scope.evidenceMoved(true);
    const running = scope.audit(shown);
    open();
    await moved;
    await running;
    await idle();
    expect(audits()).toBe(2);
    expect(evidenceOf(1)).toEqual([`--evidence=${newest.file}`]);
  });

  it("keeps an audit that ran the change when none is chosen, but audits again once a run is chosen", async () => {
    await audited(shown, "run");
    expect(cli.audits[0]).toContain("--run");
    newest = pick("r1");
    await scope.evidenceMoved(true);
    expect(scope.view().busy).toBe(false);
    scope.ensure();
    expect(audits()).toBe(1);

    const r = pick("r2");
    chosen.set(shown, [r]);
    await scope.evidenceMoved(true);
    await vi.waitFor(() => expect(audits()).toBe(2));
    await idle();
    expect(cli.audits[1]).not.toContain("--run");
    expect(evidenceOf(1)).toEqual([`--evidence=${r.file}`]);
  });

  it("audits once for two calls that overlap, looking for the newest run once", async () => {
    newest = pick("r1");
    await audited(shown);
    expect(looks).toBe(1);
    newest = pick("r2");
    let open!: () => void;
    gate = new Promise((r) => (open = r));
    const a = scope.evidenceMoved(true);
    const b = scope.evidenceMoved(true);
    open();
    await Promise.all([a, b]);
    await vi.waitFor(() => expect(audits()).toBe(2));
    await idle();
    expect(audits()).toBe(2);
    // One look by the first call, one by the audit it started.
    expect(looks).toBe(3);
  });
});
