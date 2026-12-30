// The Change scope against a real checkout: the conformance suite's audit
// base committed on main, its head on a branch, audited by the real CLI
// through the extension's command resolution. Only the editor is stubbed.

import {
  describe,
  it,
  expect,
  beforeAll,
  afterAll,
  beforeEach,
  vi,
} from "vitest";
import { spawnSync } from "node:child_process";
import {
  chmodSync,
  cpSync,
  mkdtempSync,
  readFileSync,
  copyFileSync,
  readdirSync,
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
  chooseArtifact: vi.fn(),
  panels: [] as import("./vscodeStub.js").StubPanel[],
}));

vi.mock("vscode", async () => {
  const { buildVscodeStub } = await import("./vscodeStub.js");
  const stub = buildVscodeStub(state as never);
  return {
    ...stub,
    window: { ...stub.window, showOpenDialog: state.chooseArtifact },
  };
});

import { ChangeScope, STOPPED_NOTICE } from "../../src/changeScope.js";
import { buildChangeTab } from "../../src/changeView.js";
import { PanelHost } from "../../src/panel/host.js";
import { shownHtml } from "./shownPanel.js";
import { clearBinaryCache, MIN_CLI_VERSION } from "../../src/cli.js";
import type { Memento } from "../../src/acceptance.js";
import { createRecordingChannel } from "./vscodeStub.js";
import { setChildObserver } from "../../src/managedChild.js";
import { EvidenceSelection } from "../../src/evidence.js";

const extensionDir = path.resolve(__dirname, "..", "..");
const repoRoot = path.resolve(extensionDir, "..");
const fixtures = path.join(
  repoRoot,
  "tests",
  "conformance",
  "testdata",
  "audit",
);
const sh = process.platform === "win32";

let tmp = "";
let checkout = "";
let plainDir = "";
let currentCli = "";
let oldCli = "";
let preCli = "";
let futureCli = "";

function git(dir: string, ...args: string[]): string {
  const r = spawnSync(
    "git",
    ["-c", "user.name=gotest", "-c", "user.email=gotest@example.com", ...args],
    { cwd: dir, encoding: "utf-8" },
  );
  expect(r.status, `git ${args.join(" ")}: ${r.stderr}`).toBe(0);
  return r.stdout;
}

// stage copies a fixture tree into dir, bound to this checkout.
function stage(tree: string, dir: string): void {
  cpSync(path.join(fixtures, tree), dir, { recursive: true });
  const goMod = path.join(dir, "go.mod");
  writeFileSync(
    goMod,
    readFileSync(goMod, "utf-8").replaceAll("REPO_ROOT", repoRoot),
  );
}

// wrapper is a CLI that says it is version and runs the real binary. Asked
// version --json it answers json, the real binary's when json is "real",
// and its version line when it has none, as a CLI before --json did.
function wrapper(
  name: string,
  version: string,
  real: string,
  json?: string,
): string {
  const file = path.join(tmp, name);
  const answer =
    json === "real"
      ? `exec ${real} "$@"`
      : json
        ? `echo '${json}'; exit 0`
        : `echo "gotest ${version} integration"; exit 0`;
  writeFileSync(
    file,
    [
      "#!/bin/sh",
      `if [ "$1" = "version" ] && [ "$2" = "--json" ]; then ${answer}; fi`,
      `if [ "$1" = "version" ]; then echo "gotest ${version} integration"; exit 0; fi`,
      `exec ${real} "$@"`,
      "",
    ].join("\n"),
  );
  chmodSync(file, 0o755);
  return file;
}

function memento(): Memento {
  const data = new Map<string, unknown>();
  return {
    get: <T>(k: string) => data.get(k) as T | undefined,
    update: async (k: string, v: unknown) => {
      data.set(k, JSON.parse(JSON.stringify(v)));
    },
  };
}

function scope(folder: string, store = memento()) {
  const rec = createRecordingChannel();
  let changes = 0;
  const s = new ChangeScope({
    log: rec.channel as never,
    memento: store,
    folders: () => [folder],
    hasPackage: () => true,
    changed: () => changes++,
  });
  return { s, rec, changes: () => changes };
}

