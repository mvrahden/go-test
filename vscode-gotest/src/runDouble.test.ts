import { describe, it, expect } from "vitest";
import {
  FakeTestItem,
  FakeTestRun,
} from "../test/integration/vscodeTestApi.js";

describe("the run double", () => {
  const item = new FakeTestItem("p/S/T", "T");
  it("keeps failed when passed is reported after it", () => {
    const run = new FakeTestRun();
    run.failed(item, "boom");
    run.passed(item);
    expect(run.verdicts.get(item.id)).toBe("failed");
  });
  it("keeps a terminal verdict when started or enqueued follows", () => {
    const run = new FakeTestRun();
    run.passed(item);
    run.started(item);
    run.enqueued(item);
    expect(run.verdicts.get(item.id)).toBe("passed");
  });
  it("lets a higher terminal verdict replace a lower one", () => {
    const run = new FakeTestRun();
    run.passed(item);
    run.skipped(item);
    run.failed(item, "a");
    run.errored(item, "b");
    expect(run.verdicts.get(item.id)).toBe("errored");
    expect(run.messages.get(item.id)).toEqual(["a", "b"]);
  });
  it("still moves from started to any verdict", () => {
    const run = new FakeTestRun();
    run.started(item);
    run.passed(item);
    expect(run.verdicts.get(item.id)).toBe("passed");
  });
});

describe("what the run double paints", () => {
  function family(...children: string[]) {
    const parent = new FakeTestItem("p", "p");
    const kids = children.map((name) => new FakeTestItem(`p/${name}`, name));
    for (const kid of kids) parent.children.add(kid);
    return { parent, kids };
  }

  it("a parent said skipped over a passed child is passed", () => {
    const run = new FakeTestRun();
    const { parent, kids } = family("a");
    run.skipped(parent);
    run.passed(kids[0]);
    expect(run.painted(parent)).toBe("passed");
  });
  it("a parent takes its worst child", () => {
    const run = new FakeTestRun();
    const { parent, kids } = family("a", "b");
    run.passed(parent);
    run.failed(kids[0], "a");
    run.errored(kids[1], "b");
    expect(run.painted(parent)).toBe("errored");
  });
  it("a parent nothing was said of over a skipped child is skipped", () => {
    const run = new FakeTestRun();
    const { parent, kids } = family("a");
    run.skipped(kids[0]);
    expect(run.painted(parent)).toBe("skipped");
  });
  it("an item nothing was said of or below is unset", () => {
    const run = new FakeTestRun();
    const { parent } = family("a");
    expect(run.painted(parent)).toBeUndefined();
  });
  it("a running child outranks a failed one", () => {
    const run = new FakeTestRun();
    const { parent, kids } = family("a", "b");
    run.started(kids[0]);
    run.failed(kids[1], "b");
    expect(run.painted(parent)).toBe("started");
  });
});
