// What a test run in progress has streamed so far: how many test events of
// each kind it applied, what each package's tests said, and its stream as
// run pieces. The panel shows these until the run's end has the CLI render
// it; what a test's verdict means stays the CLI's to say.
import type { TestEvent } from "./outputParser.js";
import type { RunPiece } from "./specStore.js";

// The behaviors judged so far: the verdicts of tests that had no tests of
// their own, of a test that failed while none of its own did, and of a fuzz
// target, nothing under it.
export interface Tally {
  passed: number;
  failed: number;
  skipped: number;
}

// LeafCounter tells which test verdicts are behaviors, per package.
export class LeafCounter {
  private readonly packages = new Map<
    string,
    { parents: Set<string>; failedParents: Set<string> }
  >();

  // counts says whether ev is a behavior's verdict. A package's own verdict
  // forgets its tests.
  counts(ev: TestEvent): boolean {
    const verdict =
      ev.Action === "pass" || ev.Action === "fail" || ev.Action === "skip";
    if (!verdict) return false;
    if (!ev.Test) {
      this.packages.delete(ev.Package);
      return false;
    }
    const fuzz = fuzzTarget(ev.Test);
    if (fuzz.fuzz) return !fuzz.under;
    let p = this.packages.get(ev.Package);
    if (!p) {
      p = { parents: new Set(), failedParents: new Set() };
      this.packages.set(ev.Package, p);
    }
    const counted =
      !p.parents.has(ev.Test) ||
      (ev.Action === "fail" && !p.failedParents.has(ev.Test));
    // Every prefix: a subtest's own name may hold a slash.
    for (const a of ancestorsOf(ev.Test)) {
      p.parents.add(a);
      if (ev.Action === "fail") p.failedParents.add(a);
    }
    // A name run again under -count starts clean.
    p.parents.delete(ev.Test);
    p.failedParents.delete(ev.Test);
    return counted;
  }
}

// fuzzTarget says whether test's top-level name is one go test takes for a
// fuzz function, and whether test runs under it.
export function fuzzTarget(test: string): { fuzz: boolean; under: boolean } {
  const slash = test.indexOf("/");
  const top = slash < 0 ? test : test.slice(0, slash);
  return {
    fuzz: /^Fuzz(?!\p{Ll})/u.test(top),
    under: slash >= 0,
  };
}

// countEvent adds one applied event to t and says whether it was a
// behavior's verdict. The package's own verdicts and the CLI's run-level
// events are not a test's.
export function countEvent(
  t: Tally,
  leaves: LeafCounter,
  ev: TestEvent,
): boolean {
  if (ev.RunLevel === true || !leaves.counts(ev)) return false;
  addVerdict(t, ev.Action);
  return true;
}

function addVerdict(t: Tally, action: string): void {
  if (action === "pass") t.passed++;
  else if (action === "fail") t.failed++;
  else t.skipped++;
}

// What a run said so far of one package's tests, by go test name.
export interface LivePackage {
  tests: Map<string, LiveTest>;
  // The package's behaviors judged so far, as the run's tally counts them.
  behaviors: Tally;
  // Tests that have tests of their own.
  parents: Set<string>;
  // Tests one of whose own tests failed.
  failedParents: Set<string>;
  // The package's own verdict, once it came.
  done?: "pass" | "fail" | "skip";
}

export interface LiveTest {
  status: "run" | "pass" | "fail" | "skip";
  // What it printed, while it runs and once it failed.
  output: string[];
}

// The lines a test in progress keeps of what it printed.
export const LIVE_OUTPUT_LINES = 40;

function ancestorsOf(test: string): string[] {
  const out: string[] = [];
  for (let i = test.indexOf("/"); i > 0; i = test.indexOf("/", i + 1))
    out.push(test.slice(0, i));
  return out;
}

