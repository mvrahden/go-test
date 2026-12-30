// The Scenarios scope against the real CLI: a staged module with one bound
// scenario, run, rerun and edited as the editor does, the kept stream given
// to `gotest scenarios` the way the Now tab keeps it. Only the editor is
// stubbed.

import { describe, it, expect, beforeAll, afterAll, vi } from "vitest";
import { spawnSync } from "node:child_process";
import {
  chmodSync,
  cpSync,
  mkdtempSync,
  readFileSync,
  realpathSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import * as path from "node:path";

const state = vi.hoisted(() => ({
  workspaceDir: "",
  cliPath: "",
  autoRefresh: true,
  panels: [] as import("./vscodeStub.js").StubPanel[],
  config: {} as Record<string, unknown>,
}));

vi.mock("vscode", async () => {
  const { buildVscodeStub } = await import("./vscodeStub.js");
  return buildVscodeStub(state as never);
});

import { spawnTestProcess } from "../../src/runnerUtils.js";
import { SpecStore, coverOf } from "../../src/specStore.js";
import { ScenariosScope } from "../../src/scenariosScope.js";
import type { ScenariosDocument } from "../../src/scenariosModel.js";
import { clearBinaryCache, MIN_CLI_VERSION } from "../../src/cli.js";
import { createRecordingChannel } from "./vscodeStub.js";

const extensionDir = path.resolve(__dirname, "..", "..");
const repoRoot = path.resolve(extensionDir, "..");
const fixture = path.join(
  repoRoot,
  "tests",
  "conformance",
  "testdata",
  "scenariosrun",
);
const pkg = "scenrunmod/orders";
const charges =
  "TestOrdersTestSuite/TestPlacing/the_order_is_placed/charges_the_card";
const sh = process.platform === "win32";

let tmp = "";
let mod = "";
let real = "";
let suiteFile = "";
let original = "";
const saved: Record<string, string | undefined> = {};

const token = {
  isCancellationRequested: false,
  onCancellationRequested: () => ({ dispose: () => {} }),
};

// run runs the package as the editor does, narrowed to one behavior when
// given, and merges the stream the way the panel keeps it.
async function run(store: SpecStore, only?: string): Promise<string> {
  const filter = only
    ? [
        "-run",
        only
          .split("/")
          .map((p) => `^${p}$`)
          .join("/"),
      ]
    : [];
  const res = await spawnTestProcess(
    real,
    ["-json", "--agent=false", ...filter, "./orders/"],
    mod,
    token as never,
    createRecordingChannel().channel as never,
    "test",
  );
  expect(res.stdout).toContain('"Action":"start"');
  store.merge({
    stream: res.stdout,
    folder: mod,
    partial: only ? new Map([[pkg, coverOf([only])]]) : undefined,
    at: Date.now(),
  });
  return res.stdout;
}

// judge asks the scope again and waits for its answer.
async function judge(s: ScenariosScope): Promise<ScenariosDocument> {
  s.invalidate("run");
  s.ensure();
  for (let i = 0; i < 1200 && s.view().busy; i++)
    await new Promise((r) => setTimeout(r, 100));
  const v = s.view();
  if (v.state.kind !== "doc") throw new Error(JSON.stringify(v.state));
  return v.state.doc;
}

function scopeOf(store: SpecStore): ScenariosScope {
  return new ScenariosScope({
    folders: () => [mod],
    stream: (f) => store.compose(f),
    runRunning: () => false,
    visible: () => true,
    onChanged: () => {},
    log: createRecordingChannel().channel as never,
  });
}

interface SpecNode {
  kind: string;
  status: string;
  file?: string;
  line?: number;
  assertions?: number;
  children?: SpecNode[];
}

// declared is what spec says of each behavior of the stream, by the module
// file and line it is declared at.
function declared(stream: string): Map<string, string> {
  const res = spawnSync(
    real,
    ["spec", "--input=-", "--declared", "--format=json", "./..."],
    { cwd: mod, input: stream, encoding: "utf-8" },
  );
  const doc = JSON.parse(res.stdout) as {
    packages: { path: string; dir: string; nodes: SpecNode[] }[];
  };
  const out = new Map<string, string>();
  for (const p of doc.packages) {
    const dir = path.relative(mod, p.dir).split(path.sep).join("/");
    const walk = (ns: SpecNode[]) => {
      for (const n of ns) {
        if (n.file && n.line)
          out.set(`${dir ? `${dir}/` : ""}${n.file}:${n.line}`, n.status);
        walk(n.children ?? []);
      }
    };
    walk(p.nodes);
  }
  return out;
}

// The words spec and scenarios give one behavior's verdict.
const SAME: Record<string, string> = {
  pass: "verified",
  fail: "failing",
  none: "not-run",
};

function clauseStatuses(doc: ScenariosDocument) {
  return doc.scenarios[0].clauses.map((c) => [c.text, c.status]);
}

beforeAll(() => {
  tmp = realpathSync.native(
    mkdtempSync(path.join(tmpdir(), "gotest-scenarios-")),
  );
  const bin = path.join(tmp, "gotest-real");
  const built = spawnSync(
    "go",
    ["build", "-buildvcs=false", "-o", bin, "./cmd/gotest"],
    { cwd: repoRoot, encoding: "utf-8" },
  );
  expect(built.status, `go build failed: ${built.stderr}`).toBe(0);
  real = bin;
  // The extension's CLI check asks the version line for a release.
  const wrapper = path.join(tmp, "gotest");
  writeFileSync(
    wrapper,
    [
      "#!/bin/sh",
      `if [ "$1" = "version" ] && [ "$2" != "--json" ]; then echo "gotest ${MIN_CLI_VERSION} integration"; exit 0; fi`,
      `exec ${bin} "$@"`,
      "",
    ].join("\n"),
  );
  chmodSync(wrapper, 0o755);

  mod = path.join(tmp, "mod");
  cpSync(fixture, mod, { recursive: true });
  const goMod = path.join(mod, "go.mod");
  writeFileSync(
    goMod,
    readFileSync(goMod, "utf-8").replaceAll("REPO_ROOT", repoRoot),
  );
  const work = path.join(mod, "go.work");
  writeFileSync(work, `go 1.26.0\n\nuse (\n\t.\n\t${repoRoot}\n)\n`);
  suiteFile = path.join(mod, "orders", "orders_suite_test.go");
  original = readFileSync(suiteFile, "utf-8");

  for (const k of ["GOWORK", "GOTEST_SLOW_BUILD_THRESHOLD"])
    saved[k] = process.env[k];
  process.env.GOWORK = work;
  process.env.GOTEST_SLOW_BUILD_THRESHOLD = "1h";
  state.workspaceDir = mod;
  state.cliPath = wrapper;
  clearBinaryCache();
}, 300_000);

afterAll(() => {
  for (const [k, v] of Object.entries(saved)) {
    if (v === undefined) delete process.env[k];
    else process.env[k] = v;
  }
  clearBinaryCache();
  if (tmp) rmSync(tmp, { recursive: true, force: true });
});

describe.skipIf(sh)("the Scenarios scope, judged by the kept stream", () => {
  it("follows a behavior from verified to failing and back, then stale once its file changes", async () => {
    const store = new SpecStore();
    const s = scopeOf(store);
    try {
      await run(store);
      let doc = await judge(s);
      expect(doc.schema).toBe(2);
      expect(doc.scenarios[0].status).toBe("verified");

      writeFileSync(
        suiteFile,
        original.replace(
          "gotest.Equal(it, 2, 1+1)",
          "gotest.Equal(it, 3, 1+1)",
        ),
      );
      await run(store, charges);
      doc = await judge(s);
      expect(doc.scenarios[0].status).toBe("failing");
      expect(clauseStatuses(doc)).toEqual([
        ["charges the card", "failing"],
        ["sends the receipt", "verified"],
      ]);

      // The kept stream holds only the newest lines of each behavior.
      writeFileSync(suiteFile, original);
      await run(store, charges);
      doc = await judge(s);
      expect(doc.scenarios[0].status).toBe("verified");

      writeFileSync(suiteFile, original + "\n// edited\n");
      doc = await judge(s);
      expect(doc.scenarios[0].status).toBe("stale");
      expect(clauseStatuses(doc)).toEqual([
        ["charges the card", "verified"],
        ["sends the receipt", "verified"],
      ]);
      expect(s.packagesToVerify()).toEqual([pkg]);
    } finally {
      writeFileSync(suiteFile, original);
      s.dispose();
    }
  });

  it("gives each clause's behavior the verdict spec gives it for the same stream", async () => {
    const store = new SpecStore();
    const s = scopeOf(store);
    try {
      writeFileSync(
        suiteFile,
        original.replace(
          "gotest.Equal(it, 4, 2+2)",
          "gotest.Equal(it, 5, 2+2)",
        ),
      );
      await run(store);
      writeFileSync(suiteFile, original);
      await run(store, charges);
      const doc = await judge(s);
      expect(clauseStatuses(doc)).toEqual([
        ["charges the card", "verified"],
        ["sends the receipt", "failing"],
      ]);
      const said = declared(store.compose(mod));
      const places = doc.scenarios.flatMap((sc) =>
        sc.clauses.flatMap((c) => c.its),
      );
      expect(places).toHaveLength(2);
      for (const p of places) {
        const spec = said.get(`${p.file}:${p.line}`);
        expect(spec, `${p.file}:${p.line}`).toBeDefined();
        expect(p.status).toBe(SAME[spec!]);
      }
    } finally {
      writeFileSync(suiteFile, original);
      s.dispose();
    }
  });
});
