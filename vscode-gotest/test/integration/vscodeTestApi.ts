// A working stand-in for the slice of the VS Code testing API the extension
// writes results into. Everything here is real data structures rather than
// spies: TestItems really are added to collections, and a run's verdicts are
// recorded per item id, so tests can assert on the tree the Test Explorer would
// have shown rather than on the fact that a method was called.

export class FakeTestItemCollection {
  private items = new Map<string, FakeTestItem>();

  // The real API sets `parent` when an item joins a collection, and code that
  // walks up the tree (run filters, package depth) depends on it. Without the
  // owner link the double silently reports every item as parentless.
  constructor(private readonly owner?: FakeTestItem) {}

  get size(): number {
    return this.items.size;
  }

  add(item: FakeTestItem): void {
    item.parent = this.owner;
    this.items.set(item.id, item);
  }

  get(id: string): FakeTestItem | undefined {
    return this.items.get(id);
  }

  delete(id: string): void {
    this.items.delete(id);
  }

  replace(items: FakeTestItem[]): void {
    this.items.clear();
    for (const item of items) {
      item.parent = this.owner;
      this.items.set(item.id, item);
    }
  }

  forEach(callback: (item: FakeTestItem) => void): void {
    for (const item of this.items.values()) callback(item);
  }

  [Symbol.iterator](): IterableIterator<[string, FakeTestItem]> {
    return this.items.entries();
  }
}

export class FakeTestItem {
  children: FakeTestItemCollection = new FakeTestItemCollection(this);
  parent: FakeTestItem | undefined;
  range: unknown;
  tags: unknown[] = [];
  canResolveChildren = false;
  busy = false;
  error: string | undefined;
  description: string | undefined;
  sortText: string | undefined;

  constructor(
    public id: string,
    public label: string,
    public uri?: unknown,
  ) {}
}

export type Verdict =
  "enqueued" | "started" | "passed" | "failed" | "errored" | "skipped";

const TERMINAL: Partial<Record<Verdict, number>> = {
  passed: 0,
  skipped: 1,
  failed: 2,
  errored: 3,
};

// What the Test Explorer draws first when a parent's state is derived from
// its children's.
const PAINT: Record<Verdict, number> = {
  started: 6,
  errored: 5,
  failed: 4,
  enqueued: 3,
  passed: 2,
  skipped: 1,
};

// An item as painted reads it: its id and its children.
export interface PaintedItem {
  id: string;
  children: { forEach(fn: (child: PaintedItem) => void): void };
}

// Records what a run reported, keyed by test item id, as the Test Explorer keeps it: a terminal verdict is not replaced by a lower one.
export class FakeTestRun {
  readonly verdicts = new Map<string, Verdict>();
  readonly messages = new Map<string, string[]>();
  // File paths the messages pointed at, as the developer's click would open.
  readonly locations = new Map<string, string[]>();
  readonly output: string[] = [];
  readonly coverage: unknown[] = [];
  ended = false;
  name: string | undefined;

  private record(item: FakeTestItem, verdict: Verdict): void {
    const held = this.verdicts.get(item.id);
    const heldRank = held === undefined ? undefined : TERMINAL[held];
    if (heldRank !== undefined) {
      const rank = TERMINAL[verdict];
      if (rank === undefined || rank < heldRank) return;
    }
    this.verdicts.set(item.id, verdict);
  }

  enqueued(item: FakeTestItem): void {
    this.record(item, "enqueued");
  }
  started(item: FakeTestItem): void {
    this.record(item, "started");
  }
  passed(item: FakeTestItem): void {
    this.record(item, "passed");
  }
  skipped(item: FakeTestItem): void {
    this.record(item, "skipped");
  }
  failed(item: FakeTestItem, message?: unknown): void {
    this.record(item, "failed");
    this.addMessage(item, message);
  }
  errored(item: FakeTestItem, message?: unknown): void {
    this.record(item, "errored");
    this.addMessage(item, message);
  }
  appendOutput(text: string): void {
    this.output.push(text);
  }
  addCoverage(c: unknown): void {
    this.coverage.push(c);
  }
  end(): void {
    this.ended = true;
  }

  // The real API accepts a TestMessage, an array of them, or a string, and the
  // extension uses all three. Flattening here keeps assertions about what a
  // developer would actually read on the item.
  private addMessage(item: FakeTestItem, message: unknown): void {
    if (message === undefined) return;
    const list = this.messages.get(item.id) ?? [];
    for (const entry of Array.isArray(message) ? message : [message]) {
      if (entry === undefined || entry === null) continue;
      list.push(
        typeof entry === "string"
          ? entry
          : ((entry as { message?: string }).message ?? String(entry)),
      );
      const file = (entry as { location?: { uri?: { fsPath?: string } } })
        .location?.uri?.fsPath;
      if (file) {
        const files = this.locations.get(item.id) ?? [];
        files.push(file);
        this.locations.set(item.id, files);
      }
    }
    this.messages.set(item.id, list);
  }

  verdictsMatching(verdict: Verdict): string[] {
    return [...this.verdicts.entries()]
      .filter(([, v]) => v === verdict)
      .map(([id]) => id)
      .sort();
  }

  // painted is what the Test Explorer draws on an item: its own state raised
  // by its children's, as VS Code's getComputedState derives it.
  painted(item: PaintedItem): Verdict | undefined {
    let state = this.verdicts.get(item.id);
    item.children.forEach((child) => {
      const below = this.painted(child);
      if (below === undefined) return;
      if (state === undefined || PAINT[below] > PAINT[state]) state = below;
    });
    return state;
  }
}

export class FakeTestController {
  items = new FakeTestItemCollection();
  refreshHandler: unknown;
  resolveHandler: unknown;
  readonly runs: FakeTestRun[] = [];
  readonly profiles: { label: string; kind: number }[] = [];

  constructor(
    public id: string,
    public label: string,
  ) {}

  createTestItem(id: string, label: string, uri?: unknown): FakeTestItem {
    return new FakeTestItem(id, label, uri);
  }

  createRunProfile(
    label: string,
    kind: number,
  ): { label: string; kind: number; dispose: () => void } {
    const profile = { label, kind, dispose: () => {} };
    this.profiles.push(profile);
    return profile;
  }

  createTestRun(_request?: unknown, name?: string): FakeTestRun {
    const run = new FakeTestRun();
    run.name = name;
    this.runs.push(run);
    return run;
  }

  invalidateTestResults(): void {}

  dispose(): void {}

  // Depth-first walk, so a test can assert on the whole tree the extension built.
  allItems(): FakeTestItem[] {
    const out: FakeTestItem[] = [];
    const walk = (collection: FakeTestItemCollection) => {
      collection.forEach((item) => {
        out.push(item);
        walk(item.children);
      });
    };
    walk(this.items);
    return out;
  }
}

export class FakeEventEmitter<T> {
  private listeners: ((value: T) => void)[] = [];
  readonly event = (listener: (value: T) => void) => {
    this.listeners.push(listener);
    return { dispose: () => {} };
  };
  fire(value: T): void {
    for (const listener of this.listeners) listener(value);
  }
  dispose(): void {
    this.listeners = [];
  }
}

export class FakeCancellationTokenSource {
  private listeners: (() => void)[] = [];
  token = {
    isCancellationRequested: false,
    onCancellationRequested: (listener: () => void) => {
      this.listeners.push(listener);
      return { dispose: () => {} };
    },
  };
  cancel(): void {
    this.token.isCancellationRequested = true;
    for (const listener of this.listeners) listener();
  }
  dispose(): void {
    this.listeners = [];
  }
}
