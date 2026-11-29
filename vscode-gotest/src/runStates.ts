import type * as vscode from "vscode";

// What a run last showed on an item: started and enqueued are both running.
export type Shown = "running" | "passed" | "failed" | "skipped";

const SHOWN: Record<string, Shown> = {
  started: "running",
  enqueued: "running",
  passed: "passed",
  failed: "failed",
  errored: "failed",
  skipped: "skipped",
};

// A terminal state's rank: the Test Explorer replaces one by no state that
// is not terminal and by no terminal state of lower rank.
const RANK: Record<string, number> = {
  passed: 0,
  skipped: 1,
  failed: 2,
  errored: 3,
};

// The last call the Test Explorer applied on each item of a tracked run.
const states = new WeakMap<object, Map<string, string>>();

// tracked wraps a run so shownIn can say what it showed on each item. The
// TestRun API has no read side, and a folder's state is derived from what its
// children show now, not from what was stored of them. Every call reaches
// the run; one the Test Explorer would not apply is not recorded.
export function tracked(run: vscode.TestRun): vscode.TestRun {
  const shown = new Map<string, string>();
  const proxy = new Proxy(run, {
    get(target, key, receiver) {
      const value = Reflect.get(target, key, receiver);
      if (typeof value !== "function") return value;
      if (typeof key !== "string" || !SHOWN[key]) return value.bind(target);
      return (item: vscode.TestItem, ...rest: unknown[]) => {
        const held = RANK[shown.get(item.id) ?? ""];
        const rank = RANK[key];
        if (held === undefined || (rank !== undefined && rank >= held)) {
          shown.set(item.id, key);
        }
        return value.call(target, item, ...rest);
      };
    },
  });
  states.set(proxy, shown);
  return proxy;
}

// shownIn is what the run shows on an item; undefined for an item the
// run never touched, and for every item of a run that is not tracked.
export function shownIn(run: vscode.TestRun, id: string): Shown | undefined {
  const held = states.get(run)?.get(id);
  return held === undefined ? undefined : SHOWN[held];
}
