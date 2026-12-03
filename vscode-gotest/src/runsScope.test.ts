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
  let showing: boolean;
  let scope: RunsScope | undefined;
  const fake = fakeWatch();
  const history = (f: string) => path.join(f, "cache", "history");

  const document = (folder: string, withHistory: boolean) => {
    const file = path.join(tmp, `${path.basename(folder)}.json`);
    writeFileSync(
      file,
      JSON.stringify({
        version: "v1",
        ...(withHistory ? { historyDir: history(folder) } : {}),
        dir: folder,
        runs: [],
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
    showing = true;
    cli.listed.clear();
    fake.open.clear();
    scope = new RunsScope({
      log,
      folders: () => [shown, hidden],
      evidence,
      openStream: async () => {},
      changed: () => {},
      showing: () => showing,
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

  it("only marks a folder not on show stale", async () => {
    document(shown, true);
    document(hidden, true);
    await scope!.refresh(hidden);
    expect(listed(hidden)).toBe(1);
    fake.open.get(history(hidden))!("a.json");
    await new Promise((r) => setTimeout(r, 50));
    expect(listed(hidden)).toBe(1);
    // It is listed again when asked for.
    await scope!.listed(hidden);
    expect(listed(hidden)).toBe(2);
  });

  it("marks the shown folder stale while the Runs tab is not on show", async () => {
    document(shown, true);
    await scope!.refresh(shown);
    showing = false;
    fake.open.get(history(shown))!("a.json");
    await new Promise((r) => setTimeout(r, 50));
    expect(listed(shown)).toBe(1);
    scope!.ensure();
    await vi.waitFor(() => expect(listed(shown)).toBe(2));
    await scope!.listed(shown);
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