beforeAll(() => {
  tmp = realpathSync.native(mkdtempSync(path.join(tmpdir(), "gotest-change-")));
  const real = path.join(tmp, "gotest-real");
  const built = spawnSync(
    "go",
    ["build", "-buildvcs=false", "-o", real, "./cmd/gotest"],
    { cwd: repoRoot, encoding: "utf-8" },
  );
  expect(built.status, `go build failed: ${built.stderr}`).toBe(0);
  currentCli = wrapper("gotest-current", MIN_CLI_VERSION, real, "real");
  oldCli = wrapper("gotest-old", MIN_CLI_VERSION, real);
  // A build between releases of a tree that has audit.
  const pre = MIN_CLI_VERSION.replace(
    /\.0$/,
    ".1-0.20261230120000-abcdef123456",
  );
  preCli = wrapper(
    "gotest-pre",
    pre,
    real,
    JSON.stringify({
      version: pre,
      commands: ["audit"],
      schemas: { audit: 1 },
    }),
  );
  futureCli = wrapper(
    "gotest-future",
    "v1.60.0",
    real,
    JSON.stringify({
      version: "v1.60.0",
      commands: ["audit"],
      schemas: { audit: 2 },
    }),
  );

  // main holds the base; feat/audit the head, one commit on top.
  checkout = path.join(tmp, "repo");
  stage("base", checkout);
  git(checkout, "init", "-q", "-b", "main");
  git(checkout, "add", "-A");
  git(checkout, "commit", "-q", "-m", "base");
  git(checkout, "remote", "add", "origin", path.join(tmp, "nowhere.git"));
  git(checkout, "update-ref", "refs/remotes/origin/main", "HEAD");
  git(checkout, "checkout", "-q", "-b", "feat/audit");
  for (const e of readdirSync(checkout)) {
    if (e !== ".git") rmSync(path.join(checkout, e), { recursive: true });
  }
  stage("head", checkout);
  git(checkout, "add", "-A");
  git(checkout, "commit", "-q", "-m", "head");

  plainDir = path.join(tmp, "plain");
  stage("head", plainDir);
}, 300_000);

afterAll(() => {
  if (tmp) rmSync(tmp, { recursive: true, force: true });
});

beforeEach(() => {
  state.workspaceDir = checkout;
  state.cliPath = currentCli;
  state.panels.length = 0;
  clearBinaryCache();
});

