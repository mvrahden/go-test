import * as vscode from "vscode";
import * as path from "node:path";
import { setEventsDir, startedHere } from "./eventsFiles.js";
import {
  DiscoveryCache,
  DiscoveryService,
  workspacePatterns,
} from "./discovery.js";
import { treeSignature } from "./treeSignature.js";
import { DiscoverySnapshotStore } from "./discoverySnapshotStore.js";
import { GoTestController } from "./testController.js";
import { TestRunner } from "./runner.js";
import { BenchRunner } from "./benchRunner.js";
import { BenchResultStore } from "./benchResultStore.js";
import { BenchGateDiagnostics } from "./benchDiagnostics.js";
import { BenchHoverProvider } from "./benchHover.js";
import { runFuzzProfile } from "./fuzzProfile.js";
import {
  runFuzzCommand,
  triageCrashers,
  promoteCrashers,
  type FuzzDeps,
} from "./fuzz.js";
import { GoTestCodeLensProvider } from "./codeLens.js";
import { DebugLauncher } from "./debug.js";
import {
  executeToggleFocus,
  FocusExcludeProvider,
  TOGGLE_FOCUS_COMMAND,
} from "./focusExclude.js";
import { FocusDiagnostics } from "./diagnostics.js";
import { PanelHost } from "./panel/host.js";
import { nearestItemId } from "./panel/specData.js";
import { ChangeScope } from "./changeScope.js";
import { RunsScope } from "./runsScope.js";
import { ScenariosScope } from "./scenariosScope.js";
import { registerAuditTool } from "./auditTool.js";
import { EvidenceSelection } from "./evidence.js";
import { existsSync } from "node:fs";
import { piecesOf, recordsToFollow } from "./followRuns.js";
import { HeadWatches } from "./headWatch.js";
import { readStream } from "./streamFile.js";
import type { RunsEntry } from "./runsModel.js";
import { BASE_SCHEME, parseBaseQuery, showFile } from "./git.js";
import { WatchManager } from "./watch.js";
import {
  ScaffoldCodeActionProvider,
  runScaffoldCommand,
  executeScaffold,
} from "./scaffold.js";
import { CoverageRunner } from "./coverage.js";
import { CoverOnSave } from "./coverOnSave.js";
import { CoverageStore } from "./coverageStore.js";
import { TestResultStore } from "./testResultStore.js";
import { RunRegistry } from "./runRegistry.js";
import { ProcessRegistry } from "./processRegistry.js";
import { setChildObserver } from "./managedChild.js";
import { forceKillTimeoutSeconds } from "./config.js";
import { setStoreErrorLogger } from "./jsonStore.js";
import {
  validateGoBinary,
  scopedConfig,
  cliPackagePath,
  clearBinaryCache,
  hasRuns,
  offerCliUpgrade,
  pinnedBelow,
  RUNS_CLI_VERSION,
} from "./cli.js";
import {
  buildRunFilter,
  getPackageDir,
  getPackageItem,
  restoreStoredResults,
} from "./runnerUtils.js";
import { copyCoverageSummary, copyTestResults } from "./reporting.js";
import {
  LintService,
  LintCodeActionProvider,
  applyFixAfterRelint,
} from "./lint.js";
import type { LintFinding } from "./lintFindings.js";
import { openEventsFile } from "./importEvents.js";
import {
  ActiveFolders,
  moduleFileChanged,
  writeGitSettings,
} from "./activeFolders.js";
import { guardedLog } from "./guardedLog.js";

let flushOnDeactivate: (() => Promise<void>) | undefined;

