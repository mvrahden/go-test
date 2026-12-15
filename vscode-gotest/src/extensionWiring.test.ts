// The file watchers and the activation steps, driven through the functions
// activate wires them with: a watcher or a call that is dropped fails here.

import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import * as os from "node:os";
import * as path from "node:path";

type Handler = (uri: { fsPath: string }) => void;

const h = vi.hoisted(() => ({
  watchers: new Map<string, Record<string, Handler>>(),
  executeCommand: vi.fn(async (..._args: unknown[]) => undefined),
  folder: "/ws",
  writeGitSettings: vi.fn(),
  configChanged: undefined as
    ((e: { affectsConfiguration: unknown }) => void) | undefined,
}));

// Modules read a few vscode values as they load; those get a stand-in, and
// only what the wiring calls is real.
vi.mock("vscode", () => {
  const standIn: unknown = new Proxy(function () {}, {
    get: (_, key) => (key === "then" ? undefined : standIn),
    apply: () => standIn,
    construct: () => standIn as object,
  });
  const on =
    (handlers: Record<string, Handler>, name: string) => (cb: Handler) => {
      handlers[name] = cb;
      return { dispose: () => {} };
    };
  return {
    CodeActionKind: standIn,
    Uri: { file: (p: string) => ({ fsPath: p }) },
    TestRunRequest: class {},
    commands: {
      registerCommand: () => ({ dispose: () => {} }),
      executeCommand: h.executeCommand,
    },
    window: { showErrorMessage: vi.fn() },
    workspace: {
      getConfiguration: () => ({ get: () => undefined }),
      workspaceFolders: [
        { uri: { fsPath: "/ws/a" } },
        { uri: { fsPath: "/ws/b" } },
      ],
      onDidChangeConfiguration: (cb: typeof h.configChanged) => {
        h.configChanged = cb;
        return { dispose: () => {} };
      },
      getWorkspaceFolder: () => ({ uri: { fsPath: h.folder } }),
      createFileSystemWatcher: (pattern: string) => {
        const handlers: Record<string, Handler> = {};
        h.watchers.set(pattern, handlers);
        return {
          onDidChange: on(handlers, "change"),
          onDidCreate: on(handlers, "create"),
          onDidDelete: on(handlers, "delete"),
          dispose: () => {},
        };
      },
    },
  };
});

vi.mock("./cli.js", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./cli.js")>()),
  validateGoBinary: vi.fn(async () => "go"),
  clearBinaryCache: vi.fn(),
}));

vi.mock("./activeFolders.js", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./activeFolders.js")>()),
  writeGitSettings: h.writeGitSettings,
}));

import {
  initializeAsync,
  itemAtPlace,
  setupFileWatchers,
  watchBuildSettings,
} from "./extension.js";
import { ActiveFolders } from "./activeFolders.js";

const REQUIRING =
  "module example.com/app\n\ngo 1.26.0\n\nrequire github.com/mvrahden/go-test v1.38.0\n";
const PLAIN = "module example.com/app\n\ngo 1.26.0\n";
const log = { info: vi.fn(), debug: vi.fn(), warn: vi.fn(), error: vi.fn() };

let dirs: string[] = [];
function folderWith(goMod: string): string {
  const dir = mkdtempSync(path.join(os.tmpdir(), "gotest-wiring-"));
  writeFileSync(path.join(dir, "go.mod"), goMod);
  dirs.push(dir);
  return dir;
}

beforeEach(() => {
  h.watchers.clear();
  h.executeCommand.mockClear();
  h.writeGitSettings.mockClear();
});
afterEach(() => {
  for (const d of dirs) rmSync(d, { recursive: true, force: true });
  dirs = [];
});

