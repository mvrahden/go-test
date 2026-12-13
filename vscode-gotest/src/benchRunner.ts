// benchRunner drives `gotest bench --json` for the Bench run profile and the
import { linkedSession } from "./sessions.js";
// bench CodeLenses. Benchmarks are deliberate acts: nothing here hooks into
// save events or watch mode, and invocations run strictly serially — timing
// numbers taken in parallel are noise.

import * as vscode from "vscode";
import { spawn } from "node:child_process";
import { mkdtemp, rm } from "node:fs/promises";
import * as os from "node:os";
import * as path from "node:path";
import type { GoTestController } from "./testController.js";
import type { DiscoveryCache } from "./discovery.js";
import { withoutExternalId } from "./types.js";
import { ManagedChild } from "./managedChild.js";
import { markFailedRun, type RunEnd } from "./runnerUtils.js";
import {
  buildCliCommand,
  buildBenchArgs,
  formatCliCommand,
  offerCliUpgrade,
  stripGoRunExitEcho,
  type CliCommand,
} from "./cli.js";
import {
  parseBenchReport,
  formatBenchAnnotation,
  type BenchReport,
} from "./benchReport.js";
import type { BenchResultStore } from "./benchResultStore.js";

export interface BenchTarget {
  importPath: string;
  suiteName: string;
  /** Absent = every benchmark method in the suite. */
  methodName?: string;
  /**
   * go test -count: repetitions per benchmark. The CLI harvests one sample
   * per rep, and its significance machinery consumes them natively — this
   * is how a "stable" run gets an honest mean ± spread with zero TS stats.
   */
  count?: number;
}

/**
 * planBenchInvocations dedups a selection into the runs actually needed: a
 * suite-level target subsumes its method-level targets, and duplicates
 * collapse. Order is preserved (first occurrence wins) because benchmarks
 * run serially and the user watches them land one by one.
 */
export function planBenchInvocations(targets: BenchTarget[]): BenchTarget[] {
  const suiteLevel = new Set<string>();
  for (const t of targets) {
    if (!t.methodName) suiteLevel.add(`${t.importPath}/${t.suiteName}`);
  }
  const seen = new Set<string>();
  const plan: BenchTarget[] = [];
  for (const t of targets) {
    const suiteKey = `${t.importPath}/${t.suiteName}`;
    if (t.methodName && suiteLevel.has(suiteKey)) continue;
    const key = t.methodName ? `${suiteKey}/${t.methodName}` : suiteKey;
    if (seen.has(key)) continue;
    seen.add(key);
    plan.push(t);
  }
  return plan;
}

/**
 * benchTargetFromItemId decodes a benchmark TestItem id
 * ("<importPath>/<Suite>/<BenchmarkMethod>"). Import paths contain slashes,
 * suite and method names never do, so splitting from the right is exact.
 * An external twin's marker is dropped: go test knows both by one name.
 */
export function benchTargetFromItemId(id: string): BenchTarget | undefined {
  const parts = withoutExternalId(id).split("/");
  if (parts.length < 3) return undefined;
  const methodName = parts[parts.length - 1];
  const suiteName = parts[parts.length - 2];
  const importPath = parts.slice(0, -2).join("/");
  if (!methodName.startsWith("Benchmark")) return undefined;
  return { importPath, suiteName, methodName };
}

export type ProfileKind = "cpu" | "mem";

/**
 * buildProfileArgs is the profiling variant of a bench invocation: the same
 * scoped run plus go test's own -cpuprofile/-memprofile, written into a
 * caller-owned directory (absolute path — the suite subprocess runs in the
 * package dir, and profiles must never land in the source tree).
 */
export function buildProfileArgs(
  target: BenchTarget,
  kind: ProfileKind,
  outDir: string,
): string[] {
  const args = buildBenchArgs(
    target.importPath,
    target.suiteName,
    target.methodName,
  );
  args.push(`-${kind}profile=${outDir}/${kind}.pprof`);
  args.push("--json");
  return args;
}

export class BenchRunner {
  private active: vscode.CancellationTokenSource | undefined;

  constructor(
    private readonly controller: GoTestController,
    private readonly cache: DiscoveryCache,
    private readonly store: BenchResultStore,
    private readonly outputChannel: vscode.LogOutputChannel,
    /** Called with every parsed report — gate diagnostics hang off this. */
    private readonly onReport?: (report: BenchReport) => void,
  ) {}