export function activate(context: vscode.ExtensionContext): void {
  const outputChannel = guardedLog(
    vscode.window.createOutputChannel("Go - Test Suites", { log: true }),
  );
  outputChannel.info("[activate] extension activated");

  const workspaceFolders = vscode.workspace.workspaceFolders;
  if (!workspaceFolders || workspaceFolders.length === 0) {
    outputChannel.info("[activate] no workspace folder, skipping activation");
    return;
  }

  setStoreErrorLogger((message) => outputChannel.error(message));

  const active = new ActiveFolders();
  const cache = new DiscoveryCache();
  const snapshotStore = new DiscoverySnapshotStore(context.storageUri);
  const discoveryService = new DiscoveryService(
    cache,
    outputChannel,
    snapshotStore,
  );
  const debugLauncher = new DebugLauncher(outputChannel);
  const testResultStore = new TestResultStore(context.storageUri);
  const registryDir =
    context.storageUri?.fsPath ?? context.globalStorageUri.fsPath;
  const runRegistry = new RunRegistry(registryDir);
  setEventsDir(path.join(registryDir, "events"));
  // Installed before anything can spawn, so no child escapes the table that
  // makes it reapable after a crash.
  const processRegistry = new ProcessRegistry(registryDir);
  setChildObserver({
    spawned: (pid, kind) => processRegistry.add(pid, kind),
    exited: (token) => processRegistry.remove(token),
  });

  let runner!: TestRunner;
  let coverageRunner!: CoverageRunner;
  let benchRunner!: BenchRunner;

  const benchResultStore = new BenchResultStore(context.workspaceState);

  const controller = new GoTestController(
    cache,
    testResultStore,
    outputChannel,
    (request, token) => runner.run(request, token),
    (request, token) =>
      debugLauncher.debug(
        request,
        token,
        (items) => {
          if (!items || items.length === 0) return undefined;
          return buildRunFilter(Array.from(items));
        },
        (item) => getPackageDir(item, cache),
      ),
    (request, token) => coverageRunner.run(request, token),
    (request, token) => runner.run(request, token, { updateSnapshots: true }),
    (request, token) => benchRunner.runProfile(request, token),
    (request, token) =>
      runFuzzProfile(request, token, {
        cache,
        outputChannel,
        onSourceChanged: (importPath: string) => {
          const wsDir = cache.getWorkspaceDir(importPath);
          if (wsDir) void discoveryService.discoverPackage(wsDir, importPath);
        },
        controller,
      }),
  );

  controller.testController.refreshHandler = async () => {
    for (const folder of vscode.workspace.workspaceFolders ?? []) {
      await discoveryService.discover(folder.uri.fsPath);
    }
  };

  const coverageStore = new CoverageStore(context.storageUri);
  const coverOnSave = new CoverOnSave(
    controller,
    cache,
    coverageStore,
    outputChannel,
    runRegistry,
  );
  // The panel shows each folder's runs over the specification its source
  // declares, read from the packages the folder's discovery reads.
  const panelHost = new PanelHost(
    outputChannel,
    cache,
    context.storageUri?.fsPath,
    workspacePatterns,
    () => active.list(),
  );
  panelHost.setExtensionUri(context.extensionUri);
  // The runs taken as the Change tab's evidence, chosen in the Runs tab.
  const evidence = new EvidenceSelection(context.workspaceState);
  // The panel's Runs tab lists each folder's records; the newest one that
  // matches the tree is the Change tab's evidence when none is chosen.
  let runsScope: RunsScope | undefined;
  // The panel's Change tab: the audit of each folder against its base.
  // Its rows run the test the document selects, in its package.
  const changeScope = new ChangeScope({
    log: outputChannel,
    memento: context.workspaceState,
    folders: () => active.list(),
    patternsFor: workspacePatterns,
    hasPackage: (pkg) => !!controller.findItem(pkg),
    runTest: async (pkg, run) => {
      const item = controller.findItem(pkg);
      if (!item) return;
      const cts = new vscode.CancellationTokenSource();
      try {
        await runner.run(new vscode.TestRunRequest([item]), cts.token, {
          filter: run,
        });
      } finally {
        cts.dispose();
      }
    },
    evidence,
    defaultEvidence: (folder) =>
      runsScope?.newestCurrent(folder) ?? Promise.resolve(undefined),
    changed: () => panelHost.changeChanged(),
  });
  panelHost.setChangeScope(changeScope);
  runsScope = new RunsScope({
    log: outputChannel,
    folders: () => active.list(),
    evidence,
    openStream: async (id, label, folder, file) => {
      const stream = await readStream(file);
      await panelHost.openStream(id, label, { stream, folder }, "now");
    },
    runChanged: async (folder) => {
      await vscode.commands.executeCommand("gotest.runChanged", folder);
    },
    changed: () => panelHost.runsChanged(),
    // A run made in a terminal, by an agent or in another window reaches
    // the Now tab as its record appears.
    listed: (folder, doc, fresh) => {
      const picked = recordsToFollow(
        doc.runs,
        fresh,
        panelHost.newestKept(folder),
        { startedHere, exists: existsSync },
      );
      if (picked.length > 0) void followRecords(folder, picked);
    },
  });
  const followRecords = async (folder: string, picked: RunsEntry[]) => {
    const pieces = await piecesOf(picked, folder, outputChannel);
    if (pieces.length > 0) await panelHost.refresh(pieces, { listed: true });
  };
  panelHost.setRunsScope(runsScope);
  // A branch switched or a commit made changes what every tab says.
  const headWatches = new HeadWatches((folder) => panelHost.treeMoved(folder));
  context.subscriptions.push(headWatches);
  active.onChange(() => {
    headWatches.sync(active.list());
    panelHost.foldersChanged();
  });
  // The panel's Scenarios tab: each folder's written scenarios, judged by
  // the runs the Now tab keeps.
  panelHost.setScenariosScope(
    new ScenariosScope({
      log: outputChannel,
      folders: () => active.list(),
      stream: (folder) => panelHost.keptStream(folder),
      runRunning: (folder) => panelHost.runRunning(folder),
      visible: () => panelHost.panelVisible(),
      onChanged: () => panelHost.scenariosChanged(),
    }),
  );
  // gotest_audit: the same audit for an agent in the editor.
  const auditTool = registerAuditTool({
    folder: () => {
      const here = resolveActiveWorkspaceDir();
      return here && active.has(here) ? here : changeScope.folder;
    },
    audit: (folder, input) => changeScope.auditMarkdown(folder, input),
  });
  if (auditTool) context.subscriptions.push(auditTool);
  else
    outputChannel.info(
      "[activate] this editor has no language model tools API; gotest_audit is not offered",
    );
  // A file as the audit's base commit holds it, for the diff editor.
  const baseContent = vscode.workspace.registerTextDocumentContentProvider(
    BASE_SCHEME,
    {
      async provideTextDocumentContent(uri: vscode.Uri) {
        const f = parseBaseQuery(uri.query);
        if (!f || !f.commit) return "";
        return (await showFile(f.toplevel, f.commit, f.path)) ?? "";
      },
    },
  );
  context.subscriptions.push(baseContent);

  const panelSerializer = vscode.window.registerWebviewPanelSerializer(
    "gotestPanel",
    {
      async deserializeWebviewPanel(
        panel: vscode.WebviewPanel,
        state: unknown,
      ) {
        await panelHost.restorePanel(panel, state);
      },
    },
  );
  // A panel saved under the type it had before its rename cannot restore
  // into this one's state: it closes, and the panel opens in its place.
  const formerPanel = vscode.window.registerWebviewPanelSerializer(
    "gotestSpecView",
    {
      async deserializeWebviewPanel(panel: vscode.WebviewPanel) {
        panel.dispose();
        await panelHost.show();
      },
    },
  );
  context.subscriptions.push(formerPanel);

  coverageRunner = new CoverageRunner(
    controller,
    cache,
    coverageStore,
    outputChannel,
    (pieces) => {
      void panelHost.refresh(pieces);
    },
    runRegistry,
  );

  controller.setCoverageDetailProvider((uri) =>
    coverageStore.getDetails(uri.fsPath),
  );

  runner = new TestRunner(
    controller,
    cache,
    outputChannel,
    runRegistry,
    coverageStore,
  );

  const benchGateDiagnostics = new BenchGateDiagnostics(cache);
  benchRunner = new BenchRunner(
    controller,
    cache,
    benchResultStore,
    outputChannel,
    (report) => benchGateDiagnostics.apply(report),
  );
  context.subscriptions.push(benchRunner, benchGateDiagnostics);

  // The panel's buttons act on Test Explorer items; a node the tree does
  // not hold runs as its nearest ancestor that it does.
  const toItem = (id: string) => {
    const nearest = nearestItemId(
      id,
      (i) => !!controller.findItem(i),
      panelHost.ancestorsOf(id),
    );
    if (nearest && nearest !== id) {
      outputChannel.info(`[panel] ${id} is not in the tree; using ${nearest}`);
    }
    return nearest ? controller.findItem(nearest) : undefined;
  };
  panelHost.setActions({
    run: async (ids) => {
      const items = Array.from(
        new Set(ids.map(toItem).filter((i) => i !== undefined)),
      );
      if (items.length === 0) return;
      const cts = new vscode.CancellationTokenSource();
      try {
        await runner.run(new vscode.TestRunRequest(items), cts.token);
      } finally {
        cts.dispose();
      }
    },
    debug: async (id) => {
      const item = toItem(id);
      if (item)
        await vscode.commands.executeCommand("gotest.debugTest", item.id);
    },
    itemAt: (file, line) =>
      itemAtPlace(controller.testController.items, file, line),
  });

  // Run changed: --changed in each folder, through the runner. A CLI
  // without run records cannot narrow a run, and is told so.
  const runChanged = async (
    folders: string[],
    token?: vscode.CancellationToken,
  ): Promise<void> => {
    const ok: string[] = [];
    for (const folder of folders) {
      if (await hasRuns(folder, outputChannel)) {
        ok.push(folder);
        continue;
      }
      const upgrade = await pinnedBelow(
        folder,
        RUNS_CLI_VERSION,
        outputChannel,
      );
      if (upgrade) offerCliUpgrade(upgrade);
      else
        void vscode.window.showInformationMessage(
          `Run changed packages needs gotest ${RUNS_CLI_VERSION}, which records what each run read. Run: go get -tool ${cliPackagePath(folder)}@${RUNS_CLI_VERSION}`,
        );
    }
    if (ok.length === 0) return;
    const cts = new vscode.CancellationTokenSource();
    const sub = token?.onCancellationRequested(() => cts.cancel());
    try {
      await runner.run(new vscode.TestRunRequest(), cts.token, {
        changed: ok,
      });
    } finally {
      sub?.dispose();
      cts.dispose();
    }
  };
  const changedProfile = controller.testController.createRunProfile(
    "Run Changed",
    vscode.TestRunProfileKind.Run,
    (request, token) => {
      const picked = (request.include ?? [])
        .map((i) => cache.getWorkspaceDir(getPackageItem(i).id))
        .filter((d): d is string => !!d);
      const folders =
        picked.length > 0 ? Array.from(new Set(picked)) : active.list();
      return runChanged(folders, token);
    },
    false,
  );
  context.subscriptions.push(changedProfile);

  const panelRefreshDisposable = runner.onDidComplete((pieces) => {
    void panelHost.refresh(pieces);
  });

  const watchManager = new WatchManager(
    controller,
    cache,
    outputChannel,
    (jsonOutput, _scope, cwd) => {
      void panelHost.refresh({
        stream: jsonOutput,
        folder: cwd,
        at: Date.now(),
      });
    },
    runRegistry,
  );

  const diagnostics = new FocusDiagnostics(cache);
  const lint = new LintService(cache, outputChannel);
  context.subscriptions.push(
    lint,
    vscode.workspace.onDidSaveTextDocument((doc) => lint.onSaved(doc)),
    vscode.languages.registerCodeActionsProvider(
      { language: "go" },
      new LintCodeActionProvider(lint),
      {
        providedCodeActionKinds: LintCodeActionProvider.providedCodeActionKinds,
      },
    ),
  );
  debugLauncher.registerCleanupOnSessionEnd(context);

  const providerDisposables = registerProviders(
    cache,
    active,
    benchResultStore,
  );
  const commandDisposables = registerCommands({
    controller,
    runner,
    benchRunner,
    debugLauncher,
    discoveryService,
    diagnostics,
    panelHost,
    watchManager,
    coverageStore,
    testResultStore,
    cache,
    outputChannel,
    lint,
    active,
    runChanged,
  });
  const watcherDisposables = setupFileWatchers(
    cache,
    discoveryService,
    coverageStore,
    coverOnSave,
    outputChannel,
    active,
    controller,
    (folder) => panelHost.sourceChanged(folder),
    (file) => panelHost.scenarioFileChanged(file),
  );

  context.subscriptions.push(
    {
      dispose() {
        // The reaper's escalation timer, and the hook that would otherwise keep
        // recording into a registry nobody is reading any more.
        setChildObserver(undefined);
        setEventsDir(undefined);
        setStoreErrorLogger(undefined);
        processRegistry.dispose();
      },
    },
    outputChannel,
    cache,
    controller,
    testResultStore,
    ...providerDisposables,
    diagnostics,
    debugLauncher,
    runner,
    coverageRunner,
    coverOnSave,
    coverageStore,
    panelHost,
    panelSerializer,
    panelRefreshDisposable,
    watchManager,
    ...commandDisposables,
    ...watcherDisposables,
    watchBuildSettings(
      discoveryService,
      (folder) => panelHost.sourceChanged(folder),
      (folder) => panelHost.scenarioFileChanged(folder),
    ),
  );

  flushOnDeactivate = async () => {
    await Promise.allSettled([
      runRegistry.save(),
      coverageStore.flush(),
      testResultStore.flush(),
      snapshotStore.flush(),
      processRegistry.flush(),
      panelHost.flush(),
    ]);
  };

  initializeAsync({
    workspaceFolders,
    outputChannel,
    discoveryService,
    coverageStore,
    testResultStore,
    controller,
    cache,
    runRegistry,
    processRegistry,
    context,
    snapshotStore,
    panelHost,
    active,
  }).catch((err) => {
    outputChannel.error(`[activate] async initialization failed: ${err}`);
  });
}

