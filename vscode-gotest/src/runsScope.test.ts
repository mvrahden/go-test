import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import * as path from "node:path";
import type { WatchFn } from "./historyWatch.js";

const { cli } = vi.hoisted(() => ({
  // The document `gotest runs --format=json` prints, by folder, and how
  // often each folder was listed.
  cli: { docs: new Map<string, string>(), listed: new Map<string, number>() },
}));

vi.mock("vscode", () => ({
  Uri: { file: (p: string) => ({ fsPath: p }) },
  workspace: {
    getConfiguration: () => ({ get: (_k: string, d?: unknown) => d }),
  },
  window: {},
}));

vi.mock("./cli.js", () => ({
  RUNS_COMMAND: "runs",
  RUNS_CLI_VERSION: "v1.0.0",
  folderCapabilities: async () => ({ json: true, commands: ["runs"] }),
  // The CLI prints the folder's document from a file, so each listing
  // is a real child.
  buildCliCommand: async (_args: string[], folder: string) => {
    cli.listed.set(folder, (cli.listed.get(folder) ?? 0) + 1);
    return {
      bin: process.execPath,
      args: [
        "-e",
        "process.stdout.write(require('fs').readFileSync(process.argv[1], 'utf8'))",
        cli.docs.get(folder)!,
      ],
    };
  },
  offerCliUpgrade: () => false,
  pinnedBelow: async () => undefined,
  cliPackagePath: () => "github.com/mvrahden/go-test/cmd/gotest",
  stripGoRunExitEcho: (s: string) => s,
}));

import { RunsScope } from "./runsScope.js";

// fakeWatch hands out watches that fire on demand.
function fakeWatch() {
  const open = new Map<string, (name?: string) => void>();
  const watch: WatchFn = (dir, onEvent) => {
    open.set(dir, onEvent);
    return { close: () => open.delete(dir) };
  };
  return { watch, open };
}

const log = {
  info: () => {},
  warn: () => {},
  error: () => {},
  debug: () => {},
  trace: () => {},
} as never;

const evidence = { onChange: () => {}, list: () => [] } as never;

describe("RunsScope watching the run records", () => {
  let tmp: string;
  let shown: string;
  let hidden: string;
  let folders: string[];
  let told: [string, string[] | undefined][];
  let scope: RunsScope | undefined;
  const fake = fakeWatch();
  const history = (f: string) => path.join(f, "cache", "history");

  const document = (
    folder: string,
    withHistory: boolean,
    ids: string[] = [],
  ) => {
    const file = path.join(tmp, `${path.basename(folder)}.json`);
    writeFileSync(
      file,
      JSON.stringify({
        version: "v1",
        ...(withHistory ? { historyDir: history(folder) } : {}),
        dir: folder,
        runs: ids.map((id) => ({
          id,
          recorded: "2026-12-13T10:00:00Z",
          manifest: { args: [] },
          result: { exitCode: 0, packages: {} },
          failed: [],
          packages: { total: 0, current: 0, stale: 0, unknown: 0 },
        })),
      }),
    );
    cli.docs.set(folder, file);
  };

  const listed = (f: string) => cli.listed.get(f) ?? 0;

  beforeEach(() => {
    tmp = mkdtempSync(path.join(tmpdir(), "gotest-runs-scope-"));
    shown = path.join(tmp, "shown");
    hidden = path.join(tmp, "hidden");
    mkdirSync(shown);
    mkdirSync(hidden);
    folders = [shown, hidden];
    told = [];
    cli.listed.clear();
    fake.open.clear();
    scope = new RunsScope({
      log,
      folders: () => folders,
      evidence,
      openStream: async () => {},
      changed: () => {},
      listed: (folder, _doc, fresh) =>
        told.push([folder, fresh?.map((r) => r.id)]),
      watch: { watch: fake.watch, exists: () => true, debounceMs: 5 },
    });
  });

  afterEach(() => {
    scope?.dispose();
    rmSync(tmp, { recursive: true, force: true });
  });

  it("lists the shown folder again once a record is written there", async () => {
    document(shown, true);
    await scope!.refresh(shown);
    expect(listed(shown)).toBe(1);
    expect([...fake.open.keys()]).toEqual([history(shown)]);
    fake.open.get(history(shown))!("20261203T000000.000000000Z-1-aa.json");
    await vi.waitFor(() => expect(listed(shown)).toBe(2));
    // Its child has exited: Windows removes no directory a process runs in.
    await scope!.listed(shown);
    // The listing keeps the one watch.
    expect(fake.open.size).toBe(1);
  });

  it("lists a folder not on show too once a record is written there: the other tabs follow it", async () => {
    document(shown, true);
    document(hidden, true);
    await scope!.refresh(hidden);
    expect(listed(hidden)).toBe(1);
    fake.open.get(history(hidden))!("a.json");
    await vi.waitFor(() => expect(listed(hidden)).toBe(2));
    await scope!.listed(hidden);
  });

  it("tells each listing which records it found that the one before lacked, and nothing of the first", async () => {
    document(shown, true, ["a"]);
    await scope!.refresh(shown);
    expect(told).toEqual([[shown, undefined]]);
    document(shown, true, ["b", "a"]);
    fake.open.get(history(shown))!("b.json");
    await vi.waitFor(() => expect(told).toHaveLength(2));
    expect(told[1]).toEqual([shown, ["b"]]);
    await scope!.listed(shown);
  });

  it("follows every folder from the start, and lets go of one that left", async () => {
    document(shown, true);
    document(hidden, true);
    scope!.follow();
    await vi.waitFor(() =>
      expect([...fake.open.keys()].sort()).toEqual(
        [history(hidden), history(shown)].sort(),
      ),
    );
    await scope!.listed(shown);
    await scope!.listed(hidden);
    folders = [shown];
    scope!.follow();
    expect([...fake.open.keys()]).toEqual([history(shown)]);
    // Following again lists nothing anew.
    expect(listed(shown)).toBe(1);
  });

  it("watches nothing when the CLI names no history directory", async () => {
    document(shown, false);
    await scope!.refresh(shown);
    expect(listed(shown)).toBe(1);
    expect(fake.open.size).toBe(0);
  });

  it("stops watching once disposed", async () => {
    document(shown, true);
    await scope!.refresh(shown);
    const fire = fake.open.get(history(shown))!;
    scope!.dispose();
    expect(fake.open.size).toBe(0);
    fire("a.json");
    await new Promise((r) => setTimeout(r, 50));
    expect(listed(shown)).toBe(1);
  });
});
