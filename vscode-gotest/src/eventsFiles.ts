// Where the extension's own runs save their -json stream (--events-file),
// so the CLI's run record names a file the Runs tab can open and the Change
// tab can take as evidence, and beside it the run's coverage profile, which
// the Change tab passes with it. The files live under the extension's
// storage and are pruned to the bounds the CLI keeps its records in.
import * as path from "node:path";
import {
  closeSync,
  mkdirSync,
  openSync,
  readdirSync,
  readSync,
  rmSync,
  statSync,
} from "node:fs";
import { randomBytes } from "node:crypto";

// The CLI's history bounds: the newest 50 records, none older than 30 days.
export const KEEP_FILES = 50;
export const KEEP_MS = 30 * 24 * 60 * 60 * 1000;

let eventsDir: string | undefined;

// setEventsDir names the directory runs write their streams into; undefined
// writes none.
export function setEventsDir(dir: string | undefined): void {
  eventsDir = dir;
}

// nextEventsFile is a fresh file for one run's stream, or undefined when
// there is no directory to put it in.
export function nextEventsFile(now = new Date()): string | undefined {
  if (!eventsDir) return undefined;
  try {
    mkdirSync(eventsDir, { recursive: true });
  } catch {
    return undefined;
  }
  const stamp = now.toISOString().replace(/[:.]/g, "-");
  const file = path.join(
    eventsDir,
    `${stamp}-${randomBytes(4).toString("hex")}.jsonl`,
  );
  started.add(file);
  return file;
}

const started = new Set<string>();

// startedHere says whether this window named the file for one of its runs.
export function startedHere(file: string): boolean {
  return started.has(file);
}

const COVER_SUFFIX = ".cover.out";

// coverFileFor is where a run keeps its coverage profile: beside its stream,
// under the same name.
export function coverFileFor(eventsFile: string): string {
  return eventsFile.replace(/\.jsonl$/, "") + COVER_SUFFIX;
}

// coverProfileFor is a run's profile when it holds a block, as an audit
// needs it: a run of test-only packages, or one cut off, leaves only the
// mode line, and none at all without coverage.
export function coverProfileFor(eventsFile: string): string | undefined {
  const file = coverFileFor(eventsFile);
  let fd: number | undefined;
  try {
    fd = openSync(file, "r");
    const head = Buffer.alloc(512);
    const n = readSync(fd, head, 0, head.length, 0);
    const lines = head.subarray(0, n).toString("utf8").split("\n");
    return lines.slice(1).some((l) => l.trim() !== "") ? file : undefined;
  } catch {
    return undefined;
  } finally {
    if (fd !== undefined) closeSync(fd);
  }
}

function remove(file: string): void {
  try {
    rmSync(file, { force: true });
  } catch {
    // gone already, or in use: the next prune tries again
  }
}

// pruneEventsFiles removes all but the newest KEEP_FILES streams and those
// older than KEEP_MS, each with its profile, and a profile whose stream is
// gone; their names sort by when they were made.
export function pruneEventsFiles(now = Date.now()): void {
  if (!eventsDir) return;
  let all: string[];
  try {
    all = readdirSync(eventsDir);
  } catch {
    return;
  }
  const names = all.filter((n) => n.endsWith(".jsonl")).sort();
  const kept = new Set<string>();
  names.forEach((name, i) => {
    const file = path.join(eventsDir!, name);
    let old = false;
    try {
      old = now - statSync(file).mtimeMs > KEEP_MS;
    } catch {
      return;
    }
    if (i < names.length - KEEP_FILES || old) {
      remove(file);
      remove(coverFileFor(file));
    } else kept.add(coverFileFor(file));
  });
  for (const n of all) {
    const file = path.join(eventsDir, n);
    if (n.endsWith(COVER_SUFFIX) && !kept.has(file)) remove(file);
  }
}
