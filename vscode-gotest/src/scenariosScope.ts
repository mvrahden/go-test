// The panel's Scenarios tab: per workspace folder, the document `gotest
// scenarios --format=json` writes, judged by the stream the Now tab keeps.
// The CLI binds and judges; this asks it, keeps the last answer, and decides
// when to ask again.
import type * as vscode from "vscode";
import * as path from "node:path";
import {
  folderCapabilities,
  offerCliUpgrade,
  scenariosSupportOf,
  stripGoRunExitEcho,
} from "./cli.js";
import type { ManagedChild } from "./managedChild.js";
import { runCli } from "./runsScope.js";
import {
  parseScenariosDocument,
  type ScenariosDocument,
} from "./scenariosModel.js";

export interface ScenariosScopeDeps {
  folders(): string[];
  // The folder's kept stream, as the Now tab composes it.
  stream(folder: string): string | undefined;
  runRunning(folder: string): boolean;
  // Whether the panel is on show: only then does a change ask the CLI.
  visible(): boolean;
  onChanged(): void;
  log?: vscode.LogOutputChannel;
}

export type ScenariosState =
  | { kind: "idle" }
  // The module has no spec file; text is the CLI's sentence.
  | { kind: "none"; text: string }
  // The CLI writes no schema this extension reads; version is the CLI's.
  | { kind: "older" | "newer"; version?: string }
  | { kind: "error"; text: string }
  | { kind: "doc"; doc: ScenariosDocument; at: number };

// How long a burst of changes settles before the CLI is asked.
export const SCENARIOS_DEBOUNCE_MS = 1000;

// The files whose change can give a module without scenarios some.
const SPEC_FILES = new Set(["spec.md", ".gotest.yml"]);

// The words of the CLI's refusal for a module with no spec file.
const NO_SPECS = "no spec.md";

interface FolderState {
  state: ScenariosState;
  busy: boolean;
  // Asked again while the CLI ran: one more call after it.
  queued: boolean;
  // Out of date: the next look asks again.
  dirty: boolean;
  child?: ManagedChild;
}

const quiet = {
  info: () => {},
  warn: () => {},
  error: () => {},
  debug: () => {},
} as unknown as vscode.LogOutputChannel;

const within = (dir: string, file: string) => {
  const rel = path.relative(dir, file);
  return !rel.startsWith("..") && !path.isAbsolute(rel);
};

export class ScenariosScope implements vscode.Disposable {
  private selected: string | undefined;
  private readonly folders = new Map<string, FolderState>();
  private timer: ReturnType<typeof setTimeout> | undefined;
  private disposed = false;

  constructor(private readonly deps: ScenariosScopeDeps) {}

  // folder is the one the tab shows: the one chosen, while it is still a
  // folder, else the first.
  get folder(): string | undefined {
    const all = this.deps.folders();
    if (this.selected && all.includes(this.selected)) return this.selected;
    return all[0];
  }

  select(folder: string | undefined): void {
    if (folder) this.selected = folder;
  }

  private stateOf(folder: string): FolderState {
    let fs = this.folders.get(folder);
    if (!fs) {
      fs = {
        state: { kind: "idle" },
        busy: false,
        queued: false,
        dirty: false,
      };
      this.folders.set(folder, fs);
    }
    return fs;
  }

  view(): { folder?: string; state: ScenariosState; busy: boolean } {
    const folder = this.folder;
    if (!folder) return { state: { kind: "idle" }, busy: false };
    const fs = this.stateOf(folder);
    return { folder, state: fs.state, busy: fs.busy };
  }

  // ensure asks for the shown folder when it has nothing yet or is out of
  // date, unless a run in it is in progress.
  ensure(): void {
    const folder = this.folder;
    if (!folder) return;
    const fs = this.stateOf(folder);
    if ((fs.state.kind === "idle" || fs.dirty) && !fs.busy)
      this.askWhenIdle(folder);
  }