// noteLive adds one event to its package's tests; behavior says whether
// countEvent counted it.
export function noteLive(
  packages: Map<string, LivePackage>,
  ev: TestEvent,
  behavior: boolean,
): void {
  if (ev.RunLevel === true || !ev.Package) return;
  let lp = packages.get(ev.Package);
  if (!lp) {
    if (ev.Action === "output" || ev.Action === "start") return;
    lp = {
      tests: new Map(),
      behaviors: { passed: 0, failed: 0, skipped: 0 },
      parents: new Set(),
      failedParents: new Set(),
    };
    packages.set(ev.Package, lp);
  }
  if (behavior) addVerdict(lp.behaviors, ev.Action);
  if (!ev.Test) {
    if (ev.Action === "pass" || ev.Action === "fail" || ev.Action === "skip")
      lp.done = ev.Action;
    return;
  }
  let t = lp.tests.get(ev.Test);
  if (!t) {
    t = { status: "run", output: [] };
    lp.tests.set(ev.Test, t);
    for (const a of ancestorsOf(ev.Test)) lp.parents.add(a);
  }
  switch (ev.Action) {
    case "run":
      t.status = "run";
      break;
    case "output":
      if (t.status === "pass" || t.status === "skip") break;
      t.output.push((ev.Output ?? "").replace(/\n$/, ""));
      if (t.output.length > LIVE_OUTPUT_LINES) t.output.shift();
      break;
    case "pass":
    case "skip":
      t.status = ev.Action;
      t.output = [];
      break;
    case "fail":
      t.status = "fail";
      for (const a of ancestorsOf(ev.Test)) lp.failedParents.add(a);
      break;
  }
}

// tallyText is a tally as the panel words it.
export function tallyText(t: Tally): string {
  const text = `${t.passed} passed · ${t.failed} failed`;
  return t.skipped > 0 ? `${text} · ${t.skipped} skipped` : text;
}

// elapsedText is a duration in ms as m:ss, or h:mm:ss from an hour on.
export function elapsedText(ms: number): string {
  const s = Math.max(0, Math.floor(ms / 1000));
  const two = (v: number) => String(v).padStart(2, "0");
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  return h > 0 ? `${h}:${two(m)}:${two(s % 60)}` : `${m}:${two(s % 60)}`;
}

// RunProgress is one test run in progress: one or more CLI invocations, one
// after the other.
export class RunProgress {
  readonly tally: Tally = { passed: 0, failed: 0, skipped: 0 };
  private readonly leaves = new LeafCounter();
  // Each package's tests as the run reported them so far.
  readonly packages = new Map<string, LivePackage>();
  readonly startedAt: number;
  private readonly done: RunPiece[] = [];
  private current: (() => RunPiece) | undefined;
  private ended = false;

  constructor(
    // What the run is, as its session names it.
    readonly label: string,
    private readonly changed: (p: RunProgress) => void,
    now = Date.now(),
  ) {
    this.startedAt = now;
  }

  get active(): boolean {
    return !this.ended;
  }

  // note counts an event the run applied.
  note(ev: TestEvent): void {
    if (this.ended) return;
    noteLive(this.packages, ev, countEvent(this.tally, this.leaves, ev));
    this.changed(this);
  }

  // streaming names the invocation now running: piece is its stream so far.
  streaming(piece: () => RunPiece): void {
    this.current = piece;
  }

  // finished keeps an invocation's whole stream once it ended.
  finished(piece: RunPiece): void {
    this.done.push(piece);
    this.current = undefined;
  }

  // pieces is what the run has streamed so far, in the order it ran.
  pieces(): RunPiece[] {
    const now = this.current?.();
    return now ? [...this.done, now] : [...this.done];
  }

  // folders are those the run has streamed into so far.
  folders(): string[] {
    return Array.from(new Set(this.pieces().map((p) => p.folder)));
  }

  end(): void {
    if (this.ended) return;
    this.ended = true;
    this.current = undefined;
    this.changed(this);
  }
}

// LiveRuns are the window's test runs in progress.
export class LiveRuns {
  private readonly runs = new Set<RunProgress>();
  private readonly listeners = new Set<(run: RunProgress) => void>();

  // onDidChange is told of a run that started, applied an event or ended.
  onDidChange(listener: (run: RunProgress) => void): { dispose(): void } {
    this.listeners.add(listener);
    return { dispose: () => this.listeners.delete(listener) };
  }

  // start lists a run until it ends.
  start(label: string, now = Date.now()): RunProgress {
    const run = new RunProgress(
      label,
      (r) => {
        if (!r.active) this.runs.delete(r);
        for (const fn of Array.from(this.listeners)) fn(r);
      },
      now,
    );
    this.runs.add(run);
    for (const fn of Array.from(this.listeners)) fn(run);
    return run;
  }

  active(): RunProgress[] {
    return Array.from(this.runs);
  }
}

// The window's runs in progress, which the runners add to.
export const liveRuns = new LiveRuns();
