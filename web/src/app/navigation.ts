export const tabs: Record<string, string> = {
  in: "被调监控",
  out: "主调监控",
  resource: "资源监控",
  metric: "业务监控",
  log: "日志管理",
  debug: "Agent 调试",
  analysis: "AI 分析",
  runtime: "运行监控",
  alerts: "告警管理",
};
export const labels: Record<string, string> = {
  name: "接口 / 操作",
  points: "监控点",
  service: "服务",
  user: "用户 ID",
  func: "函数",
  agent: "Agent",
  resource: "资源 ID",
  task: "任务 ID",
  trace: "Trace ID",
  span: "Span ID",
  parent: "上层调用",
  code: "错误码",
  level: "级别",
  exclude: "排除错误码",
  expr: "高级查询",
  q: "关键词",
  failed: "仅失败",
  status: "执行状态",
  business: "业务结果",
};
export type Dict = Record<string, string>;
export type View = {
  window?: [number, number];
  ascending?: boolean;
  tab: string;
  kind: string;
  group: string;
  filters: Dict;
};
export const initial = (tab: string): View => ({
  tab,
  kind: tab,
  group: tab === "resource" ? "service" : "name",
  filters: tab === "resource" ? { name: "CPU (%)", service: "WSL" } : {},
});
export const when = () => Date.now();
