import { service } from "./rpc";

export interface Group {
  key: string; agents: string[] | null; input: number; output: number; cacheRead: number; cacheWrite: number;
  calls: number; sessions: number; cost: number; unpriced: number; cacheHitPct: number;
}
export interface CallRow {
  agent: string; model: string; project: string; session: string; at: string;
  input: number; output: number; cacheRead: number; cacheWrite: number; cost: number; priced: boolean; prompt: string;
}
export interface Report {
  from: string; to: string; days: number; byAgent: Group[] | null; byProject: Group[] | null; byModel: Group[] | null;
  topCalls: CallRow[] | null; total: Group; priceAsOf: string; priceFrom: string;
}

const A = service("AnalyticsService");
export const report = (days: number, project = ""): Promise<Report> => project ? A("ReportProject", days, project) : A("Report", days);
export const markdown = (days: number, project = ""): Promise<string> => project ? A("MarkdownProject", days, project) : A("Markdown", days);

export const tokens = (g: { input: number; output: number; cacheWrite: number }) => g.input + g.output + g.cacheWrite;

export function money(g: { cost: number; unpriced: number }): string {
  if (g.cost === 0 && g.unpriced > 0) return "—";
  const c = g.cost >= 100 ? `$${Math.round(g.cost).toLocaleString()}` : `$${g.cost.toFixed(2)}`;
  return g.unpriced > 0 ? `${c} + unpriced` : c;
}

/** One way a session wasted tokens. */
export interface WasteFinding { kind: string; text: string; tokens: number; cost: number; hasCost: boolean; suggestion: string }
/** A session with waste in it: the worst first. */
export interface WasteSession {
  agent: string; session: string; project: string; title: string; first: string; last: string; calls: number;
  tokens: number; cost: number; hasCost: boolean; findings: WasteFinding[] | null; waste: number; wasteCost: number;
}
export const wasteSessions = (days: number, project = ""): Promise<WasteSession[] | null> => project ? A("WasteProject", days, project) : A("Waste", days);

export const digest = (day: string, week: boolean, project = ''): Promise<string> => A('Digest', day, week, project);
export const saveDigest = (day: string, week: boolean, project: string, path: string): Promise<string> => A('SaveDigest', day, week, project, path);

export interface RepositoryBudget {
  project: string; unit: 'tokens' | 'usd'; limit: number; used: number; usedPct: number; elapsedPct: number;
  unpricedCalls: number; reached: boolean; warning: boolean;
  forecast: { Enough: boolean; PerHour: number; Exhausts: string; BeforeReset: boolean };
}
export interface BudgetReport { from: string; to: string; repositories: RepositoryBudget[]; priceAsOf: string }
export const budgets = (project = ''): Promise<BudgetReport> => A('Budgets', project);
