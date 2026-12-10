import { describe, it, expect } from "vitest";
import {
  LiveRuns,
  RunProgress,
  LeafCounter,
  countEvent,
  elapsedText,
  tallyText,
  type Tally,
} from "./liveProgress.js";
import type { TestEvent } from "./outputParser.js";

const ev = (e: Partial<TestEvent>) =>
  ({ Time: "", Package: "m/a", ...e }) as TestEvent;

const S = "TestSTestSuite";
const M = `${S}/TestM`;
const W = `${M}/when_x`;

// tally counts events through one counter, as one run does.
function tally(events: TestEvent[]): Tally {
  const t: Tally = { passed: 0, failed: 0, skipped: 0 };
  const leaves = new LeafCounter();
  for (const e of events) countEvent(t, leaves, e);
  return t;
}

// verdicts are the verdicts of tests in the order go test ends them.
const verdicts = (...v: [TestEvent["Action"], string][]) =>
  v.map(([Action, Test]) => ev({ Action, Test }));

describe("countEvent", () => {
  it("counts the tests that had no tests of their own", () => {
    const events = [
      ev({ Action: "run", Test: S }),
      ev({ Action: "run", Test: M }),
      ev({ Action: "output", Test: `${W}/it_a`, Output: "x\n" }),
      ...verdicts(
        ["pass", `${W}/it_a`],
        ["pass", `${W}/it_b`],
        ["pass", W],
        ["pass", M],
        ["pass", S],
      ),
      ev({ Action: "pass" }),
    ];
    expect(tally(events)).toEqual({ passed: 2, failed: 0, skipped: 0 });
  });

  it("counts a failed It once, not the tests that hold it", () => {
    const events = verdicts(
      ["pass", `${W}/it_a`],
      ["fail", `${W}/it_b`],
      ["fail", W],
      ["fail", M],
      ["fail", S],
    );
    expect(tally(events)).toEqual({ passed: 1, failed: 1, skipped: 0 });
  });

  it("counts a test that failed while none of its own did", () => {
    const events = verdicts(
      ["pass", `${W}/it_a`],
      ["pass", `${W}/it_b`],
      ["pass", W],
      ["fail", M],
      ["fail", S],
    );
    expect(tally(events)).toEqual({ passed: 2, failed: 1, skipped: 0 });
  });

  it("counts a suite run twice in one package twice", () => {
    const once = verdicts(
      ["pass", `${W}/it_a`],
      ["pass", `${W}/it_b`],
      ["pass", W],
      ["pass", M],
      ["pass", S],
    );
    expect(tally([...once, ...once])).toEqual({
      passed: 4,
      failed: 0,
      skipped: 0,
    });
  });

  it("counts a method run again by what its second run did", () => {
    const events = verdicts(["pass", `${M}/it_a`], ["pass", M], ["skip", M]);
    expect(tally(events)).toEqual({ passed: 1, failed: 0, skipped: 1 });
    const failing = verdicts(
      ["fail", `${M}/it_a`],
      ["fail", M],
      ["pass", `${M}/it_a`],
      ["fail", M],
    );
    expect(tally(failing)).toEqual({ passed: 1, failed: 2, skipped: 0 });
  });

  it("counts a subtest whose name holds a slash once", () => {
    const events = verdicts(["pass", `${M}/a/b`], ["pass", M], ["pass", S]);
    expect(tally(events)).toEqual({ passed: 1, failed: 0, skipped: 0 });
  });

  it("counts a suite skipped with no tests of its own", () => {
    expect(tally(verdicts(["skip", S]))).toEqual({
      passed: 0,
      failed: 0,
      skipped: 1,
    });
  });

  it("keeps each package's tests apart", () => {
    const other = (Action: TestEvent["Action"], Test: string) =>
      ev({ Action, Test, Package: "m/b" });
    const events = [
      ev({ Action: "pass", Test: `${M}/it_a` }),
      other("pass", `${M}/it_a`),
      other("pass", M),
      ev({ Action: "pass", Test: M }),
    ];
    expect(tally(events)).toEqual({ passed: 2, failed: 0, skipped: 0 });
  });

  it("starts a package over after its own verdict", () => {
    // The package ended before its method did, as a panic ends it.
    const events = [
      ...verdicts(["pass", `${M}/it_a`]),
      ev({ Action: "fail" }),
      ...verdicts(["pass", M]),
    ];
    expect(tally(events)).toEqual({ passed: 2, failed: 0, skipped: 0 });
  });

  it("counts no package verdict and no run-level event", () => {
    const t: Tally = { passed: 0, failed: 0, skipped: 0 };
    const leaves = new LeafCounter();
    countEvent(t, leaves, ev({ Action: "start" }));
    countEvent(t, leaves, ev({ Action: "fail" }));
    countEvent(
      t,
      leaves,
      ev({ Action: "fail", Package: "gotest run", RunLevel: true }),
    );
    countEvent(
      t,
      leaves,
      ev({
        Action: "fail",
        Test: S,
        Package: "gotest run",
        RunLevel: true,
      }),
    );
    expect(t).toEqual({ passed: 0, failed: 0, skipped: 0 });
  });

  it("counts a fuzz target once, by its own verdict, and nothing under it", () => {
    const Z = "FuzzSTestSuite_FuzzF";
    const passing = verdicts(
      ["pass", `${Z}/seed#0/it_a`],
      ["skip", `${Z}/seed#0/it_b`],
      ["pass", `${Z}/seed#0`],
      ["pass", `${Z}/corpus1`],
      ["pass", Z],
    );
    expect(tally(passing)).toEqual({ passed: 1, failed: 0, skipped: 0 });
    const failing = verdicts(
      ["pass", `${Z}/seed#0`],
      ["fail", `${Z}/seed#1`],
      ["fail", `${Z}/seed#2`],
      ["fail", Z],
    );
    expect(tally(failing)).toEqual({ passed: 0, failed: 1, skipped: 0 });
    const alone = verdicts(["pass", `${Z}/seed#0`], ["fail", Z]);
    expect(tally(alone)).toEqual({ passed: 0, failed: 1, skipped: 0 });
  });

  it("takes a test named Fuzz and a lowercase rune for no fuzz target", () => {
    const events = verdicts(
      ["pass", "Fuzzy/a"],
      ["pass", "Fuzzy/b"],
      ["pass", "Fuzzy"],
    );
    expect(tally(events)).toEqual({ passed: 2, failed: 0, skipped: 0 });
  });
});

