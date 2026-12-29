// The panel's Change tab: per workspace folder, the audit of the working
// tree against a base, as `gotest audit --format=json` prints it. The CLI
// computes the document; this runs it, keeps it, and wires its rows to the
// editor.
import { sessions } from "./sessions.js";
import { coverProfileFor } from "./eventsFiles.js";
import * as vscode from "vscode";
import * as path from "node:path";
import { existsSync } from "node:fs";
import {
  AUDIT_CLI_VERSION,
  buildCliCommand,
  cliPackagePath,
  offerCliUpgrade,
  pinnedBelow,
  queryCliCapabilities,
  stripGoRunExitEcho,
  type CliBelowFloorError,
} from "./cli.js";
import { auditTimeoutSeconds } from "./config.js";
import { ManagedChild } from "./managedChild.js";
import {
  AUDIT_SCHEMA,
  buildChangeModel,
  parseAuditDocument,
  runsOf,
  targetsOf,
  type AuditDocument,
  type AuditLocation,
  type RunTarget,
} from "./auditModel.js";
import {
  buildChangeTab,
  type ChangeState,
  type ChangeView,
} from "./changeView.js";
import type { EvidencePick } from "./runsModel.js";
import { AcceptanceStore, type Memento } from "./acceptance.js";
import type { EvidenceSelection } from "./evidence.js";
import {
  BASE_SCHEME,
  baseQuery,
  defaultBranch,
  gitToplevel,
  listRefs,
  mergeBase,
} from "./git.js";

const BASE_KEY = "gotest.audit.base";

// A base as the user chose it: a ref, or the merge-base of HEAD with one.
export interface BaseChoice {
  ref: string;
  mergeBase: boolean;
}

export interface ChangeScopeDeps {
  log: vscode.LogOutputChannel;
  memento: Memento;
  // The folders that use gotest; the scope audits one of them.
  folders: () => string[];
  patternsFor?: (folder: string) => Promise<string[] | undefined>;
  // Whether the Test Explorer holds a package, and running a -run pattern
  // in it through the extension's runner.
  hasPackage?: (pkg: string) => boolean;
  runTest?: (pkg: string, run: string) => Promise<void>;
  // The runs chosen in the Runs tab; their events files are the audit's
  // --evidence.
  evidence?: EvidenceSelection;
  // The newest run that matches the tree: the evidence when none is chosen.
  defaultEvidence?: (folder: string) => Promise<EvidencePick | undefined>;
  // Called whenever what the scope shows changed.
  changed: () => void;
}

export type AuditOutcome =
  | { ok: true; doc: AuditDocument; exitCode: number | null }
  | { ok: false; message: string };

// The exit of an audit whose run was stopped through its stdin; it still
// writes its document, the run named under incomplete.
export const AUDIT_STOPPED_EXIT = 130;

// The notice over the document of an audit whose run was stopped.
export const STOPPED_NOTICE =
  "The run was stopped. Tests it did not reach show as not run.";

// interpretAuditExit reads a finished audit. A document on stdout stands
// whatever the exit code: 2 still writes one for a package it could not
// read, 1 for a policy. Without one, stderr says why.
export function interpretAuditExit(
  code: number | null,
  stdout: string,
  stderr: string,
): AuditOutcome {
  const doc = parseAuditDocument(stdout);
  if (doc) return { ok: true, doc, exitCode: code };
  const detail = stripGoRunExitEcho(stderr);
  return {
    ok: false,
    message: detail || `gotest audit exited with code ${code}`,
  };
}

// One side of a target placed on disk: the file in the working tree, its
// path in the checkout for the base's copy, and its lines.
interface PlacedSide {
  abs: string;
  rel: string;
  loc: AuditLocation;
}

interface Placed {
  base?: PlacedSide;
  head?: PlacedSide;
}

// An audit's kind: from source alone, or with a run of the change.
export type AuditMode = "static" | "run";

