export type Stats = {
  Label: string;
  Count: number;
  BusinessSuccess: number;
  BusinessFailed: number;
  Degraded: number;
  Inactive: number;
  Timeouts: number;
  Retries: number;
  Success: number;
  Failed: number;
  Ignored: number;
  P95: number;
  P99: number;
  Avg: number;
  Max: number;
};
export type Rule = {
  Project: string;
  Service: string;
  Name: string;
  Code: string;
};
export type Row = Rule & {
  Kind: string;
  Extra?: {
    Site?: string;
    ErrorType?: string;
    Completion?: boolean;
    Status?: string;
    Business?: string;
    Reason?: string;
    HTTPStatus?: number;
    Session?: string;
    Round?: number;
    Started?: number;
    Payload?: unknown;
    Phase?: string;
    Tags?: Record<string, string>;
    Retries?: number;
    Timeout?: boolean;
  };
  ID: number;
  At: number;
  Trace: string;
  Span: string;
  Parent: string;
  Message: string;
  Level: string;
  Agent: string;
  Function: string;
  User: string;
  Task: string;
  Resource: string;
  Ignored: boolean;
  Failed: boolean;
  Value: number;
};
export type Result = {
  pageSize?: number;
  groupLimit?: number;
  ceiling: string;
  summary: {
    Levels: Record<string, number>;
    Methods: Record<string, number>;
    Timeline: { At: number; Count: number; Errors: number; Warnings: number }[];
  };
  services: string[];
  total: Stats;
  rows: Row[] | null;
  groups: Stats[] | null;
  series: Stats[];
  latest: number;
  rules: Rule[];
  step: number;
};
export function rate(t: Stats, ok: boolean) {
  const n = t.Success + t.Failed;
  return n ? (100 * (ok ? t.Success : t.Failed)) / n : null;
}
export function fmt(n: number | null) {
  return n == null
    ? "—"
    : n.toLocaleString("zh-CN", { maximumFractionDigits: 2 });
}
export function time(ms: number) {
  const d = new Date(ms);
  return new Date(ms - d.getTimezoneOffset() * 60000)
    .toISOString()
    .replace("T", " ")
    .slice(0, 19);
}
export function minute(ms: number) {
  return time(ms).slice(0, 16).replace(" ", "T");
}