  dispose(): void {
    this.active?.cancel();
    this.active = undefined;
  }

  /** Handler for the tag-scoped "Bench" run profile. */
  async runProfile(
    request: vscode.TestRunRequest,
    token: vscode.CancellationToken,
  ): Promise<void> {
    const items = (request.include ?? []).filter((i) =>
      i.tags.some((t) => t.id === "benchmark"),
    );
    if (items.length === 0) return;

    const targets: BenchTarget[] = [];
    const byKey = new Map<string, vscode.TestItem>();
    for (const item of items) {
      const target = benchTargetFromItemId(item.id);
      if (!target) continue;
      targets.push(target);
      byKey.set(item.id, item);
    }

    // The selected items a target covers.
    const itemsOf = (target: BenchTarget): vscode.TestItem[] =>
      items.filter((item) => {
        const t = benchTargetFromItemId(item.id);
        return (
          t !== undefined &&
          t.importPath === target.importPath &&
          t.suiteName === target.suiteName &&
          (!target.methodName || t.methodName === target.methodName)
        );
      });

    const run = this.controller.createTestRun(request, "Go Bench Run");
    for (const item of items) run.started(item);
    try {
      await this.execute(planBenchInvocations(targets), token, {
        onResult: (importPath, suiteName, methodName, ok, message) => {
          const item = byKey.get(`${importPath}/${suiteName}/${methodName}`);
          if (!item) return;
          if (ok) {
            run.passed(item);
          } else {
            run.failed(item, new vscode.TestMessage(message ?? "bench failed"));
          }
        },
        onError: (target, message) => {
          for (const item of itemsOf(target)) {
            run.errored(item, new vscode.TestMessage(message));
          }
        },
        onEnd: (target, end) => {
          markFailedRun(run, itemsOf(target), end);
        },
      });
    } finally {
      run.end();
    }
  }

  /** Entry point for the bench CodeLenses and commands. */
  async runTarget(target: BenchTarget): Promise<void> {
    const cts = new vscode.CancellationTokenSource();
    this.active?.cancel();
    this.active = cts;
    try {
      await this.execute([target], cts.token, {});
    } finally {
      if (this.active === cts) this.active = undefined;
      cts.dispose();
    }
  }

  /**
   * profileTarget runs one scoped benchmark with go test's own profiler and
   * opens `go tool pprof -http` on the result. The profile lands in a fresh
   * temp directory, never in the source tree; the run's numbers are recorded
   * like any other bench run.
   */
  async profileTarget(target: BenchTarget, kind: ProfileKind): Promise<void> {
    const workspaceDir = this.cache.getWorkspaceDir(target.importPath);
    if (!workspaceDir) {
      vscode.window.showErrorMessage(
        `gotest bench: no workspace dir for ${target.importPath}`,
      );
      return;
    }

    const outDir = await mkdtemp(path.join(os.tmpdir(), "gotest-bench-prof-"));
    // Removed when the run fails or is cancelled, and once pprof, which reads
    // the profile, has exited.
    const removeOutDir = () =>
      rm(outDir, { recursive: true, force: true }).catch(() => {});
    if (!(await this.runProfiled(target, kind, workspaceDir, outDir))) {
      await removeOutDir();
      return;
    }

    const profile = path.join(outDir, `${kind}.pprof`);
    // pprof owns its lifetime: it picks a free port and opens the browser.
    // Detached on purpose — closing the editor must not kill the analysis.
    const pprof = spawn("go", ["tool", "pprof", "-http=127.0.0.1:0", profile], {
      cwd: workspaceDir,
      detached: true,
      stdio: "ignore",
    });
    pprof.on("exit", removeOutDir);
    pprof.on("error", removeOutDir);
    pprof.unref();
    this.outputChannel.info(`[bench] pprof UI launched for ${profile}`);
  }