export async function deactivate(): Promise<void> {
  await flushOnDeactivate?.();
}

function resolveActiveWorkspaceDir(): string | undefined {
  const activeUri = vscode.window.activeTextEditor?.document.uri;
  const folder = activeUri
    ? (vscode.workspace.getWorkspaceFolder(activeUri) ??
      vscode.workspace.workspaceFolders?.[0])
    : vscode.workspace.workspaceFolders?.[0];
  return folder?.uri.fsPath;
}

function registerProviders(
  cache: DiscoveryCache,
  active: ActiveFolders,
  benchResultStore?: BenchResultStore,
): vscode.Disposable[] {
  const codeLensProvider = new GoTestCodeLensProvider(cache, benchResultStore);
  const codeLensDisposable = vscode.languages.registerCodeLensProvider(
    { language: "go", pattern: "**/*_test.go" },
    codeLensProvider,
  );

  const extraDisposables: vscode.Disposable[] = [];
  if (benchResultStore) {
    extraDisposables.push(
      vscode.languages.registerHoverProvider(
        { language: "go", pattern: "**/*_test.go" },
        new BenchHoverProvider(cache, benchResultStore),
      ),
    );
  }

  const focusExcludeProvider = new FocusExcludeProvider(cache);
  const codeActionsDisposable = vscode.languages.registerCodeActionsProvider(
    { language: "go", pattern: "**/*_test.go" },
    focusExcludeProvider,
    { providedCodeActionKinds: FocusExcludeProvider.providedCodeActionKinds },
  );

  const scaffoldProvider = new ScaffoldCodeActionProvider((folder) =>
    active.has(folder),
  );
  const scaffoldCodeActionsDisposable =
    vscode.languages.registerCodeActionsProvider(
      { language: "go", pattern: "**/*.go" },
      scaffoldProvider,
      {
        providedCodeActionKinds:
          ScaffoldCodeActionProvider.providedCodeActionKinds,
      },
    );

  return [
    codeLensProvider,
    codeLensDisposable,
    ...extraDisposables,
    focusExcludeProvider,
    codeActionsDisposable,
    scaffoldProvider,
    scaffoldCodeActionsDisposable,
  ];
}

