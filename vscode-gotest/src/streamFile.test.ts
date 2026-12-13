import { describe, it, expect, beforeEach, afterEach } from "vitest";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import * as path from "node:path";
import { gzipSync } from "node:zlib";
import { readStream, StreamTooLarge } from "./streamFile.js";

describe("readStream", () => {
  let dir: string;
  const stream = '{"Action":"pass","Package":"m/a"}\n'.repeat(40);

  beforeEach(() => {
    dir = mkdtempSync(path.join(tmpdir(), "gotest-stream-"));
  });

  afterEach(() => {
    rmSync(dir, { recursive: true, force: true });
  });

  const file = (name: string, data: string | Buffer) => {
    const f = path.join(dir, name);
    writeFileSync(f, data);
    return f;
  };

  it("reads a stream as written, and a gzipped one unpacked, whatever the file is called", async () => {
    expect(await readStream(file("plain.jsonl", stream))).toBe(stream);
    expect(await readStream(file("kept.jsonl.gz", gzipSync(stream)))).toBe(
      stream,
    );
    // The first bytes say which it is, not the name.
    expect(await readStream(file("named.jsonl", gzipSync(stream)))).toBe(
      stream,
    );
    expect(await readStream(file("plain.gz", stream))).toBe(stream);
    expect(await readStream(file("empty.jsonl", ""))).toBe("");
  });

  it("refuses a stream over the bound, on disk or once unpacked, and reads one within it", async () => {
    const packed = gzipSync(stream);
    expect(packed.length).toBeLessThan(200);
    await expect(
      readStream(file("large.jsonl", stream), 200),
    ).rejects.toBeInstanceOf(StreamTooLarge);
    // Small on disk, large unpacked.
    await expect(
      readStream(file("large.jsonl.gz", packed), 200),
    ).rejects.toBeInstanceOf(StreamTooLarge);
    expect(await readStream(file("fits.jsonl.gz", packed), stream.length)).toBe(
      stream,
    );
  });

  it("fails on a gzip stream cut short, and on a file that is not there", async () => {
    const cut = gzipSync(stream).subarray(0, 20);
    await expect(readStream(file("cut.jsonl.gz", cut))).rejects.toThrow();
    await expect(readStream(path.join(dir, "gone.jsonl"))).rejects.toThrow();
  });
});