interface FolderState {
  state: ChangeState;
  busy: false | AuditMode;
  // An audit asked for while one runs; a run outweighs a plain one.
  again?: AuditMode;
  // A run in the folder finished since the last audit.
  stale: boolean;
  child?: ManagedChild;
  cancelled: boolean;
  notice?: string;
  doc?: AuditDocument;
  fullAudit?: string;
  // A locally chosen file, kept only for this folder in this session.
  baseEvidence?: string;
  supportsBaselines?: boolean;
  discoveryOff?: boolean;
  exitCode?: number | null;
  // The document is of a run that was stopped.
  stopped?: boolean;
  baseRef?: string;
  baseLabel?: string;
  toplevel?: string;
  targets: Map<string, Placed>;
  runs: Map<string, RunTarget>;
  cliOk: boolean;
  upgrade?: CliBelowFloorError;
  // The run the last audit took as evidence because none was chosen.
  autoEvidence?: EvidencePick;
  // The ids of the runs the last audit took, chosen or not.
  used?: string;
  // The last audit ran the change itself: no kept run is newer evidence.
  ranOwn?: boolean;
  // A look at whether the evidence moved is under way.
  moving?: boolean;
  // The run whose coverage profile the last audit passed.
  coverage?: string;
  // Waiting for the folder's audit slot.
  waiters: (() => void)[];
}

// How much of a run audit's stderr is kept for its complaint: the run's
// own output goes there too.
const STDERR_KEEP = 64 * 1024;

const idsOf = (picks: EvidencePick[]): string =>
  picks.map((p) => p.id).join(" ");

export class ChangeScope implements vscode.Disposable {
  private selected: string | undefined;
  private readonly folders = new Map<string, FolderState>();
  private readonly acceptance: AcceptanceStore;
  private disposed = false;

  constructor(private readonly deps: ChangeScopeDeps) {
    this.acceptance = new AcceptanceStore(deps.memento);
  }