export function registerCommands(deps: {
  controller: GoTestController;
  runner: TestRunner;
  benchRunner: BenchRunner;
  debugLauncher: DebugLauncher;
  discoveryService: DiscoveryService;
  diagnostics: FocusDiagnostics;
  panelHost: PanelHost;
  watchManager: WatchManager;
  coverageStore: CoverageStore;
  testResultStore: TestResultStore;
  cache: DiscoveryCache;
  outputChannel: vscode.LogOutputChannel;
  lint: LintService;
  active: ActiveFolders;
  runChanged: (folders: string[]) => Promise<void>;
}): vscode.Disposable[] {
  const {
    controller,
    runner,
    benchRunner,
    debugLauncher,
    discoveryService,
    diagnostics,
    panelHost,
    watchManager,
    coverageStore,
    testResultStore,
    cache,
    outputChannel,
    lint,
    active,
    runChanged,
  } = deps;

  // Promote edits user source (typed f.Add seeds), so the fuzz surfaces
  // re-run discovery for the touched package to refresh the tree and the
  // crasher CodeLenses.
  const fuzzDeps = (): FuzzDeps => ({
    cache,
    outputChannel,
    onSourceChanged: (importPath: string) => {
      const wsDir = cache.getWorkspaceDir(importPath);
      if (wsDir) void discoveryService.discoverPackage(wsDir, importPath);
    },
  });

  return [
    vscode.commands.registerCommand(
      "gotest.runTest",
      async (testId: string) => {
        const item = controller.findItem(testId);
        if (!item) {
          outputChannel.warn(`[command] runTest: item not found: ${testId}`);
          return;
        }
        const cts = new vscode.CancellationTokenSource();
        try {
          const request = new vscode.TestRunRequest([item]);
          await runner.run(request, cts.token);
        } finally {
          cts.dispose();
        }
      },
    ),

    vscode.commands.registerCommand(
      "gotest.runBench",
      async (importPath: string, suiteName: string, methodName?: string) => {
        await benchRunner.runTarget({ importPath, suiteName, methodName });
      },
    ),

    vscode.commands.registerCommand(
      "gotest.runBenchStable",
      async (importPath: string, suiteName: string, methodName?: string) => {
        await benchRunner.runTarget({
          importPath,
          suiteName,
          methodName,
          count: 5,
        });
      },
    ),

    vscode.commands.registerCommand(
      "gotest.profileBench",
      async (importPath?: string, suiteName?: string, methodName?: string) => {
        // Palette invocations carry no target: offer every discovered
        // benchmark. CodeLens/explorer callers pass the target directly.
        if (!importPath || !suiteName) {
          const picks: Array<
            vscode.QuickPickItem & {
              target: {
                importPath: string;
                suiteName: string;
                methodName: string;
              };
            }
          > = [];
          for (const pkg of cache.packages) {
            for (const suite of pkg.suites) {
              for (const bench of suite.benchmarks ?? []) {
                picks.push({
                  label: `${suite.name}/${bench.name}`,
                  description: pkg.importPath,
                  target: {
                    importPath: pkg.importPath,
                    suiteName: suite.name,
                    methodName: bench.name,
                  },
                });
              }
            }
          }
          if (picks.length === 0) {
            vscode.window.showInformationMessage(
              "No benchmarks discovered in this workspace.",
            );
            return;
          }
          const picked = await vscode.window.showQuickPick(picks, {
            title: "Profile Benchmark",
          });
          if (!picked) return;
          ({ importPath, suiteName, methodName } = picked.target);
        }
        const kind = await vscode.window.showQuickPick(
          [
            { label: "CPU", profileKind: "cpu" as const },
            { label: "Memory", profileKind: "mem" as const },
          ],
          { title: "Profile kind" },
        );
        if (!kind) return;
        await benchRunner.profileTarget(
          { importPath, suiteName, methodName },
          kind.profileKind,
        );
      },
    ),

    vscode.commands.registerCommand("gotest.saveBenchBaseline", async () => {
      const wsDir = resolveActiveWorkspaceDir();
      if (!wsDir) {
        outputChannel.warn("[command] saveBenchBaseline: no workspace dir");
        return;
      }
      await benchRunner.saveBaseline(wsDir);
    }),

    vscode.commands.registerCommand("gotest.compareBenchBaseline", async () => {
      const wsDir = resolveActiveWorkspaceDir();
      if (!wsDir) {
        outputChannel.warn("[command] compareBenchBaseline: no workspace dir");
        return;
      }
      await benchRunner.compareBaseline(wsDir);
    }),

    vscode.commands.registerCommand(
      "gotest.runFuzz",
      (importPath: string, suiteName: string, methodName: string) =>
        runFuzzCommand(importPath, suiteName, methodName, fuzzDeps()),
    ),

    vscode.commands.registerCommand(
      "gotest.triageCrashers",
      (importPath: string) => triageCrashers(importPath, fuzzDeps()),
    ),

    vscode.commands.registerCommand(
      "gotest.promoteCrashers",
      (importPath: string) => promoteCrashers(importPath, fuzzDeps()),
    ),

    // Debugs a fuzz wrapper's seed replay, or — when a corpus entry name is
    // given (e.g. from a session's crasher notification) — exactly that
    // one failing input, under the suite's real lifecycle.
    vscode.commands.registerCommand(
      "gotest.debugFuzz",
      async (
        importPath: string,
        suiteName: string,
        methodName: string,
        entry?: string,
      ) => {
        const pkgDir = cache.resolveImportPath(importPath);
        if (!pkgDir) {
          outputChannel.warn(
            `[command] debugFuzz: no package dir for ${importPath}`,
          );
          return;
        }
        const wrapper = `Fuzz${suiteName}_${methodName}`;
        const filter = entry ? `^${wrapper}$/^${entry}$` : `^${wrapper}$`;
        await debugLauncher.debugPattern(pkgDir, filter);
      },
    ),

    vscode.commands.registerCommand(
      "gotest.debugTest",
      async (testId: string) => {
        const item = controller.findItem(testId);
        if (!item) {
          outputChannel.warn(`[command] debugTest: item not found: ${testId}`);
          return;
        }
        const cts = new vscode.CancellationTokenSource();
        try {
          const request = new vscode.TestRunRequest([item]);
          await debugLauncher.debug(
            request,
            cts.token,
            (items) => {
              if (!items || items.length === 0) return undefined;
              return buildRunFilter(Array.from(items));
            },
            (i) => getPackageDir(i, cache),
          );
        } finally {
          cts.dispose();
        }
      },
    ),

    vscode.commands.registerCommand(
      "gotest.runFile",
      async (suiteIds: string[]) => {
        const items = suiteIds
          .map((id) => controller.findItem(id))
          .filter((item): item is vscode.TestItem => item !== undefined);
        if (items.length === 0) {
          outputChannel.warn(`[command] runFile: no items found`);
          return;
        }
        const cts = new vscode.CancellationTokenSource();
        try {
          const request = new vscode.TestRunRequest(items);
          await runner.run(request, cts.token);
        } finally {
          cts.dispose();
        }
      },
    ),

    vscode.commands.registerCommand("gotest.refreshTests", async () => {
      const folders = vscode.workspace.workspaceFolders ?? [];
      for (const folder of folders) {
        if ((await active.refresh(folder.uri.fsPath)) === "activated") {
          writeGitSettings(folder.uri.fsPath, outputChannel);
        }
      }
      void vscode.commands.executeCommand(
        "setContext",
        "gotest.active",
        active.size > 0,
      );
      if (active.size === 0) {
        const where = folders[0]?.uri.fsPath;
        vscode.window.showInformationMessage(
          `gotest: no go.mod in this workspace requires or declares gotest. Add it with: go get -tool ${cliPackagePath(where)}@latest`,
        );
        return;
      }
      for (const folder of folders) {
        await discoveryService.discover(folder.uri.fsPath);
      }
    }),

    vscode.commands.registerCommand("gotest.showFocusedTests", async () => {
      await diagnostics.showFocusedTests();
    }),

    vscode.commands.registerCommand("gotest.showNowView", async () => {
      await panelHost.show("now");
    }),

    // The old name of Show Panel (Now), kept out of the palette.
    vscode.commands.registerCommand("gotest.showSpecView", async () => {
      await panelHost.show("now");
    }),

    vscode.commands.registerCommand("gotest.showScenariosView", async () => {
      await panelHost.showScenarios();
    }),

    vscode.commands.registerCommand("gotest.showChangeView", async () => {
      await panelHost.showChange();
    }),

    vscode.commands.registerCommand("gotest.showRunsView", async () => {
      await panelHost.showRuns();
    }),

    // A Test Explorer item's row, revealed in the Now tab.
    vscode.commands.registerCommand(
      "gotest.showInPanel",
      async (item?: vscode.TestItem) => {
        if (item?.id) await panelHost.reveal(item.id);
      },
    ),

    vscode.commands.registerCommand(
      "gotest.runChanged",
      // The folder named, else the active editor's, else every one.
      (folder?: string) => {
        const here = resolveActiveWorkspaceDir();
        const all = active.list();
        if (typeof folder === "string") return runChanged([folder]);
        return runChanged(here && all.includes(here) ? [here] : all);
      },
    ),

    vscode.commands.registerCommand(
      "gotest.openEventsFile",
      (target?: string | vscode.Uri) =>
        openEventsFile(
          { controller, cache, panel: panelHost, outputChannel },
          target,
        ),
    ),

    vscode.commands.registerCommand("gotest.startWatch", async () => {
      const defaultScope =
        vscode.workspace
          .getConfiguration("gotest")
          .get<string>("watch.scope") ?? "./...";

      const scope = await vscode.window.showInputBox({
        prompt: "Package scope to watch",
        value: defaultScope,
        placeHolder: "./...",
      });

      if (scope) {
        const wsDir = resolveActiveWorkspaceDir();
        if (wsDir) {
          await watchManager.start(scope, wsDir);
        }
      }
    }),

    vscode.commands.registerCommand("gotest.stopWatch", async () => {
      if (watchManager.activeCount === 0) {
        vscode.window.showInformationMessage("No active watchers.");
        return;
      }
      watchManager.stopAll();
      vscode.window.showInformationMessage("All watchers stopped.");
    }),

    vscode.commands.registerCommand("gotest.scaffold", () => {
      const wsDir = resolveActiveWorkspaceDir();
      return runScaffoldCommand(
        outputChannel,
        () => {
          if (wsDir) discoveryService.discover(wsDir);
        },
        wsDir,
      );
    }),

    vscode.commands.registerCommand(
      "gotest.scaffoldTarget",
      (target: string, workspaceDir?: string) => {
        const wsDir = workspaceDir ?? resolveActiveWorkspaceDir();
        return executeScaffold(
          target,
          outputChannel,
          () => {
            if (wsDir) discoveryService.discover(wsDir);
          },
          wsDir,
        );
      },
    ),

    vscode.commands.registerCommand(
      TOGGLE_FOCUS_COMMAND,
      (file: string, identifier: string, workspaceDir?: string) => {
        const wsDir = workspaceDir ?? resolveActiveWorkspaceDir();
        return executeToggleFocus(
          file,
          identifier,
          outputChannel,
          () => {
            if (wsDir) discoveryService.discover(wsDir);
          },
          wsDir,
        );
      },
    ),

    vscode.commands.registerCommand(
      "gotest.updateSnapshots",
      async (testId?: string) => {
        const items: vscode.TestItem[] = [];
        if (testId) {
          const item = controller.findItem(testId);
          if (item) {
            items.push(item);
          } else {
            outputChannel.warn(
              `[command] updateSnapshots: item not found: ${testId}`,
            );
            return;
          }
        } else {
          controller.testController.items.forEach((item) => items.push(item));
        }
        if (items.length === 0) {
          outputChannel.warn("[command] updateSnapshots: no test items");
          return;
        }
        const cts = new vscode.CancellationTokenSource();
        try {
          const request = new vscode.TestRunRequest(items);
          await runner.run(request, cts.token, { updateSnapshots: true });
        } finally {
          cts.dispose();
        }
      },
    ),

    vscode.commands.registerCommand("gotest.copyCoverage", () =>
      copyCoverageSummary(coverageStore, cache),
    ),

    // The Test Explorer's built-in "Clear all results" only empties VS Code's
    // own in-memory view; it is not observable by an extension on stable API
    // (tests.onDidChangeTestResults is still proposed). Everything this
    // extension persists would therefore come back on the next window reload.
    // This command clears the persisted state as well, so a clear survives a
    // reload — results, coverage, and the panel together.
    vscode.commands.registerCommand("gotest.clearResults", async () => {
      testResultStore.clear();
      panelHost.clear();
      controller.testController.items.forEach((item) =>
        controller.clearResults(item),
      );
      try {
        await coverageStore.clear();
      } catch (err: unknown) {
        outputChannel.error(`[coverage] clear failed: ${err}`);
      }
      await testResultStore.flush();
      outputChannel.info("[results] cleared results, coverage and the panel");
    }),

    vscode.commands.registerCommand(
      "gotest.copyTestResults",
      (item?: vscode.TestItem) =>
        copyTestResults(
          controller.testController.items,
          testResultStore,
          (id) => controller.findItem(id),
          item,
        ),
    ),
    ...registerLintCommands(lint, cache),
  ];
}