  /**
   * runProfiled runs the profiling bench invocation into outDir and records
   * its numbers. It reports whether a profile is there to open: false when
   * the run failed or was cancelled.
   */
  private async runProfiled(
    target: BenchTarget,
    kind: ProfileKind,
    workspaceDir: string,
    outDir: string,
  ): Promise<boolean> {
    let cmd: CliCommand;
    try {
      cmd = await buildCliCommand(
        buildProfileArgs(target, kind, outDir),
        workspaceDir,
        this.outputChannel,
      );
    } catch (err: unknown) {
      if (offerCliUpgrade(err)) return false;
      const message = err instanceof Error ? err.message : String(err);
      vscode.window.showErrorMessage(`gotest bench: ${message}`);
      return false;
    }
    this.outputChannel.info(`[bench] ${formatCliCommand(cmd)}`);

    const cts = new vscode.CancellationTokenSource();
    this.active?.cancel();
    this.active = cts;
    try {
      const { stdout, stderr, code } = await this.spawnBench(
        cmd,
        workspaceDir,
        cts.token,
      );
      if (cts.token.isCancellationRequested) return false;
      if (stderr.trim()) this.outputChannel.warn(stderr.trimEnd());
      if (!stdout.trim()) {
        throw new Error(`gotest bench exited with code ${code}`);
      }
      this.recordAndLog(parseBenchReport(stdout));
      return true;
    } catch (err: unknown) {
      const message = err instanceof Error ? err.message : String(err);
      vscode.window.showErrorMessage(`gotest bench failed: ${message}`);
      return false;
    } finally {
      if (this.active === cts) this.active = undefined;
      cts.dispose();
    }
  }

  /**
   * saveBaseline runs every benchmark in the workspace and saves a baseline.
   * The path comes from bench.baseline in .gotest.yml — resolved by the CLI,
   * never parsed here — with a save dialog as the fallback when the project
   * has no configured baseline.
   */
  async saveBaseline(workspaceDir: string): Promise<void> {
    const first = await this.runWorkspace(workspaceDir, ["--save="]);
    if (first.ok) {
      vscode.window.showInformationMessage("Bench baseline saved.");
      return;
    }
    if (first.upgradeOffered) return;
    if (!/--save needs a path/.test(first.error)) {
      vscode.window.showErrorMessage(`gotest bench failed: ${first.error}`);
      return;
    }
    const picked = await vscode.window.showSaveDialog({
      title: "Save Bench Baseline",
      filters: { "Bench baseline": ["json"] },
    });
    if (!picked) return;
    const second = await this.runWorkspace(workspaceDir, [
      `--save=${picked.fsPath}`,
    ]);
    if (second.ok) {
      vscode.window.showInformationMessage(
        `Bench baseline saved to ${picked.fsPath}.`,
      );
    } else if (!second.upgradeOffered) {
      vscode.window.showErrorMessage(`gotest bench failed: ${second.error}`);
    }
  }

  /**
   * compareBaseline runs every benchmark in the workspace and compares. The
   * CLI compares against bench.baseline automatically when configured; when
   * the run comes back without deltas, the user picks a baseline file and
   * the comparison reruns explicitly.
   */
  async compareBaseline(workspaceDir: string): Promise<void> {
    let outcome = await this.runWorkspace(workspaceDir, []);
    if (outcome.ok && !outcome.report.deltas) {
      const picked = await vscode.window.showOpenDialog({
        title: "Compare vs Bench Baseline",
        canSelectMany: false,
        filters: { "Bench baseline": ["json"] },
      });
      if (!picked || picked.length === 0) return;
      outcome = await this.runWorkspace(workspaceDir, [
        `--against=${picked[0].fsPath}`,
      ]);
    }
    if (!outcome.ok) {
      if (!outcome.upgradeOffered) {
        vscode.window.showErrorMessage(`gotest bench failed: ${outcome.error}`);
      }
      return;
    }

    const deltas = outcome.report.deltas ?? [];
    const significant = deltas.filter((d) => d.significant).length;
    const gate = outcome.report.gate;
    if (gate?.breached) {
      vscode.window.showWarningMessage(
        `Benchmark limit exceeded: ${gate.worstKey} is ${gate.worstPct.toFixed(1)}% worse than its baseline (limit ${gate.thresholdPct}%).`,
      );
    } else {
      vscode.window.showInformationMessage(
        `Compared ${deltas.length} benchmark${deltas.length === 1 ? "" : "s"}: ${
          significant === 0
            ? "no significant change"
            : `${significant} significant change${significant === 1 ? "" : "s"}`
        }.`,
      );
    }
  }