describe.skipIf(sh)("the Change scope", () => {
  it("audits the branch against its merge-base with the remote default branch", async () => {
    const { s, rec } = scope(checkout);
    await s.audit(checkout);
    const view = s.view();
    expect(rec.errors).toEqual([]);
    expect(view.state.kind).toBe("doc");
    const mb = git(checkout, "rev-parse", "--short", "main").trim();
    expect(view.baseLabel).toBe(`merge-base with origin/main (${mb})`);
    if (view.state.kind !== "doc") return;
    const m = view.state.model;
    expect(m.headBranch).toBe("feat/audit");
    // The CLI names the base by the commit it was given.
    expect(m.base).toBe(mb);
    expect(m.open.map((g) => g.tag)).toEqual([
      "removed",
      "excluded",
      "focus",
      "guard",
      "budget",
      "suppression",
      "snapshot",
      "assertions",
      "asserts-by",
    ]);
    expect(m.behaviorCount).toBe(10);
    // Every decision about a package's test opens its file; a removed one
    // has nothing in the working tree to run.
    const removed = m.open[0].rows[0];
    expect(view.canOpen(removed.key)).toBe(true);
    expect(view.canRun(removed.key)).toBe(false);
    const focus = m.open[2].rows[0];
    expect(view.canRun(focus.key)).toBe(true);
    expect(focus.runs).toEqual({
      package: "auditmod/shop",
      run: "^TestCartTestSuite$/^F_TestTotal$",
    });
    // A plain audit reads no run.
    expect(m.streams).toEqual([]);
    expect(m.unproven).toBeUndefined();
  });

  it("runs a row's test by the package and -run pattern the document gives", async () => {
    const ran: [string, string][] = [];
    const rec = createRecordingChannel();
    const s = new ChangeScope({
      log: rec.channel as never,
      memento: memento(),
      folders: () => [checkout],
      hasPackage: () => true,
      runTest: async (pkg, run) => {
        ran.push([pkg, run]);
      },
      changed: () => {},
    });
    await s.audit(checkout);
    const v = s.view();
    if (v.state.kind !== "doc") throw new Error(v.state.kind);
    const behavior = v.state.model.behaviors[0].suites
      .flatMap((x) => x.rows)
      .find((r) => r.change === "added")!;
    await s.act({ act: "run", key: behavior.key });
    expect(ran).toEqual([
      ["auditmod/shop", "^TestCartTestSuite$/^TestCopies$/^the_only_copy$"],
    ]);
  });

  it("audits with a run: the run's verdicts as current evidence, and the lines it left unexecuted", async () => {
    const { s, rec } = scope(checkout);
    await s.audit(checkout, "run");
    const v = s.view();
    expect(rec.errors).toEqual([]);
    if (v.state.kind !== "doc") throw new Error(JSON.stringify(v.state));
    const m = v.state.model;
    expect(m.streamsHead).toBe("evidence: 1 stream, 1 current");
    expect(m.streams[0].current).toBe(true);
    expect(m.streams[0].text).toMatch(
      /^this audit's run of [0-9a-f]+, exit \d+$/,
    );
    // The focused test runs alone; the rest of its suite did not.
    const focus = m.open.find((g) => g.tag === "focus")!.rows[0];
    expect(focus.mark?.text).toBe("pass 1");
    const marks = m.behaviors
      .flatMap((p) => p.suites.flatMap((x) => x.rows))
      .map((r) => r.mark?.text ?? "");
    expect(marks).toContain("not run");
    expect(m.open.some((g) => g.tag === "not run")).toBe(true);
    expect(m.notes.some((n) => n.startsWith("--run: coverage"))).toBe(true);
    expect(m.unproven?.files.map((f) => f.file)).toContain("shop/shop.go");
    // A plain refresh afterwards is static again.
    await s.audit(checkout);
    const after = s.view();
    if (after.state.kind !== "doc") throw new Error(after.state.kind);
    expect(after.state.model.streams).toEqual([]);
  }, 300_000);

  it("runs one audit of a folder at a time, a run among them", async () => {
    let live = 0;
    let most = 0;
    const kinds: string[] = [];
    const tokens = new Map<string, string>();
    let n = 0;
    setChildObserver({
      spawned: (_pid, kind) => {
        const token = String(++n);
        tokens.set(token, kind);
        if (kind.startsWith("audit")) {
          kinds.push(kind);
          most = Math.max(most, ++live);
        }
        return token;
      },
      exited: (token) => {
        if (token && tokens.get(token)?.startsWith("audit")) live--;
      },
    });
    try {
      const { s } = scope(checkout);
      await Promise.all([
        s.audit(checkout, "run"),
        s.audit(checkout),
        s.audit(checkout),
      ]);
      // The run, then one more for the two asked while it ran.
      expect(kinds).toEqual(["audit-run", "audit"]);
      expect(most).toBe(1);
    } finally {
      setChildObserver(undefined);
    }
  }, 300_000);

  it("stops an audit with a run, keeping the last document", async () => {
    const { s } = scope(checkout);
    await s.audit(checkout);
    const before = s.view();
    if (before.state.kind !== "doc") throw new Error(before.state.kind);
    const running = s.audit(checkout, "run");
    expect(s.view().busy).toBe("run");
    await s.act({ act: "cancel" });
    await running;
    const v = s.view();
    expect(v.busy).toBe(false);
    expect(v.notice).toBe(
      "The audit was stopped; this is the last one that finished.",
    );
    if (v.state.kind !== "doc") throw new Error(v.state.kind);
    expect(v.state.model.streams).toEqual([]);
  }, 300_000);

  it("stops a running audit's run through its stdin and shows the document it still writes", async () => {
    const { s } = scope(checkout);
    let spawned!: () => void;
    const started = new Promise<void>((r) => (spawned = r));
    setChildObserver({
      spawned: (_pid, kind) => {
        if (kind === "audit-run") spawned();
        return undefined;
      },
      exited: () => {},
    });
    try {
      const running = s.audit(checkout, "run");
      await started;
      await s.act({ act: "cancel" });
      await running;
    } finally {
      setChildObserver(undefined);
    }
    const v = s.view();
    expect(v.busy).toBe(false);
    expect(v.notice).toBe(STOPPED_NOTICE);
    if (v.state.kind !== "doc") throw new Error(JSON.stringify(v.state));
    expect(v.state.exitCode).toBe(130);
    expect(v.state.stopped).toBe(true);
    expect(v.state.model.incomplete).toContain(
      "--run: the run was stopped before its end; what it did not reach reads as not run",
    );
    expect(v.state.model.streams[0].text).toMatch(
      /^this audit's run.*exit 130$/,
    );
  }, 300_000);

  it("renders in the panel when the Change tab is chosen", async () => {
    const { s } = scope(checkout);
    const rec = createRecordingChannel();
    const panel = new PanelHost(rec.channel as never);
    panel.setChangeScope(s);
    await panel.show();
    const webview = state.panels[0].webview;
    // The document is set once and holds the tab, empty until the host posts.
    expect(webview.html).toContain('id="tab-btn-change"');
    expect(webview.html).not.toContain("need your decision");
    webview.post?.({
      type: "ready",
      tab: "now",
      open: [],
      search: "",
      filters: [],
    });
    webview.post?.({ type: "tab", tab: "change" });
    await vi.waitFor(
      async () => {
        panel.changeChanged();
        expect(await shownHtml(webview, "change")).toContain(
          "need your decision",
        );
      },
      { timeout: 120_000, interval: 500 },
    );
    const html = await shownHtml(webview, "change");
    expect(html).toContain("Behaviors by package");
    expect(html).toMatch(/<h1>\d+ changes? needs? your decision<\/h1>/);
    panel.dispose();
  });

  it("keeps an acceptance for the head commit, and drops it on a new one", async () => {
    const store = memento();
    const first = scope(checkout, store);
    await first.s.audit(checkout);
    const v = first.s.view();
    if (v.state.kind !== "doc") throw new Error(v.state.kind);
    const key = v.state.model.open[0].rows[0].key;
    // The finding's own id.
    expect(key).toMatch(/^[0-9a-f]{16}$/);
    await first.s.act({ act: "accept", key });
    const after = first.s.view();
    if (after.state.kind !== "doc") throw new Error(after.state.kind);
    expect(after.state.model.acceptedCount).toBe(1);
    expect(after.state.model.accepted[0].key).toBe(key);

    // Another session over the same workspace state.
    const again = scope(checkout, store);
    await again.s.audit(checkout);
    const kept = again.s.view();
    if (kept.state.kind !== "doc") throw new Error(kept.state.kind);
    expect(kept.state.model.acceptedCount).toBe(1);

    git(checkout, "commit", "-q", "--allow-empty", "-m", "another head");
    await again.s.audit(checkout);
    const moved = again.s.view();
    if (moved.state.kind !== "doc") throw new Error(moved.state.kind);
    expect(moved.state.model.acceptedCount).toBe(0);
  });

  it("compares with the base the user chose", async () => {
    const { s } = scope(checkout);
    await s.setBase(checkout, { ref: "HEAD", mergeBase: false });
    await s.audit(checkout);
    const v = s.view();
    expect(v.baseLabel).toBe("HEAD");
    if (v.state.kind !== "doc") throw new Error(v.state.kind);
    expect(v.state.model.openCount).toBe(0);
    expect(v.state.model.behaviorCount).toBe(0);
  });

  it("shows the CLI's complaint for a base it cannot find", async () => {
    const { s } = scope(checkout);
    await s.setBase(checkout, { ref: "no-such-ref", mergeBase: false });
    await s.audit(checkout);
    const v = s.view();
    expect(v.state.kind).toBe("error");
    if (v.state.kind === "error") expect(v.state.message).toContain("--base");
  });

  it("says a folder outside git has no change to audit", async () => {
    state.workspaceDir = plainDir;
    const { s } = scope(plainDir);
    await s.audit(plainDir);
    expect(s.view().state.kind).toBe("notGit");
  });

  it("explains a CLI that predates audit, and runs no audit with it", async () => {
    state.cliPath = oldCli;
    const { s, rec } = scope(checkout);
    await s.audit(checkout);
    const v = s.view();
    expect(v.state).toMatchObject({
      kind: "oldCli",
      version: MIN_CLI_VERSION,
      floor: MIN_CLI_VERSION,
      canUpgrade: false,
    });
    expect(rec.errors).toEqual([]);
  });

  it("audits with a pre-release CLI that says it has audit", async () => {
    state.cliPath = preCli;
    const { s } = scope(checkout);
    await s.audit(checkout);
    expect(s.view().state.kind).toBe("doc");
  });

  it("asks for a newer extension when the CLI writes a schema it does not read", async () => {
    state.cliPath = futureCli;
    const { s } = scope(checkout);
    await s.audit(checkout);
    expect(s.view().state).toMatchObject({
      kind: "newSchema",
      version: "v1.60.0",
      schema: 2,
      supported: 1,
    });
  });
});