function registerLintCommands(
  lint: LintService,
  cache: DiscoveryCache,
): vscode.Disposable[] {
  // The package to fix: the one named, else the active file's, else a pick.
  const pickPackage = async (
    importPath?: string,
  ): Promise<string | undefined> => {
    if (importPath) return importPath;
    const active = vscode.window.activeTextEditor?.document.uri.fsPath;
    const fromEditor = active ? cache.resolveFileToPackage(active) : undefined;
    if (fromEditor) return fromEditor;
    const picked = await vscode.window.showQuickPick(
      cache.packages.map((p) => p.importPath),
      { title: "Fix lint findings in package" },
    );
    return picked;
  };
  return [
    vscode.commands.registerCommand(
      "gotest.lintFixPackage",
      async (importPath?: string) => {
        const target = await pickPackage(importPath);
        if (target) await lint.fixPackage(target);
      },
    ),
    vscode.commands.registerCommand("gotest.lintWorkspace", async () => {
      for (const folder of vscode.workspace.workspaceFolders ?? []) {
        await lint.lintFolder(folder.uri.fsPath);
      }
    }),
    vscode.commands.registerCommand(
      "gotest.applyLintFix",
      (uri: vscode.Uri, finding: LintFinding, fixIndex: number) =>
        applyFixAfterRelint(lint, cache, uri, finding, fixIndex),
    ),
  ];
}