  /**
   * runWorkspace runs `gotest bench ./... --json` with extra flags in one
   * workspace, records the report, and surfaces the outcome to the caller
   * instead of the UI — the baseline commands own their own messaging.
   */
  private async runWorkspace(
    workspaceDir: string,
    extra: string[],
  ): Promise<
    | { ok: true; report: BenchReport }
    | { ok: false; error: string; upgradeOffered?: boolean }
  > {
    let cmd: CliCommand;
    try {
      cmd = await buildCliCommand(
        ["bench", "./...", ...extra, "--json"],
        workspaceDir,
        this.outputChannel,
      );
    } catch (err: unknown) {
      return {
        ok: false,
        error: err instanceof Error ? err.message : String(err),
        upgradeOffered: offerCliUpgrade(err),
      };
    }
    this.outputChannel.info(`[bench] ${formatCliCommand(cmd)}`);

    const cts = new vscode.CancellationTokenSource();
    this.active?.cancel();
    this.active = cts;
    try {
      const { stdout, stderr, code } = await this.spawnBench(
        cmd,
        workspaceDir,
        cts.token,
      );
      if (stderr.trim()) this.outputChannel.warn(stderr.trimEnd());
      if (!stdout.trim()) {
        return {
          ok: false,
          error: stderr.trim() || `gotest bench exited with code ${code}`,
        };
      }
      const report = parseBenchReport(stdout);
      this.recordAndLog(report);
      return { ok: true, report };
    } catch (err: unknown) {
      const message = err instanceof Error ? err.message : String(err);
      this.outputChannel.error(`[bench] failed: ${message}`);
      return { ok: false, error: message };
    } finally {
      if (this.active === cts) this.active = undefined;
      cts.dispose();
    }
  }

  // execute lists the plan as one session; its stop is a cancel.
  private async execute(
    plan: BenchTarget[],
    token: vscode.CancellationToken,
    hooks: Parameters<BenchRunner["executePlan"]>[2],
  ): Promise<void> {
    const first = plan[0];
    const linked = linkedSession(token, {
      kind: "bench",
      folder: first ? (this.cache.getWorkspaceDir(first.importPath) ?? "") : "",
      target:
        plan.length === 1 && first
          ? [first.importPath, first.suiteName, first.methodName]
              .filter(Boolean)
              .join(" ")
          : `${plan.length} targets`,
    });
    try {
      await this.executePlan(plan, linked.token, hooks);
    } finally {
      linked.dispose();
    }
  }

