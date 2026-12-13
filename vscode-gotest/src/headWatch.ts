// HeadWatch tells when a checkout's HEAD moves: a branch switched, a commit
// made, a reset. git rewrites HEAD on a switch and appends to logs/HEAD on
// each of them, so both are watched, by directory and not recursively. At
// rest it holds two watch handles and runs no timer.
import { execFile } from "node:child_process";
import { existsSync } from "node:fs";
import * as path from "node:path";
import { nodeWatch, type WatchFn, type WatchHandle } from "./historyWatch.js";

// gitDir is the folder's git directory, a worktree's own; undefined outside
// a repository.
export function gitDir(folder: string): Promise<string | undefined> {
  return new Promise((resolve) =>
    execFile(
      "git",
      ["rev-parse", "--absolute-git-dir"],
      { cwd: folder },
      (err, stdout) => resolve(err ? undefined : stdout.trim() || undefined),
    ),
  );
}

export interface HeadWatchOptions {
  watch?: WatchFn;
  exists?: (p: string) => boolean;
  debounceMs?: number;
}

export class HeadWatch {
  private readonly handles: WatchHandle[] = [];
  private timer: ReturnType<typeof setTimeout> | undefined;
  private closed = false;

  constructor(
    dir: string,
    private readonly onChange: () => void,
    opts: HeadWatchOptions = {},
  ) {
    const watch = opts.watch ?? nodeWatch;
    const exists = opts.exists ?? existsSync;
    const debounceMs = opts.debounceMs ?? 300;
    for (const d of [dir, path.join(dir, "logs")]) {
      if (!exists(d)) continue;
      try {
        this.handles.push(
          watch(
            d,
            (name) => {
              // git writes HEAD.lock, then renames it over HEAD.
              if (name !== undefined && name !== "HEAD") return;
              if (this.closed) return;
              if (this.timer) clearTimeout(this.timer);
              this.timer = setTimeout(() => {
                this.timer = undefined;
                if (!this.closed) this.onChange();
              }, debounceMs);
            },
            () => {},
          ),
        );
      } catch {
        // Gone since the check: the other directory still tells.
      }
    }
  }

  dispose(): void {
    this.closed = true;
    if (this.timer) clearTimeout(this.timer);
    this.timer = undefined;
    for (const h of this.handles.splice(0)) h.close();
  }
}

// HeadWatches keeps one watch per folder, following the folders in use.
export class HeadWatches {
  private readonly watches = new Map<string, HeadWatch | "pending">();
  private disposed = false;

  constructor(
    private readonly onChange: (folder: string) => void,
    private readonly opts: HeadWatchOptions & {
      gitDir?: (folder: string) => Promise<string | undefined>;
    } = {},
  ) {}

  // sync watches the folders named and lets go of the rest.
  sync(folders: string[]): void {
    if (this.disposed) return;
    for (const [folder, w] of this.watches) {
      if (folders.includes(folder)) continue;
      if (w !== "pending") w.dispose();
      this.watches.delete(folder);
    }
    for (const folder of folders) {
      if (this.watches.has(folder)) continue;
      this.watches.set(folder, "pending");
      void (this.opts.gitDir ?? gitDir)(folder).then((dir) => {
        if (this.disposed || this.watches.get(folder) !== "pending") return;
        if (!dir) {
          this.watches.delete(folder);
          return;
        }
        this.watches.set(
          folder,
          new HeadWatch(dir, () => this.onChange(folder), this.opts),
        );
      });
    }
  }

  dispose(): void {
    this.disposed = true;
    for (const w of this.watches.values()) if (w !== "pending") w.dispose();
    this.watches.clear();
  }
}