// itemAtPlace is the Test Explorer item discovery holds at a file's line
// (1-based): the deepest whose range holds it.
export function itemAtPlace(
  items: vscode.TestItemCollection,
  file: string,
  line: number,
): string | undefined {
  const at = line - 1;
  let found: string | undefined;
  const walk = (list: vscode.TestItemCollection) =>
    list.forEach((item) => {
      const r = item.range;
      if (
        item.uri?.fsPath === file &&
        r &&
        r.start.line <= at &&
        at <= r.end.line
      )
        found = item.id;
      walk(item.children);
    });
  walk(items);
  return found;
}

// staleOnChange marks the verdicts of a changed file's package outdated.
// Packages that import it are not marked: the import graph is not known here.
export function staleOnChange(
  filePath: string,
  cache: Pick<DiscoveryCache, "resolveFileToPackage">,
  controller: Pick<GoTestController, "invalidateResults">,
): void {
  const importPath = cache.resolveFileToPackage(filePath);
  if (importPath) controller.invalidateResults(importPath);
}

// The settings that choose which files a folder's suites are read from.
const FILE_CHOOSING_SETTINGS = ["gotest.buildTags", "gotest.testFlags"];

// watchBuildSettings reads a folder afresh once a setting that chooses its
// files changed.
export function watchBuildSettings(
  discoveryService: DiscoveryService,
  sourceChanged: (folder: string) => void,
  settingsChanged: (folder: string) => void,
): vscode.Disposable {
  return vscode.workspace.onDidChangeConfiguration((e) => {
    for (const { uri } of vscode.workspace.workspaceFolders ?? []) {
      if (!FILE_CHOOSING_SETTINGS.some((s) => e.affectsConfiguration(s, uri)))
        continue;
      sourceChanged(uri.fsPath);
      settingsChanged(uri.fsPath);
      void discoveryService.discover(uri.fsPath);
    }
  });
}

