import { describe, it, expect } from "vitest";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import * as path from "node:path";
import { gzipSync } from "node:zlib";
import {
  pieceOf,
  piecesOf,
  recordsToFollow,
  type FollowDeps,
} from "./followRuns.js";
import type { RunsEntry } from "./runsModel.js";
import { SpecStore } from "./specStore.js";

// record is a run a terminal made, recorded at the given second of the day.
function record(
  id: string,
  second: number,
  over: Partial<RunsEntry> = {},
): RunsEntry {
  return {
    id,
    recorded: new Date(Date.UTC(2026, 11, 1, 0, 0, second)).toISOString(),
    eventsFile: `/events/${id}.jsonl`,
    manifest: { args: ["./..."] },
    result: {
      exitCode: 0,
      packages: { passed: 1, failed: 0, skipped: 0 },
      tests: { passed: 1, failed: 0, skipped: 0 },
    },
    failed: [],
    packages: { total: 1, current: 1, stale: 0, unknown: 0 },
    ...over,
  };
}

const at = (second: number) => Date.UTC(2026, 11, 1, 0, 0, second);

const anyFile: FollowDeps = {
  startedHere: () => false,
  exists: () => true,
};

const ids = (rs: RunsEntry[]) => rs.map((r) => r.id);

describe("recordsToFollow", () => {
  it("takes the fresh records, oldest first", () => {
    const fresh = [record("c", 30), record("a", 10), record("b", 20)];
    expect(ids(recordsToFollow(fresh, fresh, undefined, anyFile))).toEqual([
      "a",
      "b",
      "c",
    ]);
  });

  it("leaves out imported records, those without a stream or test counts, this window's runs and streams gone from disk", () => {
    const fresh = [
      record("kept", 1),
      record("imported", 2, { imported: true }),
      record("noFile", 3, { eventsFile: undefined }),
      record("text", 4, {
        result: {
          exitCode: 0,
          packages: { passed: 1, failed: 0, skipped: 0 },
        },
      }),
      record("mine", 5),
      record("gone", 6),
    ];
    const deps: FollowDeps = {
      startedHere: (f) => f === "/events/mine.jsonl",
      exists: (f) => f !== "/events/gone.jsonl",
    };
    // Fresh records are taken however old.
    expect(ids(recordsToFollow(fresh, fresh, at(100), deps))).toEqual(["kept"]);
  });

  it("takes on a first listing the records newer than the newest kept run, and none at or before it", () => {
    const runs = [record("new", 30), record("same", 20), record("old", 10)];
    expect(ids(recordsToFollow(runs, undefined, at(20), anyFile))).toEqual([
      "new",
    ]);
  });

  it("takes none on a first listing when the panel keeps no run", () => {
    const runs = [record("a", 10), record("b", 20)];
    expect(recordsToFollow(runs, undefined, undefined, anyFile)).toEqual([]);
  });
});

type Ev = Record<string, unknown>;
const stream = (...evs: Ev[]) =>
  evs.map((e) => JSON.stringify(e)).join("\n") + "\n";

function test(pkg: string, name: string, action: string): Ev[] {
  return [
    { Action: "run", Package: pkg, Test: name },
    { Action: action, Package: pkg, Test: name, Elapsed: 0.01 },
  ];
}

const cart = "example.com/cart";
const shop = 'example.com/sh"op';

// The verdict of each test path of pkg in the composed stream.
function verdicts(composed: string, pkg: string): Record<string, string> {
  const out: Record<string, string> = {};
  for (const l of composed.split("\n").filter(Boolean)) {
    const e = JSON.parse(l) as {
      Action: string;
      Package: string;
      Test?: string;
    };
    if (e.Package === pkg && e.Test && e.Action !== "run")
      out[e.Test] = e.Action;
  }
  return out;
}

describe("pieceOf", () => {
  const whole = stream(
    ...test(cart, "TestA", "pass"),
    ...test(cart, "TestB", "pass"),
    { Action: "pass", Package: cart },
  );
  const onlyA = stream(...test(cart, "TestA", "fail"), {
    Action: "fail",
    Package: cart,
  });

  it("carries the stream, the folder and when the run was recorded, and no filter for a run without -run", () => {
    const piece = pieceOf(record("r", 7), onlyA, "/ws");
    expect(piece).toEqual({ stream: onlyA, folder: "/ws", at: at(7) });
  });

  it("names each package a -run stream reports once, decoded, as covering none of its other tests", () => {
    const s = stream(
      ...test(cart, "TestA", "pass"),
      ...test(shop, "TestC", "pass"),
      { Action: "pass", Package: cart },
      { Action: "pass", Package: shop },
    );
    for (const args of [
      ["-run", "TestA", "./..."],
      ["-run=TestA", "./..."],
    ]) {
      const piece = pieceOf(record("r", 7, { manifest: { args } }), s, "/ws");
      expect([...piece.partial!.keys()]).toEqual([cart, shop]);
      for (const covered of piece.partial!.values()) {
        expect(covered("TestA")).toBe(false);
        expect(covered("TestB")).toBe(false);
      }
    }
  });

  it("keeps the package's other tests when a -run record is merged, and its reported test's new verdict", () => {
    const store = new SpecStore();
    store.merge({ stream: whole, folder: "/ws", at: at(1) });
    const r = record("r", 7, { manifest: { args: ["-run", "TestA", "."] } });
    store.merge(pieceOf(r, onlyA, "/ws"));
    expect(verdicts(store.compose("/ws"), cart)).toEqual({
      TestA: "fail",
      TestB: "pass",
    });
    expect(store.ranAtOf(cart)).toBe(at(7));
  });

  it("replaces the package whole when the record ran without -run", () => {
    const store = new SpecStore();
    store.merge({ stream: whole, folder: "/ws", at: at(1) });
    store.merge(pieceOf(record("r", 7), onlyA, "/ws"));
    expect(verdicts(store.compose("/ws"), cart)).toEqual({ TestA: "fail" });
  });
});

describe("piecesOf", () => {
  it("reads the records' streams in order, and leaves out one too large or gone, saying so", async () => {
    const dir = mkdtempSync(path.join(tmpdir(), "gotest-follow-"));
    try {
      const file = (name: string, text: string) => {
        const f = path.join(dir, name);
        writeFileSync(f, text);
        return f;
      };
      const said: string[] = [];
      const log = {
        info: (m: string) => said.push(m),
        debug: (m: string) => said.push(m),
      };
      const large = file("large.jsonl", "x".repeat(40));
      // A stream the CLI kept is gzipped.
      const kept = path.join(dir, "kept.jsonl.gz");
      writeFileSync(kept, gzipSync("kept\n"));
      const gone = path.join(dir, "gone.jsonl");
      const pieces = await piecesOf(
        [
          record("a", 1, { eventsFile: file("a.jsonl", "first\n") }),
          record("large", 2, { eventsFile: large }),
          record("gone", 3, { eventsFile: gone }),
          record("b", 4, { eventsFile: file("b.jsonl", "second\n") }),
          record("kept", 5, { eventsFile: kept }),
        ],
        "/ws",
        log,
        32,
      );
      expect(pieces.map((p) => [p.stream, p.folder, p.at])).toEqual([
        ["first\n", "/ws", at(1)],
        ["second\n", "/ws", at(4)],
        ["kept\n", "/ws", at(5)],
      ]);
      expect(said).toHaveLength(2);
      expect(said[0]).toBe(`[runs] ${large} is too large to show in the panel`);
      expect(said[1]).toContain(gone);
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  });
});