  private async executePlan(
    plan: BenchTarget[],
    token: vscode.CancellationToken,
    hooks: {
      onResult?: (
        importPath: string,
        suiteName: string,
        methodName: string,
        ok: boolean,
        message?: string,
      ) => void;
      onError?: (target: BenchTarget, message: string) => void;
      // How an invocation that produced a report ended, after its results
      // and failures were handed on.
      onEnd?: (target: BenchTarget, end: RunEnd) => void;
    },
  ): Promise<void> {
    for (const target of plan) {
      if (token.isCancellationRequested) return;

      const workspaceDir = this.cache.getWorkspaceDir(target.importPath);
      if (!workspaceDir) {
        const msg = `no workspace dir for ${target.importPath}`;
        this.outputChannel.error(`[bench] ${msg}`);
        hooks.onError?.(target, msg);
        continue;
      }

      const args = [
        ...buildBenchArgs(
          target.importPath,
          target.suiteName,
          target.methodName,
        ),
      ];
      if (target.count && target.count > 1) {
        args.push(`-count=${target.count}`);
      }
      args.push("--json");
      let cmd: CliCommand;
      try {
        cmd = await buildCliCommand(args, workspaceDir, this.outputChannel);
      } catch (err: unknown) {
        const msg = err instanceof Error ? err.message : String(err);
        this.outputChannel.error(`[bench] ${msg}`);
        hooks.onError?.(target, msg);
        continue;
      }
      this.outputChannel.info(`[bench] ${formatCliCommand(cmd)}`);

      let report: BenchReport;
      let exit: { code: number | null; stderr: string };
      try {
        const { stdout, stderr, code } = await this.spawnBench(
          cmd,
          workspaceDir,
          token,
        );
        // A cancelled run's numbers are partial: none are recorded.
        if (token.isCancellationRequested) return;
        if (stderr.trim()) this.outputChannel.warn(stderr.trimEnd());
        if (code !== 0 && !stdout.trim()) {
          throw new Error(`gotest bench exited with code ${code}`);
        }
        report = parseBenchReport(stdout);
        exit = { code, stderr };
      } catch (err: unknown) {
        const message = err instanceof Error ? err.message : String(err);
        this.outputChannel.error(`[bench] failed: ${message}`);
        hooks.onError?.(target, message);
        if (!hooks.onError) {
          vscode.window.showErrorMessage(`gotest bench failed: ${message}`);
        }
        continue;
      }

      this.recordAndLog(report);
      for (const result of report.baseline.results) {
        hooks.onResult?.(result.package, result.suite, result.name, true);
      }
      // A failure that names a benchmark lands on it; one of a suite or a
      // package is part of the reason the run failed.
      let benchmarkFailed = false;
      const unplaced: string[] = [];
      for (const f of report.failures ?? []) {
        if (f.suite && f.name) {
          benchmarkFailed = true;
          hooks.onResult?.(f.package, f.suite, f.name, false, f.output);
        } else {
          const where = f.suite ? `${f.package}/${f.suite}` : f.package;
          unplaced.push(`${where}: ${f.output.split("\n")[0]}`);
        }
      }
      const end: RunEnd = {
        exitCode: exit.code ?? 1,
        cancelled: false,
        // A breached gate is shown by its diagnostics, and explains the exit
        // only when every failure beside it names a benchmark.
        failed:
          benchmarkFailed ||
          (report.gate?.breached === true && unplaced.length === 0),
        reason: [stripGoRunExitEcho(exit.stderr), ...unplaced]
          .filter(Boolean)
          .join("\n"),
      };
      if (hooks.onEnd) {
        hooks.onEnd(target, end);
      } else if (end.exitCode !== 0 && !end.failed) {
        vscode.window.showErrorMessage(
          `gotest bench failed: ${end.reason.split("\n")[0] || `exit code ${end.exitCode}`}`,
        );
      }
    }
  }

  /**
   * recordAndLog persists the report and writes the supplementary log: one
   * line per method with the same numbers the annotation shows, so the
   * channel remains a readable record of every run.
   */
  private recordAndLog(report: BenchReport): void {
    const now = Date.now();
    this.store.recordReport(report, now);
    this.onReport?.(report);

    for (const result of report.baseline.results) {
      const n = result.samples.length;
      const nsValues = result.samples.map((s) => s.nsPerOp);
      const mean = nsValues.reduce((sum, v) => sum + v, 0) / Math.max(1, n);
      const last = result.samples[n - 1];
      let line = formatBenchAnnotation(
        {
          nsPerOp: mean,
          bytesPerOp: last?.bytesPerOp ?? 0,
          allocsPerOp: last?.allocsPerOp ?? 0,
          iterations: last?.iterations ?? 0,
        },
        now,
        now,
      );
      if (n > 1 && mean > 0) {
        const halfSpreadPct =
          (((Math.max(...nsValues) - Math.min(...nsValues)) / 2) * 100) / mean;
        line += ` (mean of ${n}×, ±${halfSpreadPct.toFixed(1)}%)`;
      }
      this.outputChannel.info(
        `[bench] ${result.suite}/${result.name}: ${line}`,
      );
    }
  }

  // spawnBench runs the CLI as a test run is run: a cancel stops it through
  // its stdin, and a suite's teardown gets its grace.
  private async spawnBench(
    cmd: CliCommand,
    cwd: string,
    token: vscode.CancellationToken,
  ): Promise<{ stdout: string; stderr: string; code: number | null }> {
    const mc = new ManagedChild(cmd.bin, cmd.args, {
      cwd,
      kind: "bench",
      control: true,
    });
    let stdout = "";
    let stderr = "";
    let spawnError: Error | undefined;
    mc.child.stdout?.on("data", (data: string) => {
      stdout += data;
    });
    mc.child.stderr?.on("data", (data: string) => {
      stderr += data;
    });
    mc.child.on("error", (err: Error) => {
      spawnError = err;
    });
    const sub = token.onCancellationRequested(
      () => void mc.terminate("teardown"),
    );
    try {
      const { code } = await mc.exited;
      if (spawnError) throw spawnError;
      return { stdout, stderr, code };
    } finally {
      sub.dispose();
      mc.dispose();
    }
  }
}
