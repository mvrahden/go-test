import { describe, it, expect, afterEach } from "vitest";
import {
  mkdtempSync,
  readdirSync,
  rmSync,
  utimesSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import * as path from "node:path";
import {
  KEEP_FILES,
  KEEP_MS,
  nextEventsFile,
  pruneEventsFiles,
  coverFileFor,
  coverProfileFor,
  setEventsDir,
  startedHere,
} from "./eventsFiles.js";

let dir = "";
afterEach(() => {
  setEventsDir(undefined);
  if (dir) rmSync(dir, { recursive: true, force: true });
});

describe("events files", () => {
  it("names a fresh file per run, sorted by when it was made", () => {
    dir = mkdtempSync(path.join(tmpdir(), "gotest-ev-"));
    setEventsDir(path.join(dir, "events"));
    const a = nextEventsFile(new Date("2026-01-01T00:00:00Z"))!;
    const b = nextEventsFile(new Date("2026-01-02T00:00:00Z"))!;
    expect(path.dirname(a)).toBe(path.join(dir, "events"));
    expect(a < b).toBe(true);
    expect(nextEventsFile()).not.toBe(nextEventsFile());
  });

  it("knows the files it named for this window's runs and no other", () => {
    dir = mkdtempSync(path.join(tmpdir(), "gotest-ev-"));
    setEventsDir(dir);
    const mine = nextEventsFile()!;
    expect(startedHere(mine)).toBe(true);
    expect(
      startedHere(path.join(dir, "2026-01-01T00-00-00-000Z-0a0b0c0d.jsonl")),
    ).toBe(false);
    expect(startedHere(mine + ".cover.out")).toBe(false);
  });

  it("names none without a directory", () => {
    expect(nextEventsFile()).toBeUndefined();
  });

  it("keeps the newest files and none past the age the CLI keeps records", () => {
    dir = mkdtempSync(path.join(tmpdir(), "gotest-ev-"));
    setEventsDir(dir);
    const now = Date.now();
    const names: string[] = [];
    for (let i = 0; i < KEEP_FILES + 3; i++) {
      const name = `2026-${String(i).padStart(4, "0")}.jsonl`;
      writeFileSync(path.join(dir, name), "");
      names.push(name);
    }
    // One of the kept is too old.
    const old = path.join(dir, names[KEEP_FILES + 2]);
    const then = (now - KEEP_MS - 1000) / 1000;
    utimesSync(old, then, then);
    writeFileSync(path.join(dir, "other.txt"), "");
    // Profiles go with their streams, and one without a stream goes too.
    const profile = (n: string) => n.replace(/\.jsonl$/, ".cover.out");
    for (const n of [names[0], names[3], names[KEEP_FILES + 2]])
      writeFileSync(path.join(dir, profile(n)), "");
    writeFileSync(path.join(dir, "orphan.cover.out"), "");
    pruneEventsFiles(now);
    const left = readdirSync(dir).sort();
    expect(left).toEqual(
      [
        ...names.slice(3, KEEP_FILES + 2),
        profile(names[3]),
        "other.txt",
      ].sort(),
    );
  });

  it("keeps a run's profile beside its stream, under the same name", () => {
    expect(
      coverFileFor("/s/events/2026-11-26T07-26-01-547Z-9b858fbc.jsonl"),
    ).toBe("/s/events/2026-11-26T07-26-01-547Z-9b858fbc.cover.out");
  });

  it("gives an audit a run's profile only when it holds a block", () => {
    dir = mkdtempSync(path.join(tmpdir(), "gotest-ev-"));
    const run = (name: string, profile?: string) => {
      const events = path.join(dir, `${name}.jsonl`);
      if (profile !== undefined) writeFileSync(coverFileFor(events), profile);
      return events;
    };
    const full = run("full", "mode: atomic\nm/a/a.go:3.2,4.3 1 1\n");
    expect(coverProfileFor(full)).toBe(coverFileFor(full));
    // Test-only packages, or a run cut off: the mode line and no more.
    expect(coverProfileFor(run("bare", "mode: atomic\n"))).toBeUndefined();
    expect(coverProfileFor(run("empty", ""))).toBeUndefined();
    expect(coverProfileFor(run("none"))).toBeUndefined();
  });
});