describe("the file watchers", () => {
  function wire(active = new ActiveFolders(), scenarioFile = vi.fn()) {
    const controller = { invalidateResults: vi.fn() };
    const discovery = {
      discover: vi.fn(async () => {}),
      discoverPackage: vi.fn(async () => {}),
    };
    const disposables = setupFileWatchers(
      { resolveFileToPackage: () => "example.com/cart" } as never,
      discovery as never,
      { invalidate: () => false, save: () => {} } as never,
      { run: vi.fn() } as never,
      log as never,
      active,
      controller as never,
      undefined,
      scenarioFile,
    );
    return { controller, discovery, disposables, scenarioFile };
  }
  const fire = (pattern: string, event: string, fsPath: string) => {
    const handler = h.watchers.get(pattern)?.[event];
    expect(handler, `${pattern} ${event}`).toBeDefined();
    handler!({ fsPath });
  };

  it.each([
    ["**/*_test.go", "change", "/ws/cart/cart_test.go"],
    ["**/*_test.go", "create", "/ws/cart/cart_test.go"],
    ["**/*_test.go", "delete", "/ws/cart/cart_test.go"],
    ["**/*.go", "change", "/ws/cart/cart.go"],
    ["**/*.go", "create", "/ws/cart/cart.go"],
    ["**/*.go", "delete", "/ws/cart/cart.go"],
  ])("marks the package outdated on a %s %s", (pattern, event, file) => {
    const { controller } = wire();
    fire(pattern, event, file);
    expect(controller.invalidateResults).toHaveBeenCalledWith(
      "example.com/cart",
    );
  });

  it.each([
    ["**/{spec.md,.gotest.yml}", "change", "/ws/specs/cart/spec.md"],
    ["**/{spec.md,.gotest.yml}", "create", "/ws/.gotest.yml"],
    ["**/{spec.md,.gotest.yml}", "delete", "/ws/specs/cart/spec.md"],
    ["**/*_test.go", "change", "/ws/cart/cart_test.go"],
    ["**/*.go", "change", "/ws/cart/cart.go"],
  ])(
    "tells the Scenarios tab of a %s %s, with the file",
    (pattern, event, file) => {
      const { scenarioFile } = wire();
      fire(pattern, event, file);
      expect(scenarioFile).toHaveBeenCalledWith(file);
    },
  );

  it("reads the folder afresh on a .gotest.yml change, not on a spec's", () => {
    const { discovery } = wire();
    fire("**/{spec.md,.gotest.yml}", "change", "/ws/specs/cart/spec.md");
    expect(discovery.discover).not.toHaveBeenCalled();
    fire("**/{spec.md,.gotest.yml}", "change", "/ws/.gotest.yml");
    expect(discovery.discover).toHaveBeenCalledWith("/ws");
  });

  it.each([
    ["gotest.buildTags", ["/ws/b"]],
    ["gotest.testFlags", ["/ws/b"]],
    ["gotest.showCodeLens", []],
  ])("after a change of %s reads %j afresh", (setting, want) => {
    const discover = vi.fn(async () => {});
    const source = vi.fn();
    const scenarios = vi.fn();
    watchBuildSettings({ discover } as never, source, scenarios);
    h.configChanged!({
      affectsConfiguration: (s: string, uri: { fsPath: string }) =>
        s === setting && uri.fsPath === "/ws/b",
    });
    for (const fn of [discover, source, scenarios])
      expect(fn.mock.calls.map((c: unknown[]) => c[0])).toEqual(want);
  });

  it.each(["change", "create", "delete"])(
    "follows a go.mod %s: the folder is activated, its git settings written, the context set and the folder rediscovered",
    async (event) => {
      const dir = folderWith(REQUIRING);
      h.folder = dir;
      const { discovery, disposables } = wire();
      try {
        fire("**/{go.mod,go.work}", event, path.join(dir, "go.mod"));
        await vi.waitFor(() =>
          expect(discovery.discover).toHaveBeenCalledWith(dir),
        );
        expect(h.writeGitSettings).toHaveBeenCalledWith(dir, log);
        expect(h.executeCommand).toHaveBeenCalledWith(
          "setContext",
          "gotest.active",
          true,
        );
      } finally {
        for (const d of disposables) d.dispose();
        h.folder = "/ws";
      }
    },
  );
});