export function setupFileWatchers(
  cache: DiscoveryCache,
  discoveryService: DiscoveryService,
  coverageStore: CoverageStore,
  coverOnSave: CoverOnSave,
  outputChannel: vscode.LogOutputChannel,
  active: ActiveFolders,
  controller: GoTestController,
  // A file a package's input hash covers changed in the folder.
  inputsChanged?: (folder: string) => void,
  // A file whose change can change what the scenarios say.
  scenarioFileChanged?: (file: string) => void,
): vscode.Disposable[] {
  const noteInputs = (uri: vscode.Uri) => {
    const folder = vscode.workspace.getWorkspaceFolder(uri);
    if (folder) inputsChanged?.(folder.uri.fsPath);
    scenarioFileChanged?.(uri.fsPath);
  };
  const noteSpec = (uri: vscode.Uri) => {
    scenarioFileChanged?.(uri.fsPath);
    // Its tags choose the files the tree is read from.
    if (path.basename(uri.fsPath) !== ".gotest.yml") return;
    const folder = vscode.workspace.getWorkspaceFolder(uri);
    if (folder) void discoveryService.discover(folder.uri.fsPath);
  };
  const coverOnSaveTimers = new Map<string, ReturnType<typeof setTimeout>>();
  const triggerCoverOnSave = (importPath: string, uri: vscode.Uri) => {
    const folder = vscode.workspace.getWorkspaceFolder(uri);
    if (!folder) return;
    const config = scopedConfig(folder.uri.fsPath);
    if (!(config.get<boolean>("coverOnSave") ?? false)) return;

    const existing = coverOnSaveTimers.get(importPath);
    if (existing) clearTimeout(existing);
    coverOnSaveTimers.set(
      importPath,
      setTimeout(() => {
        coverOnSaveTimers.delete(importPath);
        coverOnSave.run(importPath);
      }, 500),
    );
  };

  const testWatcher = vscode.workspace.createFileSystemWatcher("**/*_test.go");
  const onFileChange = (uri: vscode.Uri) => {
    staleOnChange(uri.fsPath, cache, controller);
    noteInputs(uri);
    const folder = vscode.workspace.getWorkspaceFolder(uri);
    if (!folder) return;
    const wsDir = folder.uri.fsPath;
    const importPath = cache.resolveFileToPackage(uri.fsPath);

    const discoverOnSave =
      vscode.workspace
        .getConfiguration("gotest")
        .get<boolean>("discoverOnSave") ?? true;
    if (discoverOnSave) {
      if (importPath) {
        discoveryService.discoverPackage(wsDir, importPath);
      } else {
        discoveryService.discover(wsDir);
      }
    }

    if (importPath) triggerCoverOnSave(importPath, uri);
  };
  const onFileDelete = (uri: vscode.Uri) => {
    staleOnChange(uri.fsPath, cache, controller);
    noteInputs(uri);
    const discoverOnSave =
      vscode.workspace
        .getConfiguration("gotest")
        .get<boolean>("discoverOnSave") ?? true;
    if (!discoverOnSave) {
      return;
    }
    const folder = vscode.workspace.getWorkspaceFolder(uri);
    if (folder) {
      discoveryService.discover(folder.uri.fsPath);
    }
  };

  const sourceWatcher = vscode.workspace.createFileSystemWatcher("**/*.go");
  const onSourceChange = (uri: vscode.Uri) => {
    if (uri.fsPath.endsWith("_test.go")) return;
    staleOnChange(uri.fsPath, cache, controller);
    noteInputs(uri);
    const importPath = cache.resolveFileToPackage(uri.fsPath);
    if (!importPath) return;

    if (coverageStore.invalidate(importPath)) {
      outputChannel.debug(`[coverage] invalidated ${importPath}`);
      coverageStore.save();
    }

    triggerCoverOnSave(importPath, uri);
  };

  // A go.mod or go.work change can add, upgrade or remove gotest: the CLI
  // is resolved afresh and the folder rediscovered, once per burst.
  const moduleTimers = new Map<string, ReturnType<typeof setTimeout>>();
  const moduleWatcher = vscode.workspace.createFileSystemWatcher(
    "**/{go.mod,go.work}",
  );
  const onModuleFile = (uri: vscode.Uri) => {
    noteInputs(uri);
    const folder = vscode.workspace.getWorkspaceFolder(uri);
    if (!folder) return;
    const dir = folder.uri.fsPath;
    const existing = moduleTimers.get(dir);
    if (existing) clearTimeout(existing);
    moduleTimers.set(
      dir,
      setTimeout(() => {
        moduleTimers.delete(dir);
        void moduleFileChanged(dir, {
          active,
          discover: (f) => discoveryService.discover(f),
          resetCli: clearBinaryCache,
          setActiveContext: (on) =>
            void vscode.commands.executeCommand(
              "setContext",
              "gotest.active",
              on,
            ),
          writeGitSettings: (f) => writeGitSettings(f, outputChannel),
        }).catch((err) =>
          outputChannel.error(`[activate] go.mod change in ${dir}: ${err}`),
        );
      }, 500),
    );
  };

  // Testdata is hashed too; it only asks the panel again.
  const testdataWatcher =
    vscode.workspace.createFileSystemWatcher("**/testdata/**");

  // The written scenarios, and the config that says where they are.
  const specWatcher = vscode.workspace.createFileSystemWatcher(
    "**/{spec.md,.gotest.yml}",
  );

  return [
    specWatcher,
    specWatcher.onDidChange(noteSpec),
    specWatcher.onDidCreate(noteSpec),
    specWatcher.onDidDelete(noteSpec),
    testdataWatcher,
    testdataWatcher.onDidChange(noteInputs),
    testdataWatcher.onDidCreate(noteInputs),
    testdataWatcher.onDidDelete(noteInputs),
    moduleWatcher,
    moduleWatcher.onDidChange(onModuleFile),
    moduleWatcher.onDidCreate(onModuleFile),
    moduleWatcher.onDidDelete(onModuleFile),
    testWatcher,
    testWatcher.onDidChange(onFileChange),
    testWatcher.onDidCreate(onFileChange),
    testWatcher.onDidDelete(onFileDelete),
    sourceWatcher,
    sourceWatcher.onDidChange(onSourceChange),
    sourceWatcher.onDidCreate(onSourceChange),
    sourceWatcher.onDidDelete(onSourceChange),
    {
      dispose() {
        for (const t of coverOnSaveTimers.values()) clearTimeout(t);
        for (const t of moduleTimers.values()) clearTimeout(t);
      },
    },
  ];
}