  // invalidate marks folders out of date: after a run ends ("run"), or when
  // a file changes ("file", with its path when known). A folder without
  // spec files waits for a spec.md or .gotest.yml. The shown folder is asked
  // again once the changes settle, if the panel is on show.
  invalidate(reason: "run" | "file", file?: string): void {
    if (this.disposed) return;
    const spec = !!file && SPEC_FILES.has(path.basename(file));
    for (const folder of this.deps.folders()) {
      if (reason === "file" && file && !within(folder, file)) continue;
      const fs = this.stateOf(folder);
      if (fs.state.kind === "none" && !(reason === "file" && spec)) continue;
      fs.dirty = true;
    }
    if (this.timer) clearTimeout(this.timer);
    this.timer = setTimeout(() => {
      this.timer = undefined;
      this.settled();
    }, SCENARIOS_DEBOUNCE_MS);
  }

  // refresh asks for the shown folder again, whatever is known of it.
  refresh(): void {
    const folder = this.folder;
    if (!folder || this.disposed) return;
    this.stateOf(folder).dirty = true;
    this.askWhenIdle(folder);
  }

  private settled(): void {
    const folder = this.folder;
    if (!folder || this.disposed || !this.deps.visible()) return;
    if (this.stateOf(folder).dirty) this.askWhenIdle(folder);
  }

  private askWhenIdle(folder: string): void {
    if (this.deps.runRunning(folder)) {
      this.stateOf(folder).dirty = true;
      return;
    }
    void this.ask(folder);
  }

  // ask runs the folder's one CLI call; asked again meanwhile, it runs once
  // more after it, with the stream as it is then.
  private async ask(folder: string): Promise<void> {
    if (this.disposed) return;
    const fs = this.stateOf(folder);
    if (fs.busy) {
      fs.queued = true;
      return;
    }
    fs.busy = true;
    fs.dirty = false;
    this.deps.onChanged();
    try {
      fs.state = await this.read(folder, fs);
    } finally {
      fs.busy = false;
      fs.child = undefined;
      if (!this.disposed) this.deps.onChanged();
    }
    if (fs.queued && !this.disposed) {
      fs.queued = false;
      this.askWhenIdle(folder);
    }
  }

  private async read(folder: string, fs: FolderState): Promise<ScenariosState> {
    const log = this.deps.log ?? quiet;
    let caps;
    try {
      caps = await folderCapabilities(folder, this.deps.log);
    } catch (err: unknown) {
      offerCliUpgrade(err);
      return {
        kind: "error",
        text: err instanceof Error ? err.message : String(err),
      };
    }
    const support = scenariosSupportOf(caps);
    if (support === "none" || support === "older")
      return { kind: "older", version: caps?.version };
    if (support === "newer") return { kind: "newer", version: caps?.version };

    const stream = this.deps.stream(folder) || undefined;
    const args = stream
      ? ["scenarios", "--input=-", "--check-fresh", "--format=json", "./..."]
      : ["scenarios", "--format=json", "./..."];
    const out = await runCli(
      folder,
      args,
      log,
      "scenarios",
      (mc) => (fs.child = mc),
      { input: stream, accept: [1] },
    );
    if (out.ok) {
      const doc = parseScenariosDocument(out.stdout);
      if (doc) return { kind: "doc", doc, at: Date.now() };
      return {
        kind: "error",
        text:
          stripGoRunExitEcho(out.stderr) ||
          "gotest scenarios printed no document",
      };
    }
    const said = out.stderr ?? "";
    if (out.code === 2 && !out.stdout?.trim() && said.includes(NO_SPECS)) {
      const line = said.split("\n").find((l) => l.includes(NO_SPECS)) ?? "";
      return { kind: "none", text: line.trim().replace(/^FAIL:\s*/, "") };
    }
    return { kind: "error", text: out.message };
  }

  // packagesToVerify are the packages that declare a behavior a scenario's
  // clause is bound to.
  packagesToVerify(): string[] {
    const folder = this.folder;
    const st = folder ? this.folders.get(folder)?.state : undefined;
    if (st?.kind !== "doc") return [];
    const pkgs = new Set<string>();
    for (const sc of st.doc.scenarios)
      for (const c of sc.clauses) for (const p of c.its) pkgs.add(p.package);
    return [...pkgs].sort();
  }

  dispose(): void {
    this.disposed = true;
    if (this.timer) clearTimeout(this.timer);
    for (const fs of this.folders.values()) void fs.child?.terminate("prompt");
  }
}