describe("activation", () => {
  function deps(folders: string[], active: ActiveFolders) {
    const subscriptions: { dispose(): void }[] = [];
    return {
      subscriptions,
      deps: {
        workspaceFolders: folders.map((f) => ({ uri: { fsPath: f } })),
        outputChannel: log,
        discoveryService: { discover: vi.fn(async () => {}) },
        coverageStore: { load: async () => {}, size: 0 },
        testResultStore: { load: async () => {} },
        controller: {},
        cache: { packages: [] },
        runRegistry: {
          load: async () => {},
          sweepStale: () => [],
          sweep: () => {},
          save: async () => {},
        },
        processRegistry: { load: async () => {}, inheritedSize: 0 },
        context: { subscriptions },
        snapshotStore: { load: async () => {}, get: () => undefined },
        panelHost: { load: async () => {} },
        active,
      } as never,
    };
  }

  it("writes git settings in the folders that use gotest only, and sets the context", async () => {
    const using = folderWith(REQUIRING);
    const plain = folderWith(PLAIN);
    const { deps: d, subscriptions } = deps(
      [using, plain],
      new ActiveFolders(),
    );
    try {
      await initializeAsync(d);
      expect(h.writeGitSettings.mock.calls.map((c) => c[0])).toEqual([using]);
      expect(h.executeCommand).toHaveBeenCalledWith(
        "setContext",
        "gotest.active",
        true,
      );
    } finally {
      for (const s of subscriptions) s.dispose();
    }
  });

  it("leaves the context off and writes nothing where no folder uses gotest", async () => {
    const plain = folderWith(PLAIN);
    const { deps: d, subscriptions } = deps([plain], new ActiveFolders());
    try {
      await initializeAsync(d);
      expect(h.writeGitSettings).not.toHaveBeenCalled();
      expect(h.executeCommand).toHaveBeenCalledWith(
        "setContext",
        "gotest.active",
        false,
      );
    } finally {
      for (const s of subscriptions) s.dispose();
    }
  });
});

describe("the Test Explorer item at a scenario's place", () => {
  type Item = {
    id: string;
    uri?: { fsPath: string };
    range?: { start: { line: number }; end: { line: number } };
    children: { forEach(fn: (i: Item) => void): void };
  };
  const at = (line: number) => ({ start: { line }, end: { line } });
  const item = (
    id: string,
    file: string | undefined,
    line: number | undefined,
    kids: Item[] = [],
  ): Item => ({
    id,
    uri: file ? { fsPath: file } : undefined,
    range: line === undefined ? undefined : at(line),
    children: { forEach: (fn) => kids.forEach(fn) },
  });
  const roots = [
    item("m/a", undefined, undefined, [
      item("m/a/S", "/ws/a/s_test.go", 4, [
        item("m/a/S/TestPay", "/ws/a/s_test.go", 9, [
          item("m/a/S/TestPay/when", "/ws/a/s_test.go", 11, [
            item("m/a/S/TestPay/when/it", "/ws/a/s_test.go", 12),
          ]),
        ]),
      ]),
    ]),
  ];
  const tree = { forEach: (fn: (i: Item) => void) => roots.forEach(fn) };

  it("is the item whose discovered range holds the place's line, in the place's file", () => {
    expect(itemAtPlace(tree as never, "/ws/a/s_test.go", 13)).toBe(
      "m/a/S/TestPay/when/it",
    );
    expect(itemAtPlace(tree as never, "/ws/a/s_test.go", 12)).toBe(
      "m/a/S/TestPay/when",
    );
  });

  it("is none for a line or a file discovery does not know", () => {
    expect(itemAtPlace(tree as never, "/ws/a/s_test.go", 40)).toBeUndefined();
    expect(itemAtPlace(tree as never, "/ws/b/s_test.go", 13)).toBeUndefined();
  });
});
