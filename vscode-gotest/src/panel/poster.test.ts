import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { COALESCE_MS, Poster, type Channel } from "./poster.js";
import type { HostMessage } from "./protocol.js";

describe("a channel whose message throws", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  function poster(
    build: (ch: Channel) => HostMessage | undefined,
    failed: (ch: Channel, err: unknown) => HostMessage | undefined,
  ) {
    const posted: HostMessage[] = [];
    const p = new Poster(
      {
        visible: () => true,
        tab: () => "now",
        post: (m) => posted.push(m),
      },
      build,
      failed,
    );
    return { p, posted };
  }

  const boom = new Error("boom");
  const badges: HostMessage = {
    type: "badges",
    now: 0,
    change: 0,
    scenarios: 0,
  };

  it("posts what the failure handler returns when a channel's message throws", async () => {
    const failed = vi.fn((ch: Channel): HostMessage | undefined =>
      ch === "now" ? { type: "toast", text: "now failed" } : undefined,
    );
    const { p, posted } = poster((ch) => {
      if (ch === "now") throw boom;
      return badges;
    }, failed);
    p.mark("now", "badges");
    await vi.advanceTimersByTimeAsync(COALESCE_MS);

    expect(posted).toEqual([{ type: "toast", text: "now failed" }, badges]);
    expect(failed).toHaveBeenCalledTimes(1);
    expect(failed).toHaveBeenCalledWith("now", boom);
  });

  it("posts the channel's own message again once it builds", async () => {
    let broken = true;
    const { p, posted } = poster(
      (ch) => {
        if (ch === "now" && broken) throw boom;
        return ch === "now" ? { type: "toast", text: "ok" } : badges;
      },
      () => ({ type: "toast", text: "now failed" }),
    );
    p.mark("now", "badges");
    await vi.advanceTimersByTimeAsync(COALESCE_MS);
    broken = false;
    p.mark("now");
    await vi.advanceTimersByTimeAsync(COALESCE_MS);

    expect(posted.at(-1)).toEqual({ type: "toast", text: "ok" });
  });

  it("posts nothing for a channel whose handler returns nothing", async () => {
    const { p, posted } = poster(
      () => {
        throw boom;
      },
      () => undefined,
    );
    p.mark("now");
    expect(() => p.flush()).not.toThrow();
    await vi.advanceTimersByTimeAsync(COALESCE_MS);

    expect(posted).toEqual([]);
  });
});
