// What a Stop leaves in the Test Explorer and in the result store: a package
// whose process ended by itself before the stop keeps its failure, through a
// reload too, and a package the stop cut off is taken back.
//
// Driven against the real CLI, with only the editor stubbed.

import { describe, it, expect, beforeAll, afterAll, vi } from "vitest";
import { existsSync, writeFileSync, mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import * as path from "node:path";

const state = vi.hoisted(() => ({
  workspaceDir: "",
  cliPath: "",
  autoRefresh: true,
  panels: [] as { webview: { html: string; cspSource: string } }[],
  controllers: [] as unknown[],
  config: {} as Record<string, unknown>,
}));

vi.mock("vscode", async () => {
  const { buildVscodeStub } = await import("./vscodeStub.js");
  return buildVscodeStub(state as never);
});

import { DiscoveryCache, DiscoveryService } from "../../src/discovery.js";
import { GoTestController } from "../../src/testController.js";
import { TestResultStore } from "../../src/testResultStore.js";
import { executeBatch } from "../../src/batchRunner.js";
import { restoreStoredResults } from "../../src/runnerUtils.js";
import { tracked } from "../../src/runStates.js";
import { createRecordingChannel } from "./vscodeStub.js";
import { FakeTestController, FakeTestRun } from "./vscodeTestApi.js";

const extensionDir = path.resolve(__dirname, "..", "..");
const repoRoot = path.resolve(extensionDir, "..");
const fixtureDir = path.join(extensionDir, "testdata", "stopkeeps");
const DIED = "gotest.stopkeeps/died";
const WAITS = "gotest.stopkeeps/waits";
const QUITS = `${DIED}/DiedTestSuite/TestBQuits`;

const listeners: (() => void)[] = [];
const token = {
  isCancellationRequested: false,
  onCancellationRequested(fn: () => void) {
    listeners.push(fn);
    return { dispose() {} };
  },
};
function cancel(): void {
  token.isCancellationRequested = true;
  for (const fn of listeners) fn();
}

let cache: DiscoveryCache;
let controller: GoTestController;
let store: TestResultStore;
let recorder: ReturnType<typeof createRecordingChannel>;
let savedGoWork: string | undefined;
let tmp = "";
// What the stopped run showed.
let shown: FakeTestRun;

function newController(): GoTestController {
  const c = new GoTestController(
    cache,
    store,
    recorder.channel as never,
    async () => {},
    async () => {},
    async () => {},
    async () => {},
  );
  c.rebuild();
  return c;
}

// stopOnceDiedFailed asks for the stop when the package that ends by itself
// shows failed and the other one waits.
async function stopOnceDiedFailed(keep: string): Promise<void> {
  const waiting = path.join(keep, "waiting");
  for (const until = Date.now() + 120_000; Date.now() < until;) {
    if (shown.verdicts.get(DIED) === "failed" && existsSync(waiting)) {
      cancel();
      return;
    }
    await new Promise((r) => setTimeout(r, 50));
  }
  cancel();
  throw new Error(
    `the run never got to the stop: ${JSON.stringify([...shown.verdicts])}`,
  );
}

beforeAll(async () => {
  tmp = mkdtempSync(path.join(tmpdir(), "gotest-stopkeeps-"));
  const workFile = path.join(tmp, "stopkeeps.work");
  writeFileSync(
    workFile,
    `go 1.26.0\n\nuse (\n\t${repoRoot}\n\t${fixtureDir}\n)\n`,
    "utf-8",
  );
  savedGoWork = process.env.GOWORK;
  process.env.GOWORK = workFile;

  state.workspaceDir = fixtureDir;
  state.cliPath = "";
  state.config = {};

  recorder = createRecordingChannel();
  cache = new DiscoveryCache();
  await new DiscoveryService(cache, recorder.channel as never).discover(
    fixtureDir,
  );
  store = new TestResultStore(undefined);
  controller = newController();

  const keep = mkdtempSync(path.join(tmp, "keep-"));
  shown = new FakeTestRun();
  const pkgInfos = [DIED, WAITS].map((importPath) => {
    const item = controller.findItem(importPath);
    expect(item, `no test item for ${importPath}`).toBeDefined();
    return {
      importPath,
      items: [item!] as never,
      dir: path.join(fixtureDir, path.basename(importPath)),
    };
  });
  await Promise.all([
    executeBatch({
      pkgInfos,
      filter: undefined,
      workspaceDir: fixtureDir,
      testFlags: ["--agent=false"],
      run: tracked(shown as never),
      token: token as never,
      controller,
      outputChannel: recorder.channel as never,
      label: "stopkeeps",
      env: { STOPKEEPS_DIR: keep },
    }),
    stopOnceDiedFailed(keep),
  ]);
}, 600_000);

afterAll(() => {
  if (savedGoWork === undefined) delete process.env.GOWORK;
  else process.env.GOWORK = savedGoWork;
  controller?.dispose();
  if (tmp) rmSync(tmp, { recursive: true, force: true });
});

describe("a stop after a package died", () => {
  it("keeps the package that died failed through the stop, and takes back the one the stop cut off", () => {
    expect(shown.verdicts.get(DIED)).toBe("failed");
    expect(store.get(DIED)?.status).toBe("fail");
    expect(shown.verdicts.get(QUITS)).toBe("errored");
    expect(store.get(QUITS)?.status).toBe("errored");
    expect(shown.verdicts.get(`${DIED}/DiedTestSuite/TestAFine`)).toBe(
      "passed",
    );
    expect(shown.verdicts.get(WAITS)).toBe("skipped");
    expect(store.get(WAITS)).toBeUndefined();
  });

  it("shows the same after a reload", () => {
    const again = newController();
    try {
      restoreStoredResults(again, store);
      const run = (state.controllers.at(-1) as FakeTestController).runs.at(-1);
      expect(run?.verdicts.get(DIED)).toBe("failed");
      expect(run?.verdicts.get(QUITS)).toBe("errored");
      expect(run?.verdicts.get(WAITS)).toBeUndefined();
    } finally {
      again.dispose();
    }
  });
});
