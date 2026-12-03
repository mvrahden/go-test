// HistoryWatch tells when the run records a checkout keeps change, so a run
// made in a terminal or by an agent shows without a Refresh. It watches the
// one history directory `gotest runs` names, not recursively; until that
// directory exists it watches its nearest existing ancestor up to the cache
// root (<root>/runs/<key>/history) and moves down once it appears. At rest
// it holds one watch handle and runs no timer.
import { existsSync, watch as fsWatch } from "node:fs";
import * as path from "node:path";

export interface WatchHandle {
  close(): void;
}

// WatchFn watches dir alone, calling onEvent with the entry's name when the
// platform gives one, and onError when the watch broke.
export type WatchFn = (
  dir: string,
  onEvent: (name: string | undefined) => void,
  onError: () => void,
) => WatchHandle;

export const nodeWatch: WatchFn = (dir, onEvent, onError) => {
  const w = fsWatch(dir, { persistent: false }, (_kind, name) =>
    onEvent(name ? String(name) : undefined),
  );
  w.on("error", onError);
  return w;
};

export interface HistoryWatchOptions {
  watch?: WatchFn;
  exists?: (p: string) => boolean;
  // How long a burst of events must settle before onChange.
  debounceMs?: number;
}

// The ancestors watched while the history is missing: the checkout's key
// directory, runs/, and the cache root.
const ANCESTORS = 3;

export class HistoryWatch {
  private handle: WatchHandle | undefined;
  private target: string | undefined;
  private timer: ReturnType<typeof setTimeout> | undefined;
  private lastEvent = 0;
  private closed = false;
  private readonly watchFn: WatchFn;
  private readonly exists: (p: string) => boolean;
  private readonly debounceMs: number;

  // onChange gets the time of the burst's last event.
  constructor(
    readonly dir: string,
    private readonly onChange: (at: number) => void,
    opts: HistoryWatchOptions = {},
  ) {
    this.watchFn = opts.watch ?? nodeWatch;
    this.exists = opts.exists ?? existsSync;
    this.debounceMs = opts.debounceMs ?? 300;
    this.sync();
  }

  // watching is the directory watched now, if any.
  get watching(): string | undefined {
    return this.target;
  }

  // sync watches the history, or its nearest existing ancestor; with none,
  // nothing until the next sync.
  sync(): void {
    if (this.closed) return;
    // A directory made while the watch was set up has no event: look again.
    for (let i = 0; i <= ANCESTORS + 1; i++) {
      const want = this.nearest();
      if (want === this.target && this.handle) return;
      this.unwatch();
      if (!want) return;
      try {
        this.handle = this.watchFn(
          want,
          (name) => this.event(want, name),
          () => this.broke(want),
        );
        this.target = want;
      } catch {
        // Gone between the check and the watch: the next sync tries again.
        return;
      }
    }
  }

  private nearest(): string | undefined {
    let d = this.dir;
    for (let i = 0; i <= ANCESTORS; i++) {
      if (this.exists(d)) return d;
      const up = path.dirname(d);
      if (up === d) return undefined;
      d = up;
    }
    return undefined;
  }

  private event(from: string, name: string | undefined): void {
    if (this.closed || from !== this.target) return;
    if (from === this.dir) {
      // A record is written as a hidden temp file, then renamed.
      if (name?.startsWith(".")) return;
      if (!this.exists(this.dir)) this.sync();
      this.schedule();
      return;
    }
    // An ancestor: move down once a nearer directory exists.
    this.sync();
    if (this.target === this.dir) this.schedule();
  }

  private broke(from: string): void {
    if (this.closed || from !== this.target) return;
    this.unwatch();
    this.schedule();
  }

  private schedule(): void {
    this.lastEvent = Date.now();
    if (this.timer) clearTimeout(this.timer);
    this.timer = setTimeout(() => {
      this.timer = undefined;
      if (!this.closed) this.onChange(this.lastEvent);
    }, this.debounceMs);
  }

  private unwatch(): void {
    this.handle?.close();
    this.handle = undefined;
    this.target = undefined;
  }

  dispose(): void {
    this.closed = true;
    if (this.timer) clearTimeout(this.timer);
    this.timer = undefined;
    this.unwatch();
  }
}