describe("how progress reads", () => {
  it("words a tally and an elapsed time", () => {
    expect(tallyText({ passed: 2, failed: 0, skipped: 0 })).toBe(
      "2 passed · 0 failed",
    );
    expect(tallyText({ passed: 10, failed: 1, skipped: 3 })).toBe(
      "10 passed · 1 failed · 3 skipped",
    );
    expect(elapsedText(0)).toBe("0:00");
    expect(elapsedText(42_900)).toBe("0:42");
    expect(elapsedText(61_000)).toBe("1:01");
    expect(elapsedText(3_725_000)).toBe("1:02:05");
  });
});

describe("RunProgress", () => {
  it("holds the finished invocations' streams and the running one's so far", () => {
    const run = new RunProgress("run: x", () => {}, 0);
    expect(run.pieces()).toEqual([]);
    run.finished({ stream: "a\n", folder: "/w1" });
    let sofar = "b";
    run.streaming(() => ({ stream: sofar, folder: "/w2" }));
    sofar = "b\nc\n";
    expect(run.pieces().map((p) => p.stream)).toEqual(["a\n", "b\nc\n"]);
    expect(run.folders()).toEqual(["/w1", "/w2"]);
    run.finished({ stream: "b\nc\nd\n", folder: "/w2" });
    expect(run.pieces().map((p) => p.stream)).toEqual(["a\n", "b\nc\nd\n"]);
  });
});

describe("LiveRuns", () => {
  it("lists a run until it ends, telling each start, event and end", () => {
    const live = new LiveRuns();
    const told: string[] = [];
    live.onDidChange((r) => told.push(`${r.label} ${r.active}`));
    const run = live.start("run: x", 5);
    expect(live.active()).toEqual([run]);
    expect(run.startedAt).toBe(5);
    run.note(ev({ Action: "pass", Test: "TestS/TestA" }));
    run.note(ev({ Action: "pass", Test: "TestS" }));
    run.end();
    run.end();
    run.note(ev({ Action: "fail", Test: "TestS/TestB" }));
    expect(live.active()).toEqual([]);
    expect(run.tally).toEqual({ passed: 1, failed: 0, skipped: 0 });
    expect(told).toEqual([
      "run: x true",
      "run: x true",
      "run: x true",
      "run: x false",
    ]);
  });
});
