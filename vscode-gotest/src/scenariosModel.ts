// The document `gotest scenarios --format=json` prints. The CLI binds each
// written scenario to the suites and judges it; this only reads what it wrote.

// The scenarios document's schema this extension reads: 2 brings stale.
export const SCENARIOS_SCHEMA = 2;

export type ScenarioStatus =
  | "bound"
  | "unbound"
  // An unbound scenario whose test sits in a file the build leaves out: the
  // CLI writes it as unbound, with the file.
  | "left-out"
  | "ambiguous"
  | "verified"
  | "failing"
  | "stale"
  | "not-run"
  | "vacuous";

// A group or behavior declaration: its package, module-relative file and
// line, and its path from the suite down.
export interface ScenarioPlace {
  package: string;
  file: string;
  line: number;
  path: string[];
  status?: string;
}

// One thing the build lacks to hold a file it leaves out, in the CLI's words.
export interface ScenarioNeed {
  kind: string;
  value: string;
  text: string;
}

// A group that states a scenario in a file the build leaves out.
export interface LeftOutPlace extends ScenarioPlace {
  needs: ScenarioNeed[];
}

// A left-out file the CLI could not read, and why.
export interface UnreadFile {
  file: string;
  needs: ScenarioNeed[];
  why: string;
}

// A GIVEN, WHEN, THEN or AND as written, and the behaviors that state it.
export interface ScenarioClause {
  keyword: string;
  text: string;
  line: number;
  status?: string;
  its: ScenarioPlace[];
}

export interface Scenario {
  capability: string;
  file: string;
  requirement: string;
  title: string;
  line: number;
  status: ScenarioStatus;
  // Why the scenario as written cannot bind, in the CLI's words.
  problem?: string;
  conditions: ScenarioClause[];
  whens: ScenarioPlace[];
  clauses: ScenarioClause[];
  leftOut?: LeftOutPlace[];
}

export interface ScenariosDocument {
  version: string;
  schema: number;
  evidence: string;
  specs: string[];
  summary: {
    scenarios: number;
    statuses: Record<string, number>;
    unstated: number;
  };
  scenarios: Scenario[];
  incomplete: string[];
  unreadable: string[];
  leftOutUnread?: UnreadFile[];
}

const list = <T>(v: unknown): T[] => (Array.isArray(v) ? (v as T[]) : []);

const isObject = (v: unknown): v is Record<string, unknown> =>
  !!v && typeof v === "object" && !Array.isArray(v);

function clauseOf(raw: unknown): ScenarioClause {
  const c = isObject(raw) ? raw : {};
  return {
    keyword: typeof c.keyword === "string" ? c.keyword : "",
    text: typeof c.text === "string" ? c.text : "",
    line: typeof c.line === "number" ? c.line : 0,
    status: typeof c.status === "string" ? c.status : undefined,
    its: list<ScenarioPlace>(c.its),
  };
}

function scenarioOf(raw: unknown): Scenario {
  const s = isObject(raw) ? raw : {};
  const str = (v: unknown) => (typeof v === "string" ? v : "");
  const leftOut = list<LeftOutPlace>(s.leftOut);
  return {
    capability: str(s.capability),
    file: str(s.file),
    requirement: str(s.requirement),
    title: str(s.title),
    line: typeof s.line === "number" ? s.line : 0,
    status:
      s.status === "unbound" && leftOut.length > 0
        ? "left-out"
        : (str(s.status) as ScenarioStatus),
    problem: typeof s.problem === "string" ? s.problem : undefined,
    conditions: list(s.conditions).map(clauseOf),
    whens: list<ScenarioPlace>(s.whens),
    clauses: list(s.clauses).map(clauseOf),
    ...(leftOut.length > 0 ? { leftOut } : {}),
  };
}

// parseScenariosDocument reads what the CLI printed; undefined for anything
// that is not a scenarios document.
export function parseScenariosDocument(
  stdout: string,
): ScenariosDocument | undefined {
  const text = stdout.trim();
  if (!text.startsWith("{")) return undefined;
  let raw: unknown;
  try {
    raw = JSON.parse(text);
  } catch {
    return undefined;
  }
  if (
    !isObject(raw) ||
    typeof raw.schema !== "number" ||
    !isObject(raw.summary) ||
    !Array.isArray(raw.scenarios)
  )
    return undefined;
  const sum = raw.summary;
  const statuses: Record<string, number> = {};
  if (isObject(sum.statuses))
    for (const [k, n] of Object.entries(sum.statuses))
      if (typeof n === "number") statuses[k] = n;
  const scenarios = raw.scenarios.map(scenarioOf);
  const leftOut = scenarios.filter((s) => s.status === "left-out").length;
  if (leftOut > 0) {
    statuses["left-out"] = leftOut;
    statuses.unbound = Math.max(0, (statuses.unbound ?? 0) - leftOut);
  }
  return {
    version: typeof raw.version === "string" ? raw.version : "",
    schema: raw.schema,
    evidence: typeof raw.evidence === "string" ? raw.evidence : "none",
    specs: list<string>(raw.specs),
    summary: {
      scenarios: typeof sum.scenarios === "number" ? sum.scenarios : 0,
      statuses,
      unstated: typeof sum.unstated === "number" ? sum.unstated : 0,
    },
    scenarios,
    incomplete: list<string>(raw.incomplete),
    unreadable: list<string>(raw.unreadable),
    leftOutUnread: list<UnreadFile>(raw.leftOutUnread),
  };
}
