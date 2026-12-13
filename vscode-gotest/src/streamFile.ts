// Reads a saved go test -json stream, as a run's --events-file wrote it or
// gzipped as the CLI keeps one beside a run's record. Which it is shows in
// the file's first bytes, not its name.
import { readFile } from "node:fs/promises";
import { gunzipSync } from "node:zlib";

export class StreamTooLarge extends Error {
  constructor(file: string) {
    super(`${file} holds a stream too large to read`);
  }
}

// readStream is the file's stream as text. With maxBytes, a stream longer
// than that, on disk or unpacked, is refused with StreamTooLarge.
export async function readStream(
  file: string,
  maxBytes?: number,
): Promise<string> {
  const data = await readFile(file);
  if (maxBytes !== undefined && data.length > maxBytes)
    throw new StreamTooLarge(file);
  if (data.length < 2 || data[0] !== 0x1f || data[1] !== 0x8b)
    return data.toString("utf-8");
  try {
    return gunzipSync(
      data,
      maxBytes === undefined ? {} : { maxOutputLength: maxBytes },
    ).toString("utf-8");
  } catch (err: unknown) {
    if ((err as { code?: string }).code === "ERR_BUFFER_TOO_LARGE")
      throw new StreamTooLarge(file);
    throw err;
  }
}
