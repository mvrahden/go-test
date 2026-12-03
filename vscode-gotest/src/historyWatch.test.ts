import { describe, it, expect, vi, afterEach } from "vitest";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import * as path from "node:path";
import { HistoryWatch, type WatchFn } from "./historyWatch.js";

// fakeWatch records each watch; fire sends an event to the open one of dir.
function fakeWatch() {
  const open = new Map<
    string,
    { onEvent: (n?: string) => void; onError: () => void }
  >();
  const watched: string[] = [];
  const watch: WatchFn = (dir, onEvent, onError) => {
    watched.push(dir);
    open.set(dir, { onEvent, onError });
    return { close: () => open.delete(dir) };
  };
  return {
    watch,
    watched,
    open,
    fire: (dir: string, name?: string) => open.get(dir)?.onEvent(name),
    fail: (dir: string) => open.get(dir)?.onError(),
  };
}

// Joined, so the paths the watch walks up to match on Windows too.
const root = path.join("/", "cache");
const key = path.join(root, "runs", "abc");
const history = path.join(key, "history");

describe("HistoryWatch", () => {
  afterEach(() => vi.useRealTimers());

  it("calls once a burst of record writes settles", () => {
    vi.useFakeTimers();
    const f = fakeWatch();
    const seen: number[] = [];
    new HistoryWatch(history, (at) => seen.push(at), {
      watch: f.watch,
      exists: () => true,
      debounceMs: 100,
    });
    expect(f.watched).toEqual([history]);
    f.fire(history, ".tmp-123");
    vi.advanceTimersByTime(200);
    expect(seen).toEqual([]);
    f.fire(history, "a.json");
    vi.advanceTimersByTime(50);
    f.fire(history, "b.json");
    vi.advanceTimersByTime(99);
    expect(seen).toHaveLength(0);
    vi.advanceTimersByTime(1);
    expect(seen).toHaveLength(1);
  });

  it("watches the nearest existing ancestor and moves down as the history appears", () => {
    vi.useFakeTimers();
    const f = fakeWatch();
    const dirs = new Set([root]);
    let calls = 0;
    new HistoryWatch(history, () => calls++, {
      watch: f.watch,
      exists: (p) => dirs.has(p),
      debounceMs: 10,
    });
    expect(f.watched).toEqual([root]);
    // Another entry of the cache root moves nothing.
    f.fire(root, "overlays");
    dirs.add(path.join(root, "runs"));
    f.fire(root, "runs");
    expect(f.watched).toEqual([root, path.join(root, "runs")]);
    expect(f.open.has(root)).toBe(false);
    dirs.add(key);
    dirs.add(history);
    f.fire(path.join(root, "runs"), "abc");
    expect(f.watched.at(-1)).toBe(history);
    vi.advanceTimersByTime(10);
    expect(calls).toBe(1);
  });

  it("watches nothing without an existing ancestor up to the cache root", () => {
    const f = fakeWatch();
    const w = new HistoryWatch(history, () => {}, {
      watch: f.watch,
      exists: (p) => p === path.dirname(root),
    });
    expect(f.watched).toEqual([]);
    expect(w.watching).toBeUndefined();
  });

  it("moves up when the history is removed, and calls", () => {
    vi.useFakeTimers();
    const f = fakeWatch();
    const dirs = new Set([root, key, history]);
    let calls = 0;
    new HistoryWatch(history, () => calls++, {
      watch: f.watch,
      exists: (p) => dirs.has(p),
      debounceMs: 10,
    });
    dirs.delete(history);
    f.fire(history, "history");
    expect(f.watched.at(-1)).toBe(key);
    vi.advanceTimersByTime(10);
    expect(calls).toBe(1);
  });

  it("drops a broken watch and calls, so the next listing watches again", () => {
    vi.useFakeTimers();
    const f = fakeWatch();
    let calls = 0;
    const w = new HistoryWatch(history, () => calls++, {
      watch: f.watch,
      exists: () => true,
      debounceMs: 10,
    });
    f.fail(history);
    expect(f.open.size).toBe(0);
    vi.advanceTimersByTime(10);
    expect(calls).toBe(1);
    w.sync();
    expect(f.open.has(history)).toBe(true);
  });

  it("closes its watch and calls no more once disposed", () => {
    vi.useFakeTimers();
    const f = fakeWatch();
    let calls = 0;
    const w = new HistoryWatch(history, () => calls++, {
      watch: f.watch,
      exists: () => true,
      debounceMs: 10,
    });
    const listener = f.open.get(history)!;
    listener.onEvent("a.json");
    w.dispose();
    expect(f.open.size).toBe(0);
    listener.onEvent("b.json");
    vi.advanceTimersByTime(100);
    expect(calls).toBe(0);
  });

  it("sees a record renamed into a history created after the watch", async () => {
    const cache = mkdtempSync(path.join(tmpdir(), "gotest-history-watch-"));
    const dir = path.join(cache, "runs", "abc", "history");
    let calls = 0;
    const w = new HistoryWatch(dir, () => calls++, { debounceMs: 50 });
    try {
      expect(w.watching).toBe(cache);
      mkdirSync(path.join(cache, "runs"));
      await vi.waitFor(() => expect(w.watching).toBe(path.join(cache, "runs")));
      mkdirSync(dir, { recursive: true });
      await vi.waitFor(() => expect(w.watching).toBe(dir), { timeout: 5000 });
      await vi.waitFor(() => expect(calls).toBeGreaterThan(0), {
        timeout: 5000,
      });
      // Let the creation's events settle; a platform may send more than one.
      await new Promise((r) => setTimeout(r, 200));
      const before = calls;
      writeFileSync(
        path.join(dir, "20261203T000000.000000000Z-1-aa.json"),
        "{}",
      );
      await vi.waitFor(() => expect(calls).toBeGreaterThan(before), {
        timeout: 5000,
      });
    } finally {
      w.dispose();
      rmSync(cache, { recursive: true, force: true });
    }
  });
});