describe.skipIf(sh)("the Change scope's evidence and its Markdown", () => {
  it("compares two real passing runs and reruns the method of a lost row", async () => {
    const dir = path.join(tmp, "rows");
    stage("base", dir);
    state.workspaceDir = dir;
    git(dir, "init", "-q", "-b", "main");
    const capture = (name: string, last: string) => {
      writeFileSync(
        path.join(dir, "rows_suite_test.go"),
        `package rows
import "github.com/mvrahden/go-test/pkg/gotest"

var rows = []struct{ Desc string }{{"first"}, {"${last}"}}
type RowsTestSuite struct{}
func (*RowsTestSuite) TestRows(t *gotest.T) {
    for row := range gotest.Each(t, rows) {
        gotest.True(row, true)
    }
}
`,
      );
      git(dir, "add", "-A");
      git(dir, "commit", "-q", "-m", name);
      const file = path.join(tmp, name + ".jsonl");
      const run = spawnSync(currentCli, ["-json", "."], {
        cwd: dir,
        encoding: "utf-8",
      });
      expect(run.status, run.stderr).toBe(0);
      writeFileSync(file, run.stdout);
      return file;
    };
    const base = capture("rows-base", "second");
    git(dir, "remote", "add", "origin", path.join(tmp, "nowhere.git"));
    git(dir, "update-ref", "refs/remotes/origin/main", "HEAD");
    git(dir, "checkout", "-q", "-b", "change-rows");
    const head = capture("rows-head", "third");
    const runTest = vi.fn(async () => {});
    const s = new ChangeScope({
      log: createRecordingChannel().channel as never,
      memento: memento(),
      folders: () => [dir],
      hasPackage: () => true,
      defaultEvidence: async () => ({ id: "new", file: head, label: "head" }),
      runTest,
      changed: () => {},
    });
    await s.audit(dir);
    const auto = buildChangeTab(s.view());
    expect(auto.review?.baseline).toEqual({
      origin: "local",
      commit: git(dir, "rev-parse", "main").trim(),
    });
    expect(
      auto.lists.find((l) => l.title === "Observed case changes")?.items,
    ).toContain("Missing · auditmod · TestRowsTestSuite/TestRows/second");
    await s.act({ act: "toggleDiscovery" });
    expect(buildChangeTab(s.view()).review?.baseline).toBeUndefined();
    expect(buildChangeTab(s.view()).review?.discovery).toBe(false);
    state.chooseArtifact.mockResolvedValueOnce([{ fsPath: base }]);
    await s.act({ act: "chooseArtifact" });
    const tab = buildChangeTab(s.view());
    expect(tab.review?.artifact?.name).toBe("rows-base.jsonl");
    expect(tab.review?.baseline).toBeUndefined();
    await s.act({ act: "clearArtifact" });
    expect(buildChangeTab(s.view()).review?.baseline?.origin).toBe("local");
    expect(tab.review?.evidence).toContain("matched passing case");
    expect(
      tab.lists.find((l) => l.title === "Observed case changes")?.items,
    ).toEqual([
      "Missing · auditmod · TestRowsTestSuite/TestRows/second",
      "New · auditmod · TestRowsTestSuite/TestRows/third",
    ]);
    expect(tab.review?.canRun).toBe(true);
    await s.act({ act: "run", key: "review" });
    expect(runTest).toHaveBeenCalledWith(
      "auditmod",
      "^TestRowsTestSuite$/^TestRows$",
    );
    s.dispose();
  });

  it("passes the runs chosen as evidence to the audit, and shows them as chips", async () => {
    const store = memento();
    const evidence = new EvidenceSelection(store);
    const file = path.join(fixtures, "proof", "current.json");
    await evidence.toggle(checkout, { id: "r1", file, label: "13:55" });
    await evidence.toggle(checkout, {
      id: "gone",
      file: path.join(tmp, "gone.json"),
      label: "09:00",
    });
    const rec = createRecordingChannel();
    const s = new ChangeScope({
      log: rec.channel as never,
      memento: store,
      folders: () => [checkout],
      evidence,
      changed: () => {},
    });
    await s.audit(checkout);
    const v = s.view();
    if (v.state.kind !== "doc") throw new Error(JSON.stringify(v.state));
    // The one whose file is there reached the audit; the gone one did not.
    expect(v.state.model.streams.map((st) => st.text)).toEqual([
      expect.stringContaining("current.json"),
    ]);
    expect(v.evidence).toEqual([
      { id: "r1", label: "13:55", missing: false },
      { id: "gone", label: "09:00", missing: true },
    ]);
    await s.act({ act: "dropEvidence", key: "r1" });
    expect(evidence.list(checkout).map((p) => p.id)).toEqual(["gone"]);
  });

  it("takes the newest run that matches the tree as evidence when none is chosen, and a choice over it", async () => {
    const store = memento();
    const evidence = new EvidenceSelection(store);
    const file = path.join(fixtures, "proof", "current.json");
    const asked: string[] = [];
    const s = new ChangeScope({
      log: createRecordingChannel().channel as never,
      memento: store,
      folders: () => [checkout],
      evidence,
      defaultEvidence: async (folder) => {
        asked.push(folder);
        return { id: "auto", file, label: "the editor run of 08:38" };
      },
      changed: () => {},
    });
    await s.audit(checkout);
    let v = s.view();
    if (v.state.kind !== "doc") throw new Error(JSON.stringify(v.state));
    expect(asked).toEqual([checkout]);
    expect(v.state.model.streams.map((st) => st.text)).toEqual([
      expect.stringContaining("current.json"),
    ]);
    expect(v.evidence).toEqual([
      {
        id: "auto",
        label: "the editor run of 08:38",
        missing: false,
        auto: true,
      },
    ]);
    await evidence.toggle(checkout, { id: "r1", file, label: "13:55" });
    await s.audit(checkout);
    v = s.view();
    expect(asked).toEqual([checkout]);
    expect(v.evidence).toEqual([{ id: "r1", label: "13:55", missing: false }]);
  });

  it("passes the coverage profile kept beside the evidence run's stream, and says it is in use", async () => {
    const dir = mkdtempSync(path.join(tmp, "kept-"));
    const events = path.join(dir, "run.jsonl");
    copyFileSync(path.join(fixtures, "proof", "current.json"), events);
    const profile = path.join(dir, "run.cover.out");
    writeFileSync(profile, "mode: atomic\nauditmod/shop/shop.go:3.1,4.2 1 1\n");
    const store = memento();
    const s = new ChangeScope({
      log: createRecordingChannel().channel as never,
      memento: store,
      folders: () => [checkout],
      evidence: new EvidenceSelection(store),
      defaultEvidence: async () => ({
        id: "auto",
        file: events,
        label: "the editor run of 08:38",
      }),
      changed: () => {},
    });
    await s.audit(checkout);
    const v = s.view();
    if (v.state.kind !== "doc") throw new Error(JSON.stringify(v.state));
    expect(v.state.doc.coverage?.profile).toBe(profile);
    expect(v.coverage).toBe("the editor run of 08:38");
    rmSync(profile);
    await s.audit(checkout);
    const without = s.view();
    if (without.state.kind !== "doc")
      throw new Error(JSON.stringify(without.state));
    expect(without.state.doc.coverage).toBeUndefined();
    expect(without.coverage).toBeUndefined();
  });

  it("writes the audit in Markdown for the tool, in the folder's one audit slot", async () => {
    let live = 0;
    let most = 0;
    const tokens = new Map<string, string>();
    let n = 0;
    setChildObserver({
      spawned: (_pid, kind) => {
        const token = String(++n);
        tokens.set(token, kind);
        if (kind.startsWith("audit")) most = Math.max(most, ++live);
        return token;
      },
      exited: (token) => {
        if (token && tokens.get(token)?.startsWith("audit")) live--;
      },
    });
    try {
      const { s } = scope(checkout);
      const [, md] = await Promise.all([
        s.audit(checkout),
        s.auditMarkdown(checkout, {}),
      ]);
      expect(md).toMatch(/^#/m);
      expect(md).toContain("removed");
      expect(most).toBe(1);
      expect(s.view().state.kind).toBe("doc");
      const other = await s.auditMarkdown(checkout, { base: "main" });
      expect(other).toMatch(/^#/m);
    } finally {
      setChildObserver(undefined);
    }
  });

  it("tells the tool in plain words when the CLI has no audit", async () => {
    state.cliPath = oldCli;
    const { s } = scope(checkout);
    const md = await s.auditMarkdown(checkout, {});
    expect(md).toContain(`has no audit command; it needs ${MIN_CLI_VERSION}`);
    expect(md).toContain(
      `go get -tool github.com/mvrahden/go-test/cmd/gotest@${MIN_CLI_VERSION}`,
    );
  });
});
