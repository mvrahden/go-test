import { describe, it, expect, vi } from "vitest";
import type * as vscode from "vscode";
import { shownIn, tracked } from "./runStates.js";

function rawRun() {
  return {
    started: vi.fn(),
    enqueued: vi.fn(),
    passed: vi.fn(),
    failed: vi.fn(),
    errored: vi.fn(),
    skipped: vi.fn(),
  };
}

const item = { id: "p/S/T" } as vscode.TestItem;

describe("a tracked run", () => {
  it("keeps failed when skipped or started follows", () => {
    const raw = rawRun();
    const run = tracked(raw as unknown as vscode.TestRun);
    run.failed(item, []);
    run.skipped(item);
    run.started(item);
    expect(shownIn(run, "p/S/T")).toBe("failed");
    expect(raw.skipped).toHaveBeenCalledTimes(1);
    expect(raw.started).toHaveBeenCalledTimes(1);
  });

  it("keeps skipped when passed follows", () => {
    const run = tracked(rawRun() as unknown as vscode.TestRun);
    run.skipped(item);
    run.passed(item);
    expect(shownIn(run, "p/S/T")).toBe("skipped");
  });

  it("lets skipped replace passed, and failed replace skipped", () => {
    const run = tracked(rawRun() as unknown as vscode.TestRun);
    run.passed(item);
    run.skipped(item);
    expect(shownIn(run, "p/S/T")).toBe("skipped");
    run.failed(item, []);
    expect(shownIn(run, "p/S/T")).toBe("failed");
  });

  it("moves from running to any state", () => {
    const run = tracked(rawRun() as unknown as vscode.TestRun);
    run.started(item);
    run.passed(item);
    expect(shownIn(run, "p/S/T")).toBe("passed");
    const other = { id: "p/S/U" } as vscode.TestItem;
    run.enqueued(other);
    run.skipped(other);
    expect(shownIn(run, "p/S/U")).toBe("skipped");
  });

  it("says nothing of a run that is not tracked", () => {
    const raw = rawRun() as unknown as vscode.TestRun;
    expect(shownIn(raw, "p/S/T")).toBeUndefined();
  });
});
