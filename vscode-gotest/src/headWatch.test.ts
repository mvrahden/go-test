import { describe, it, expect, vi, afterEach } from "vitest";
import { mkdtempSync, realpathSync, rmSync } from "node:fs";
import { execFileSync } from "node:child_process";
import { tmpdir } from "node:os";
import * as path from "node:path";
import { gitDir, HeadWatch, HeadWatches } from "./headWatch.js";
import type { WatchFn } from "./historyWatch.js";

// fakeWatch records each watch; fire sends an event to the open one of dir.
function fakeWatch() {
  const open = new Map<string, (n?: string) => void>();
  const watched: string[] = [];
  const watch: WatchFn = (dir, onEvent) => {
    watched.push(dir);
    open.set(dir, onEvent);
    return { close: () => open.delete(dir) };
  };
  return {
    watch,
    watched,
    open,
    fire: (dir: string, name?: string) => open.get(dir)?.(name),
  };
}

const git = path.join("/", "repo", ".git");
const logs = path.join(git, "logs");

describe("HeadWatch", () => {
  afterEach(() => vi.useRealTimers());

  it("watches the git directory and its logs, those that exist", () => {
    const both = fakeWatch();
    new HeadWatch(git, () => {}, { watch: both.watch, exists: () => true });
    expect(both.watched).toEqual([git, logs]);
    const noLogs = fakeWatch();
    new HeadWatch(git, () => {}, {
      watch: noLogs.watch,
      exists: (p) => p === git,
    });
    expect(noLogs.watched).toEqual([git]);
  });

  it("calls once a burst of HEAD events settles", () => {
    vi.useFakeTimers();
    const f = fakeWatch();
    let calls = 0;
    new HeadWatch(git, () => calls++, {
      watch: f.watch,
      exists: () => true,
      debounceMs: 100,
    });
    f.fire(git, "HEAD");
    vi.advanceTimersByTime(50);
    f.fire(logs, "HEAD");
    vi.advanceTimersByTime(99);
    expect(calls).toBe(0);
    vi.advanceTimersByTime(1);
    expect(calls).toBe(1);
  });

  it("ignores other names and takes an event without a name as a change", () => {
    vi.useFakeTimers();
    const f = fakeWatch();
    let calls = 0;
    new HeadWatch(git, () => calls++, {
      watch: f.watch,
      exists: () => true,
      debounceMs: 10,
    });
    for (const name of ["index", "HEAD.lock", "ORIG_HEAD", "FETCH_HEAD"])
      f.fire(git, name);
    vi.advanceTimersByTime(100);
    expect(calls).toBe(0);
    f.fire(git);
    vi.advanceTimersByTime(10);
    expect(calls).toBe(1);
  });

  it("closes its watches and calls no more once disposed", () => {
    vi.useFakeTimers();
    const f = fakeWatch();
    let calls = 0;
    const w = new HeadWatch(git, () => calls++, {
      watch: f.watch,
      exists: () => true,
      debounceMs: 10,
    });
    const listener = f.open.get(git)!;
    listener("HEAD");
    w.dispose();
    expect(f.open.size).toBe(0);
    listener("HEAD");
    vi.advanceTimersByTime(100);
    expect(calls).toBe(0);
  });
});

// resolver answers each folder's git dir when the test says so.
function resolver() {
  const waiting = new Map<string, (dir: string | undefined) => void>();
  const asked: string[] = [];
  const gitDir = (folder: string) =>
    new Promise<string | undefined>((resolve) => {
      asked.push(folder);
      waiting.set(folder, resolve);
    });
  const answer = async (folder: string, dir: string | undefined) => {
    waiting.get(folder)!(dir);
    waiting.delete(folder);
    await Promise.resolve();
  };
  return { gitDir, asked, answer };
}

describe("HeadWatches", () => {
  afterEach(() => vi.useRealTimers());

  it("watches each folder named and tells which one moved", async () => {
    vi.useFakeTimers();
    const f = fakeWatch();
    const r = resolver();
    const moved: string[] = [];
    const ws = new HeadWatches((folder) => moved.push(folder), {
      watch: f.watch,
      exists: (p) => !p.endsWith("logs"),
      debounceMs: 10,
      gitDir: r.gitDir,
    });
    ws.sync(["/a", "/b"]);
    await r.answer("/a", "/a/.git");
    await r.answer("/b", "/b/.git");
    expect(f.watched).toEqual(["/a/.git", "/b/.git"]);
    f.fire("/b/.git", "HEAD");
    vi.advanceTimersByTime(10);
    expect(moved).toEqual(["/b"]);
    ws.dispose();
    expect(f.open.size).toBe(0);
  });

  it("watches no folder outside a repository and asks again on a later sync", async () => {
    const f = fakeWatch();
    const r = resolver();
    const ws = new HeadWatches(() => {}, {
      watch: f.watch,
      exists: () => true,
      gitDir: r.gitDir,
    });
    ws.sync(["/plain"]);
    await r.answer("/plain", undefined);
    expect(f.watched).toEqual([]);
    ws.sync(["/plain"]);
    expect(r.asked).toEqual(["/plain", "/plain"]);
    await r.answer("/plain", "/plain/.git");
    expect(f.open.has("/plain/.git")).toBe(true);
  });

  it("lets go of a folder a later sync leaves out, even one whose git directory was still being found", async () => {
    const f = fakeWatch();
    const r = resolver();
    const ws = new HeadWatches(() => {}, {
      watch: f.watch,
      exists: (p) => !p.endsWith("logs"),
      gitDir: r.gitDir,
    });
    ws.sync(["/a", "/b"]);
    await r.answer("/a", "/a/.git");
    expect(f.open.has("/a/.git")).toBe(true);
    ws.sync([]);
    expect(f.open.has("/a/.git")).toBe(false);
    await r.answer("/b", "/b/.git");
    expect(f.watched).toEqual(["/a/.git"]);
  });
});

describe("gitDir", () => {
  let dir = "";
  afterEach(() => {
    if (dir) rmSync(dir, { recursive: true, force: true });
    dir = "";
  });

  it("names a repository's git directory", async () => {
    // git names the long path where Windows' temp directory is a short one.
    dir = realpathSync.native(mkdtempSync(path.join(tmpdir(), "gotest-head-")));
    execFileSync("git", ["init", "-q"], { cwd: dir });
    const found = await gitDir(dir);
    // git writes forward slashes on Windows too.
    expect(realpathSync.native(found!)).toBe(path.join(dir, ".git"));
  });

  it("names none for a folder outside a repository", async () => {
    dir = mkdtempSync(path.join(tmpdir(), "gotest-head-"));
    expect(await gitDir(dir)).toBeUndefined();
  });
});
