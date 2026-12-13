// Which run records the Now tab takes in by itself: the runs made in a
// terminal, by an agent or in another window, so the panel shows the newest
// verdicts whoever asked for them. The runs this window started reach the
// panel as they end and are left out here.
import { readStream, StreamTooLarge } from "./streamFile.js";
import { commandParts, type RunsEntry } from "./runsModel.js";
import type { RunPiece } from "./specStore.js";

// A stream larger than this, unpacked, is not read into the panel.
export const FOLLOW_MAX_BYTES = 64 * 1024 * 1024;

export interface FollowDeps {
  // Whether this window started the run that wrote the events file.
  startedHere: (eventsFile: string) => boolean;
  exists: (file: string) => boolean;
}

const recordedAt = (r: RunsEntry): number => Date.parse(r.recorded) || 0;

// followable says whether a record holds verdicts the panel can merge: a
// -json stream on disk from a run made on this machine, not by this window.
function followable(r: RunsEntry, deps: FollowDeps): boolean {
  if (r.imported || !r.eventsFile || !r.result.tests) return false;
  if (deps.startedHere(r.eventsFile)) return false;
  return deps.exists(r.eventsFile);
}

// recordsToFollow picks the records to merge, oldest first. `fresh` are the
// records a listing found that the one before lacked; on a folder's first
// listing there is no such list, and the records newer than the newest run
// the panel keeps are taken, none when it keeps no run.
export function recordsToFollow(
  runs: RunsEntry[],
  fresh: RunsEntry[] | undefined,
  newestKept: number | undefined,
  deps: FollowDeps,
): RunsEntry[] {
  let picked: RunsEntry[];
  if (fresh) picked = fresh;
  else if (newestKept === undefined) picked = [];
  else picked = runs.filter((r) => recordedAt(r) > newestKept);
  return picked
    .filter((r) => followable(r, deps))
    .sort((a, b) => recordedAt(a) - recordedAt(b));
}

// pieceOf is a record's stream as the panel merges it. A run narrowed by
// -run replaces the tests it reports and leaves the package's others.
export function pieceOf(
  r: RunsEntry,
  stream: string,
  folder: string,
): RunPiece {
  const piece: RunPiece = { stream, folder, at: recordedAt(r) || undefined };
  if (commandParts(r.manifest.args).run === undefined) return piece;
  piece.partial = new Map();
  const none = () => false;
  for (const m of stream.matchAll(/"Package":"((?:[^"\\]|\\.)*)"/g)) {
    let pkg: string;
    try {
      pkg = JSON.parse(`"${m[1]}"`) as string;
    } catch {
      continue;
    }
    if (!piece.partial.has(pkg)) piece.partial.set(pkg, none);
  }
  return piece;
}

// piecesOf reads the records' streams, in order. One too large, or gone
// since it was listed, is left out and said so in the log.
export async function piecesOf(
  picked: RunsEntry[],
  folder: string,
  log: { info(m: string): void; debug(m: string): void },
  maxBytes = FOLLOW_MAX_BYTES,
): Promise<RunPiece[]> {
  const pieces: RunPiece[] = [];
  for (const r of picked) {
    const file = r.eventsFile;
    if (!file) continue;
    try {
      pieces.push(pieceOf(r, await readStream(file, maxBytes), folder));
    } catch (err: unknown) {
      if (err instanceof StreamTooLarge) {
        log.info(`[runs] ${file} is too large to show in the panel`);
        continue;
      }
      log.debug(
        `[runs] ${file}: ${err instanceof Error ? err.message : String(err)}`,
      );
    }
  }
  return pieces;
}