export async function initializeAsync(deps: {
  workspaceFolders: readonly vscode.WorkspaceFolder[];
  outputChannel: vscode.LogOutputChannel;
  discoveryService: DiscoveryService;
  coverageStore: CoverageStore;
  testResultStore: TestResultStore;
  controller: GoTestController;
  cache: DiscoveryCache;
  runRegistry: RunRegistry;
  processRegistry: ProcessRegistry;
  context: vscode.ExtensionContext;
  snapshotStore: DiscoverySnapshotStore;
  panelHost: PanelHost;
  active: ActiveFolders;
}): Promise<void> {
  const {
    workspaceFolders,
    outputChannel,
    discoveryService,
    coverageStore,
    testResultStore,
    controller,
    cache,
    runRegistry,
    processRegistry,
    context,
    snapshotStore,
    panelHost,
    active,
  } = deps;

  const firstDir = workspaceFolders[0].uri.fsPath;
  const goBin = await validateGoBinary(outputChannel, firstDir);
  if (!goBin) {
    outputChannel.error("[activate] Go binary not found or not working");
    const choice = await vscode.window.showErrorMessage(
      "gotest: could not find a working 'go' installation. Ensure Go is installed and on your PATH.",
      "Open Output",
    );
    if (choice === "Open Output") outputChannel.show();
    return;
  }

  // Only a folder whose go.mod uses gotest gets the git settings and the
  // panel button; the rest of the workspace is left alone.
  for (const folder of workspaceFolders) {
    if ((await active.refresh(folder.uri.fsPath)) === "activated") {
      writeGitSettings(folder.uri.fsPath, outputChannel);
    }
  }
  void vscode.commands.executeCommand(
    "setContext",
    "gotest.active",
    active.size > 0,
  );

  // End what a previous session left running. A detached child survives the
  // extension host that started it, and until now nothing ever went back for
  // it — sweepStale only rewrote a status.
  //
  // Only inherited records are eligible: anything this session spawned while
  // activation was still getting here belongs to us, not to the reaper.
  await processRegistry.load();
  if (processRegistry.inheritedSize > 0) {
    const { signalled, vanished } = processRegistry.reapOrphans({
      kill: (pid, signal) => process.kill(pid, signal),
      graceMs: forceKillTimeoutSeconds(firstDir) * 1000,
    });
    for (const record of signalled) {
      outputChannel.info(
        `[processes] terminating orphaned ${record.kind} (pid ${record.pid}) from a previous session`,
      );
    }
    if (vanished.length > 0) {
      outputChannel.debug(
        `[processes] ${vanished.length} recorded process(es) were already gone`,
      );
    }
  }

  await runRegistry.load();
  const crashed = runRegistry.sweepStale();
  if (crashed.length > 0) {
    outputChannel.info(
      `[registry] marked ${crashed.length} stale run(s) as crashed`,
    );
  }
  runRegistry.sweep();
  await runRegistry.save();

  const registrySaveInterval = setInterval(() => {
    runRegistry.sweep();
    runRegistry.save().catch((err) => {
      outputChannel.error(`[registry] periodic save failed: ${err}`);
    });
  }, 60_000);
  context.subscriptions.push({
    dispose() {
      clearInterval(registrySaveInterval);
    },
  });

  // The tree comes back from the last session before discovery runs. Discovery
  // costs whatever the Go toolchain charges to load the workspace — seconds
  // warm, tens of seconds on a cold build cache — and blocking the explorer on
  // that made every activation as slow as the toolchain's worst case. The
  // snapshot is stale by definition; the discovery below replaces it.
  const snapshotStartedAt = Date.now();
  await snapshotStore.load(workspaceFolders.map((f) => f.uri.fsPath));
  let restoredFromSnapshot = false;
  for (const folder of workspaceFolders) {
    const snapshot = snapshotStore.get(folder.uri.fsPath);
    if (!snapshot || snapshot.packages.length === 0) continue;
    cache.update(snapshot.packages, true, folder.uri.fsPath, snapshot.warnings);
    restoredFromSnapshot = true;
    outputChannel.info(
      `[discovery] restored ${snapshot.packages.length} package(s) from snapshot in ` +
        `${Date.now() - snapshotStartedAt}ms — refreshing in background`,
    );
  }

  // Loaded once. Both load() implementations clear their map before reading,
  // so calling them again after discovery would throw away anything a run
  // started on the restored tree had recorded in the meantime — and the
  // restored tree exists precisely so runs can start during discovery.
  await coverageStore.load();
  await testResultStore.load();
  await panelHost.load();

  const restoreStored = async () => {
    await restoreCoverage();
    await restoreResults();
  };
  // With no snapshot there is no tree yet, and a restore would have nothing to
  // decorate — it would only log a run of zeroes before discovery arrives.
  if (restoredFromSnapshot) {
    await restoreStored();
  }

  const before = treeSignature(cache.packages);
  for (const folder of workspaceFolders) {
    await discoveryService.discover(folder.uri.fsPath);
  }
  // Only worth redoing when discovery actually moved the tree: a restore
  // against an unchanged tree would decorate the same items twice and leave a
  // second "Restored Results" run behind for no reason.
  if (treeSignature(cache.packages) !== before) {
    await restoreStored();
  }

  async function restoreCoverage(): Promise<void> {
    const coverageStartedAt = Date.now();
    if (coverageStore.size > 0) {
      const { coverages } = coverageStore.buildFileCoverages(cache);
      if (coverages.length > 0) {
        const request = new vscode.TestRunRequest();
        const run = controller.createTestRun(request, "Restored Coverage");
        for (const fc of coverages) {
          run.addCoverage(fc);
        }
        run.end();
        outputChannel.info(
          `[coverage] restored ${coverages.length} file(s) from storage in ${Date.now() - coverageStartedAt}ms`,
        );
      }
    }
  }

  async function restoreResults(): Promise<void> {
    const resultsStartedAt = Date.now();
    if (testResultStore.size > 0) {
      const applied = restoreStoredResults(controller, testResultStore);
      outputChannel.info(
        `[results] restored ${applied} of ${testResultStore.size} result(s) from storage in ${Date.now() - resultsStartedAt}ms`,
      );
    }
  }
}