  // folder is the one the scope shows: the one chosen, while it still uses
  // gotest, else the first that does.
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
        stale: false,
        cancelled: false,
        targets: new Map(),
        runs: new Map(),
        cliOk: false,
        waiters: [],
      };
      this.folders.set(folder, fs);
    }
    return fs;
  }

  // ensure audits the shown folder when it has nothing yet, or a run
  // finished in it since.
  ensure(): void {
    const folder = this.folder;
    if (!folder) return;
    const fs = this.stateOf(folder);
    if ((fs.state.kind === "idle" || fs.stale) && !fs.busy) {
      void this.audit(folder);
    }
  }

  // runFinished audits again a folder whose tests just ran, when the scope
  // is on show; otherwise the next look at it does.
  runFinished(folders: string[], showing: boolean): void {
    for (const folder of new Set(folders)) {
      const fs = this.folders.get(folder);
      if (!fs) continue;
      if (showing && folder === this.folder) void this.audit(folder);
      else fs.stale = true;
    }
  }

  // evidenceMoved audits again a folder whose evidence is no longer what
  // its last audit took: a run was chosen or dropped in Runs, or a newer
  // run matches the tree.
  async evidenceMoved(showing: boolean): Promise<void> {
    for (const [folder, fs] of this.folders) {
      if (fs.state.kind === "idle" || fs.busy || fs.moving) continue;
      fs.moving = true;
      try {
        const chosen = this.deps.evidence?.list(folder) ?? [];
        if (chosen.length === 0 && fs.ranOwn) continue;
        const wants =
          chosen.length > 0
            ? chosen
            : [await this.deps.defaultEvidence?.(folder)].filter(
                (p): p is EvidencePick => !!p,
              );
        if (this.disposed || fs.busy || fs.used === undefined) continue;
        if (idsOf(wants) !== fs.used) this.runFinished([folder], showing);
      } finally {
        fs.moving = false;
      }
    }
  }

  view(): ChangeView {
    const folder = this.folder;
    const all = this.deps.folders();
    const folders = all.map((f) => ({
      path: f,
      label: path.basename(f),
      selected: f === folder,
    }));
    const none: ChangeView = {
      state: { kind: "idle" },
      busy: false,
      folders,
      evidence: [],
      canRun: () => false,
      canOpen: () => false,
    };
    if (!folder) return none;
    const fs = this.stateOf(folder);
    let state = fs.state;
    if (state.kind === "doc" && fs.doc) {
      const accepted = this.acceptance.accepted(
        folder,
        fs.doc.head.commit ?? "",
      );
      state = {
        kind: "doc",
        model: buildChangeModel(fs.doc, (k) => accepted.has(k)),
        doc: fs.doc,
        exitCode: fs.exitCode ?? null,
        stopped: fs.stopped,
      };
    }
    const accepted = fs.doc
      ? this.acceptance.accepted(folder, fs.doc.head.commit ?? "")
      : new Set<string>();
    const chosen = this.deps.evidence?.list(folder) ?? [];
    const evidence =
      chosen.length > 0
        ? chosen.map((p) => ({
            id: p.id,
            label: p.label,
            missing: !existsSync(p.file),
          }))
        : fs.autoEvidence
          ? [
              {
                id: fs.autoEvidence.id,
                label: fs.autoEvidence.label,
                missing: !existsSync(fs.autoEvidence.file),
                auto: true,
              },
            ]
          : [];
    return {
      state,
      busy: fs.busy,
      folders,
      evidence,
      coverage: fs.coverage,
      accepted: (k) => accepted.has(k),
      baseLabel: fs.baseLabel,
      discovery: fs.supportsBaselines ? !fs.discoveryOff : undefined,
      artifact: fs.baseEvidence
        ? {
            name: path.basename(fs.baseEvidence),
            missing: !existsSync(fs.baseEvidence),
          }
        : undefined,
      notice: fs.notice,
      canOpen: (key) => fs.targets.has(key),
      canRun: (key) => {
        const r = fs.runs.get(key);
        return !!r && !!this.deps.hasPackage?.(r.package);
      },
    };
  }

  // audit runs the folder's audit, one at a time: asked again while one
  // runs, it runs once more after it, with a run if either asked for one.
  async audit(folder: string, mode: AuditMode = "static"): Promise<void> {
    if (this.disposed) return;
    const fs = this.stateOf(folder);
    if (fs.busy) {
      fs.again = fs.again === "run" ? "run" : mode;
      return;
    }
    fs.busy = mode;
    fs.stale = false;
    fs.cancelled = false;
    fs.notice = undefined;
    this.deps.changed();
    const session = sessions.add({
      kind: mode === "run" ? "audit --run" : "audit",
      folder,
      target: fs.baseLabel ? `against ${fs.baseLabel}` : "the working tree",
      stop: () => this.cancel(folder),
    });
    try {
      await this.auditNow(folder, fs, mode);
      fs.ranOwn = mode === "run";
    } catch (err: unknown) {
      const message = err instanceof Error ? err.message : String(err);
      if (fs.cancelled) {
        fs.notice = fs.doc
          ? "The audit was stopped; this is the last one that finished."
          : "The audit was stopped.";
        this.deps.log.info(`[change] stopped: ${message}`);
      } else {
        this.deps.log.error(`[change] ${message}`);
        fs.state = { kind: "error", message };
      }
    } finally {
      session.dispose();
      fs.busy = false;
      fs.child = undefined;
      if (!this.disposed) this.deps.changed();
    }
    const again = fs.again;
    fs.again = undefined;
    if (again && !this.disposed && !fs.cancelled) {
      await this.audit(folder, again);
      return;
    }
    for (const w of fs.waiters.splice(0)) w();
  }

  // idle resolves once no audit of the folder runs.
  private idle(folder: string): Promise<void> {
    const fs = this.stateOf(folder);
    if (!fs.busy) return Promise.resolve();
    return new Promise((resolve) => fs.waiters.push(resolve));
  }

  // auditMarkdown is the folder's audit as the CLI writes it in Markdown,
  // for a language model tool. It takes the folder's one audit slot, as
  // the scope's own audits do, and the same base, patterns and evidence;
  // base names another ref. What the CLI cannot do is said in plain words.
  async auditMarkdown(
    folder: string,
    opts: { base?: string; run?: boolean },
  ): Promise<string> {
    const mode: AuditMode = opts.run ? "run" : "static";
    let fs = this.stateOf(folder);
    while (fs.busy) {
      await this.idle(folder);
      fs = this.stateOf(folder);
    }
    fs.busy = mode;
    fs.cancelled = false;
    this.deps.changed();
    const session = sessions.add({
      kind: opts.run ? "audit --run" : "audit",
      folder,
      target: "for a language model tool",
      stop: () => this.cancel(folder),
    });
    try {
      if (!(await gitToplevel(folder)))
        return "This folder is not in a git checkout, so there is no base to audit against.";
      const ref = opts.base ?? (await this.resolveBase(folder))?.ref;
      if (!ref)
        return "No base to audit against: the checkout has no remote default branch. Name a base ref.";
      if (!fs.cliOk && !(await this.checkCli(folder, fs))) {
        const st = fs.state as ChangeState;
        if (st.kind === "oldCli")
          return `This folder's gotest CLI${st.version ? ` (${st.version})` : ""} has no audit command; it needs ${st.floor}. ${st.advice}`;
        if (st.kind === "newSchema")
          return `This folder's CLI writes audit schema ${st.schema}; this extension reads ${st.supported}. Update the extension.`;
        return "This folder's gotest CLI cannot audit.";
      }
      const patterns = (await this.deps.patternsFor?.(folder)) ?? [];
      const args = ["audit", `--base=${ref}`, "--format=md"];
      if (opts.run) args.push("--run");
      args.push(
        ...(await this.evidenceArgs(folder, fs, !!opts.run)),
        ...patterns,
      );
      let cmd;
      try {
        cmd = await buildCliCommand(args, folder, this.deps.log);
      } catch (err: unknown) {
        offerCliUpgrade(err);
        return err instanceof Error ? err.message : String(err);
      }
      this.deps.log.info(
        `[change] ${cmd.bin} ${cmd.args.join(" ")} (cwd ${folder}, tool)`,
      );
      const out = await this.spawnAudit(folder, fs, cmd.bin, cmd.args, mode);
      if (out.stdout.trim()) return out.stdout;
      return (
        stripGoRunExitEcho(out.stderr) ||
        `gotest audit exited with code ${out.code}`
      );
    } catch (err: unknown) {
      return err instanceof Error ? err.message : String(err);
    } finally {
      session.dispose();
      fs.busy = false;
      fs.child = undefined;
      // The scope's document may now be older than the tree's.
      if (opts.run) fs.stale = true;
      this.release(folder, fs);
    }
  }

  // release hands the slot to an audit asked for meanwhile, or to whoever
  // waits for the folder to be idle.
  private release(folder: string, fs: FolderState): void {
    if (this.disposed) return;
    this.deps.changed();
    const again = fs.again;
    fs.again = undefined;
    if (again && !fs.cancelled) {
      void this.audit(folder, again);
      return;
    }
    for (const w of fs.waiters.splice(0)) w();
  }

  // cancel stops the folder's audit, and the run it started.
  cancel(folder: string): void {
    const fs = this.folders.get(folder);
    if (!fs?.busy) return;
    fs.cancelled = true;
    fs.again = undefined;
    void fs.child?.terminate(fs.busy === "run" ? "teardown" : "prompt");
  }

  private async auditNow(
    folder: string,
    fs: FolderState,
    mode: AuditMode,
  ): Promise<void> {
    fs.toplevel = await gitToplevel(folder);
    if (!fs.toplevel) {
      fs.state = { kind: "notGit" };
      return;
    }
    const base = await this.resolveBase(folder);
    if (!base) {
      fs.baseLabel = undefined;
      fs.state = { kind: "noBase" };
      return;
    }
    fs.baseRef = base.ref;
    fs.baseLabel = base.label;

    if (!fs.cliOk && !(await this.checkCli(folder, fs))) return;

    const patterns = (await this.deps.patternsFor?.(folder)) ?? [];
    const args = ["audit", `--base=${base.ref}`, "--format=json"];
    if (mode === "run") args.push("--run");
    args.push(...(await this.evidenceArgs(folder, fs, mode === "run")));
    let cmd;
    try {
      cmd = await buildCliCommand(
        [...args, ...patterns],
        folder,
        this.deps.log,
      );
    } catch (err: unknown) {
      offerCliUpgrade(err);
      throw err;
    }
    this.deps.log.info(
      `[change] ${cmd.bin} ${cmd.args.join(" ")} (cwd ${folder})`,
    );
    const out = await this.spawnAudit(folder, fs, cmd.bin, cmd.args, mode);
    const outcome = interpretAuditExit(out.code, out.stdout, out.stderr);
    if (!outcome.ok) {
      fs.state = { kind: "error", message: outcome.message };
      return;
    }
    fs.doc = outcome.doc;
    fs.fullAudit = out.stdout;
    fs.exitCode = outcome.exitCode;
    fs.stopped = out.stopped;
    if (out.stopped) fs.notice = STOPPED_NOTICE;
    const model = buildChangeModel(outcome.doc);
    fs.targets = this.place(folder, fs.toplevel, outcome.doc, model);
    fs.runs = runsOf(model);
    const review = fs.doc.review;
    if (review?.run && review.package)
      fs.runs.set("review", { package: review.package, run: review.run });
    fs.state = {
      kind: "doc",
      model,
      doc: outcome.doc,
      exitCode: outcome.exitCode,
      stopped: out.stopped,
    };
  }

  // evidenceArgs are --evidence for each chosen run whose file is there;
  // without a choice, the newest run that matches the tree.
  private async evidenceArgs(
    folder: string,
    fs: FolderState,
    run = false,
  ): Promise<string[]> {
    const chosen = this.deps.evidence?.list(folder) ?? [];
    fs.autoEvidence = undefined;
    let picks = chosen;
    if (chosen.length === 0 && !(run && fs.baseEvidence)) {
      const auto = await this.deps.defaultEvidence?.(folder);
      if (auto) {
        fs.autoEvidence = auto;
        picks = [auto];
      }
    }
    fs.used = idsOf(picks);
    const there = picks.filter((p) => existsSync(p.file));
    // When running against a baseline, the audit's own run is the head.
    // Adding an automatically chosen historical run would make it ambiguous.
    const base = fs.baseEvidence;
    const args = there.map((p) => `--evidence=${p.file}`);
    const compact = base?.toLowerCase().endsWith(".baseline");
    const missingHead = chosen.length > 0 && there.length !== chosen.length;
    if (base && existsSync(base) && !compact) {
      args.push(`--base-evidence=${base}`);
    } else if (compact && !fs.supportsBaselines) {
      fs.notice = "Update the folder's gotest CLI to read compact baselines.";
    } else if (compact && run) {
      fs.notice = "Refresh after a complete run to compare a compact baseline.";
    } else if (fs.supportsBaselines && !run) {
      // Never silently substitute history for a missing manual selection.
      if (base || missingHead || fs.discoveryOff) {
        const choice = base && existsSync(base) && !missingHead ? base : "off";
        args.push(`--baseline=${choice}`);
      }
    }
    // The first run whose profile holds a block gives the coverage; an audit that
    // runs the change takes its own.
    fs.coverage = undefined;
    const covered = run
      ? undefined
      : there.find((p) => coverProfileFor(p.file));
    if (covered) {
      fs.coverage = covered.label;
      args.push(`--coverage=${coverProfileFor(covered.file)}`);
    }
    return args;
  }

  // checkCli asks the folder's CLI what it can do before the first audit:
  // one without audit would read the word as a package to test. A CLI that
  // predates `version --json` answers with its version line.
  private async checkCli(folder: string, fs: FolderState): Promise<boolean> {
    let caps;
    try {
      caps = await queryCliCapabilities(folder, this.deps.log);
    } catch (err: unknown) {
      offerCliUpgrade(err);
      throw err;
    }
    const schema = caps?.schemas.audit;
    if (caps?.json && caps.commands.includes("audit") && schema !== undefined) {
      if (schema > AUDIT_SCHEMA) {
        fs.state = {
          kind: "newSchema",
          version: caps.version,
          schema,
          supported: AUDIT_SCHEMA,
        };
        return false;
      }
      fs.supportsBaselines = caps.schemas.reviewBaseline === 1;
      fs.cliOk = true;
      return true;
    }
    fs.upgrade = await pinnedBelow(folder, AUDIT_CLI_VERSION, this.deps.log);
    fs.state = {
      kind: "oldCli",
      version: caps?.version,
      floor: AUDIT_CLI_VERSION,
      advice: `Run: go get -tool ${cliPackagePath(folder)}@${AUDIT_CLI_VERSION}`,
      canUpgrade: !!fs.upgrade,
    };
    return false;
  }

  // spawnAudit runs one audit. A plain one has a budget; one with a run
  // runs tests, so it runs until it ends or is cancelled: a stop on its
  // stdin gives its fixtures their teardown, and the audit still writes
  // its document; the signals are the fallback after the kill timeout.
  private async spawnAudit(
    folder: string,
    fs: FolderState,
    bin: string,
    args: string[],
    mode: AuditMode,
  ): Promise<{
    code: number | null;
    stdout: string;
    stderr: string;
    stopped: boolean;
  }> {
    if (fs.cancelled) throw new Error("audit stopped");
    const budgetSeconds = auditTimeoutSeconds(folder);
    const control = mode === "run";
    const mc = new ManagedChild(bin, args, {
      cwd: folder,
      kind: control ? "audit-run" : "audit",
      control,
      onFinished: (line) => this.deps.log.info(`[change] ${line}`),
    });
    fs.child = mc;
    let stdout = "";
    let stderr = "";
    let timedOut = false;
    let spawnError: Error | undefined;
    mc.child.stdout?.on("data", (chunk: string) => (stdout += chunk));
    mc.child.stderr?.on("data", (chunk: string) => {
      stderr += chunk;
      if (stderr.length > 2 * STDERR_KEEP) stderr = stderr.slice(-STDERR_KEEP);
    });
    mc.child.on("error", (err: Error) => (spawnError = err));
    // A control child's stdin stays open for the stop line.
    if (!control) {
      mc.child.stdin?.on("error", () => {});
      mc.child.stdin?.end();
    }
    const budget =
      mode === "static"
        ? setTimeout(() => {
            timedOut = true;
            void mc.terminate("prompt");
          }, budgetSeconds * 1000)
        : undefined;
    try {
      const { code } = await mc.exited;
      if (spawnError) throw spawnError;
      if (timedOut) throw new Error(`audit timed out after ${budgetSeconds}s`);
      if (this.disposed) throw new Error("audit stopped");
      if (!fs.cancelled) return { code, stdout, stderr, stopped: false };
      // Stopped through its stdin, the run's audit is still a document.
      if (control && code === AUDIT_STOPPED_EXIT && stdout.trim())
        return { code, stdout, stderr, stopped: true };
      throw new Error("audit stopped");
    } finally {
      clearTimeout(budget);
      mc.dispose();
    }
  }

  // place puts each side of each row's file on disk, under its module's
  // directory as the document gives it.
  private place(
    folder: string,
    toplevel: string,
    doc: AuditDocument,
    model: ReturnType<typeof buildChangeModel>,
  ): Map<string, Placed> {
    const dirs = new Map(doc.moduleDirs.map((m) => [m.path, m.dir]));
    const out = new Map<string, Placed>();
    for (const [key, t] of targetsOf(doc, model)) {
      const dir = t.module !== undefined ? dirs.get(t.module) : undefined;
      if (dir === undefined) continue;
      const side = (loc: AuditLocation | undefined): PlacedSide | undefined => {
        if (!loc?.file) return undefined;
        const abs = path.join(
          folder,
          ...dir.split("/"),
          ...loc.file.split("/"),
        );
        const rel = path.relative(toplevel, abs).split(path.sep).join("/");
        return { abs, rel, loc };
      };
      const placed = { base: side(t.base), head: side(t.head) };
      if (placed.base || placed.head) out.set(key, placed);
    }
    return out;
  }

  private choices(): Record<string, BaseChoice> {
    const v = this.deps.memento.get<Record<string, BaseChoice>>(BASE_KEY);
    return v && typeof v === "object" ? v : {};
  }

  // resolveBase is the folder's base: the one chosen, else the merge-base of
  // HEAD with the remote default branch. The CLI is given the ref.
  async resolveBase(
    folder: string,
  ): Promise<{ ref: string; label: string } | undefined> {
    const chosen = this.choices()[folder];
    const choice: BaseChoice | undefined =
      chosen ??
      (await defaultBranch(folder).then((ref) =>
        ref ? { ref, mergeBase: true } : undefined,
      ));
    if (!choice) return undefined;
    if (!choice.mergeBase) return { ref: choice.ref, label: choice.ref };
    const mb = await mergeBase(folder, choice.ref);
    if (!mb) return { ref: choice.ref, label: choice.ref };
    return {
      ref: mb,
      label: `merge-base with ${choice.ref} (${mb})`,
    };
  }

  async setBase(folder: string, choice: BaseChoice | undefined): Promise<void> {
    const all = this.choices();
    if (choice) all[folder] = choice;
    else delete all[folder];
    await this.deps.memento.update(BASE_KEY, all);
  }

  // chooseBase lets the user pick the folder's base: the merge-base with the
  // default branch, a branch or tag, or any ref typed in.
  async chooseBase(folder: string): Promise<void> {
    if (!(await gitToplevel(folder))) return;
    const def = await defaultBranch(folder);
    type Item = vscode.QuickPickItem & { choice?: BaseChoice };
    const fixed: Item[] = [];
    if (def) {
      fixed.push({
        label: `$(git-merge) merge-base with ${def}`,
        description: "default",
        choice: { ref: def, mergeBase: true },
      });
    }
    const refs: Item[] = (await listRefs(folder)).map((ref) => ({
      label: ref,
      choice: { ref, mergeBase: false },
    }));
    const pick = vscode.window.createQuickPick<Item>();
    pick.title = "Audit against which base?";
    pick.placeholder = "A branch, tag or commit; type any ref";
    pick.items = [...fixed, ...refs];
    pick.onDidChangeValue((value) => {
      const typed = value.trim();
      const exact = refs.some((r) => r.label === typed);
      pick.items =
        typed && !exact
          ? [
              {
                label: typed,
                description: "use this ref",
                choice: { ref: typed, mergeBase: false },
              },
              ...fixed,
              ...refs,
            ]
          : [...fixed, ...refs];
    });
    const choice = await new Promise<BaseChoice | undefined>((resolve) => {
      pick.onDidAccept(() => {
        resolve(pick.selectedItems[0]?.choice);
        pick.hide();
      });
      pick.onDidHide(() => resolve(undefined));
      pick.show();
    });
    pick.dispose();
    if (!choice) return;
    await this.setBase(folder, choice);
    await this.audit(folder);
  }

  // act answers a click on a row or a button of the scope.
  async act(msg: {
    act?: unknown;
    key?: unknown;
    folder?: unknown;
  }): Promise<void> {
    const folder = this.folder;
    if (msg.act === "folder" && typeof msg.folder === "string") {
      this.select(msg.folder);
      this.deps.changed();
      this.ensure();
      return;
    }
    if (!folder) return;
    const fs = this.stateOf(folder);
    const key = typeof msg.key === "string" ? msg.key : "";
    switch (msg.act) {
      case "refresh":
        if (fs.state.kind === "oldCli" || fs.state.kind === "newSchema")
          fs.cliOk = false;
        await this.audit(folder);
        return;
      case "auditRun":
        await this.audit(folder, "run");
        return;
      case "cancel":
        this.cancel(folder);
        return;
      case "chooseArtifact": {
        const picked = await vscode.window.showOpenDialog({
          canSelectMany: false,
          canSelectFiles: true,
          canSelectFolders: false,
          title: fs.supportsBaselines
            ? "Choose a gotest .baseline file or saved base stream"
            : "Choose the saved gotest run for the comparison base",
          openLabel: "Use as base evidence",
        });
        if (picked?.[0]) {
          fs.discoveryOff = false;
          fs.baseEvidence = picked[0].fsPath;
          await this.audit(folder);
        }
        return;
      }
      case "clearArtifact":
        fs.baseEvidence = undefined;
        await this.audit(folder);
        return;
      case "toggleDiscovery":
        if (fs.supportsBaselines && !fs.baseEvidence) {
          fs.discoveryOff = !fs.discoveryOff;
          await this.audit(folder);
        }
        return;
      case "fullAudit":
        if (fs.fullAudit) {
          const doc = await vscode.workspace.openTextDocument({
            language: "json",
            content: JSON.stringify(JSON.parse(fs.fullAudit), null, 2),
          });
          await vscode.window.showTextDocument(doc, { preview: true });
        }
        return;
      case "chooseBase":
        await this.chooseBase(folder);
        return;
      case "upgrade":
        if (fs.upgrade) offerCliUpgrade(fs.upgrade);
        return;
      case "dropEvidence":
        if (key) await this.deps.evidence?.remove(folder, key);
        return;
      case "accept":
        if (!fs.doc || !key) return;
        await this.acceptance.toggle(folder, fs.doc.head.commit ?? "", key);
        this.deps.changed();
        return;
      case "acceptAll": {
        // A routine group, by its id: all of it accepted, or all reopened
        // once every row is.
        if (!fs.doc || !key) return;
        const group = buildChangeTab(this.view()).routine.find(
          (g) => g.id === key,
        );
        if (!group) return;
        const head = fs.doc.head.commit ?? "";
        const all = group.accepted === group.count;
        const have = this.acceptance.accepted(folder, head);
        for (const k of group.keys)
          if (have.has(k) === all)
            await this.acceptance.toggle(folder, head, k);
        this.deps.changed();
        return;
      }
      case "run": {
        const r = fs.runs.get(key);
        if (r) await this.deps.runTest?.(r.package, r.run);
        return;
      }
      case "openDiff":
        await this.openDiff(fs, key);
        return;
      case "openSource":
        await this.openSource(fs, key);
        return;
    }
  }

  private baseUri(fs: FolderState, side: PlacedSide): vscode.Uri {
    const commit = fs.doc?.base.commit || fs.baseRef || "";
    return vscode.Uri.file(side.abs).with({
      scheme: BASE_SCHEME,
      query: baseQuery({ toplevel: fs.toplevel ?? "", commit, path: side.rel }),
    });
  }

  private emptyUri(side: PlacedSide): vscode.Uri {
    return vscode.Uri.file(side.abs).with({
      scheme: BASE_SCHEME,
      query: baseQuery({ toplevel: "", commit: "", path: side.rel }),
    });
  }

  private range(loc: AuditLocation): vscode.Range | undefined {
    if (loc.line <= 0) return undefined;
    return new vscode.Range(
      loc.line - 1,
      0,
      Math.max(loc.endLine, loc.line) - 1,
      0,
    );
  }

  // openDiff opens the file as the base had it beside the working tree's:
  // the base's lines revealed on the left, the head's selected on the right.
  // A side the row lacks shows its file as the other side names it.
  private async openDiff(fs: FolderState, key: string): Promise<void> {
    const t = fs.targets.get(key);
    if (!t) return;
    const leftSide = (t.base ?? t.head)!;
    const rightSide = (t.head ?? t.base)!;
    const left = this.baseUri(fs, leftSide);
    const right = existsSync(rightSide.abs)
      ? vscode.Uri.file(rightSide.abs)
      : this.emptyUri(rightSide);
    const base = fs.doc?.base.commit || fs.baseRef?.slice(0, 8) || "base";
    const selection = t.head ? this.range(t.head.loc) : undefined;
    await vscode.commands.executeCommand(
      "vscode.diff",
      left,
      right,
      `${path.basename(rightSide.abs)} (${base} ↔ working tree)`,
      { preview: true, selection },
    );
    const lines = t.base ? this.range(t.base.loc) : undefined;
    if (!lines) return;
    const editor = vscode.window.visibleTextEditors.find(
      (e) => e.document.uri.toString() === left.toString(),
    );
    if (!editor) return;
    editor.revealRange(
      lines,
      vscode.TextEditorRevealType.InCenterIfOutsideViewport,
    );
    if (!t.head)
      editor.selection = new vscode.Selection(lines.start, lines.end);
  }

  // openSource opens a row's lines: the working tree's, or the base's copy
  // of what the head no longer has.
  private async openSource(fs: FolderState, key: string): Promise<void> {
    const t = fs.targets.get(key);
    if (!t) return;
    const side = (t.head ?? t.base)!;
    const uri = t.head ? vscode.Uri.file(side.abs) : this.baseUri(fs, side);
    const lines = this.range(side.loc);
    await vscode.window.showTextDocument(uri, {
      preview: true,
      selection: lines,
    });
  }

  dispose(): void {
    this.disposed = true;
    for (const fs of this.folders.values())
      void fs.child?.terminate(fs.busy === "run" ? "teardown" : "prompt");
  }
}
