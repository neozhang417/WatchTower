// Called only by TestBrowser with a fresh local test server and isolated MySQL.
const { chromium } = require("playwright");
const assert = require("node:assert/strict");

(async () => {
  const origin = process.argv[2];
  assert.match(origin, /^http:\/\/127\.0\.0\.1:\d+$/);
  assert.equal(
    await (await fetch(origin + "/test-only/ready")).text(),
    "watchtower-test",
  );
  const browser = await chromium.launch(
    process.platform === "win32" ? { channel: "msedge" } : {},
  );
  try {
    const p = await browser.newPage({ viewport: { width: 1366, height: 850 } });
    p.setDefaultTimeout(8000);
    const errors = [];
    p.on("pageerror", (err) => errors.push(err.message));
    const btn = (name) => p.getByRole("button", { name, exact: true }).first();
    const matches = (pattern) =>
      p.locator(".events .msg").filter({ hasText: pattern }).first().waitFor();
    const label = (name) => p.getByLabel(name, { exact: true });
    const now = Date.now() - 2000;
    const base = {
      Project: "InterviewAgent",
      Service: "rag",
      Kind: "log",
      At: now,
      Trace: "t-abc",
      Function: "BM25.Retrieve",
      User: "local-test",
      Level: "INFO",
    };
    async function send(es, start = now) {
      const r = await fetch(origin + "/api/ingest", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(
          es.map((e, i) => ({ ...base, At: start + i, ...e })),
        ),
      });
      assert.equal(r.status, 204);
    }
    await p.addInitScript(() =>
      localStorage.setItem("wt.rag.views", "{broken"),
    );
    await p.goto(origin);
    await p.locator(".empty").waitFor();
    assert.deepEqual(await label("项目").locator("option").allTextContents(), [
      "InterviewAgent",
      "WatchTower",
      "ZTimer",
    ]);
    await send([
      {
        Kind: "in",
        Name: "/local",
        Value: 12,
        Trace: "failure",
        Failed: true,
        Code: "TIMEOUT",
        Extra: { Timeout: true, Retries: 2, Tags: { region: "east" } },
      },
      { Kind: "in", Name: "/local", Value: 6 },
      { Kind: "agent", Name: "Planner", Span: "ag", Trace: "agent-demo" },
      { Kind: "function", Name: "lookup", Parent: "ag", Trace: "agent-demo" },
      { Kind: "out", Name: "vector.lookup", Value: 20 },
      { Kind: "metric", Name: "检索命中数", Value: 7 },
      { Kind: "resource", Name: "CPU (%)", Value: 11, Resource: "demo" },
      {
        Kind: "in",
        Name: "other-project",
        Project: "ZTimer",
        Service: "xtimer",
      },
    ]);
    await btn("刷新").click();
    await matches("/local");
    assert.equal(await p.locator(".events tbody tr").count(), 2);
    assert.equal(await p.locator(".trend").count(), 3);
    await p.locator(".plot svg").first().click();
    await btn("选中时段 ×").click();
    await matches("/local");
    await p
      .locator(".events .msg")
      .filter({ hasText: "/local" })
      .last()
      .click();
    await btn("批量忽略错误码").waitFor();
    p.once("dialog", (d) => d.accept("TIMEOUT,CANCEL"));
    await btn("批量忽略错误码").click();
    await btn("忽略规则 (2)").waitFor();
    await btn("撤销").click();
    await btn("忽略规则 (1)").waitFor();
    await btn("撤销").click();
    await btn("忽略规则 (0)").waitFor();
    await label("统计对象").selectOption("agent");
    await matches("Planner");
    await btn("下钻函数").click();
    await matches("lookup");
    await btn("主调监控").click();
    await btn("重置").click();
    await matches("vector.lookup");
    await btn("资源监控").click();
    await label("服务").selectOption("rag");
    await matches("CPU (%)");
    await btn("业务监控").click();
    await matches("检索命中数");
    await btn("被调监控").click();
    await label("项目").selectOption("ZTimer");
    await matches("other-project");
    assert.equal(await p.locator(".events tbody tr").count(), 1);
    await label("项目").selectOption("InterviewAgent");
    await btn("日志管理").click();
    await p.locator(".empty").waitFor();
    await send([
      ...Array.from({ length: 81 }, (_, i) => ({
        Trace: "background-" + i,
        Message: "fixture " + i,
      })),
      { Level: "DEBUG", Message: "BM25 开始检索" },
      { Message: "BM25 命中 6 条" },
      { Message: "BM25 命中 0 条", Trace: "zero" },
      {
        Function: "Milvus.RetrieveByUser",
        Message: "Milvus 命中 1 条",
        Trace: "vector",
      },
      {
        Function: "Milvus.RetrieveByUser",
        Level: "ERROR",
        Code: "TEST_TIMEOUT",
        Message: "检索超时",
        Trace: "failure",
      },
    ]);
    await matches("检索超时"); // Automatic refresh from the empty state.
    assert.equal(await p.locator(".events tbody tr").count(), 80);
    await btn("ERROR 1").waitFor();
    await btn("BM25 关键词检索 84").waitFor();
    await send([{ Message: "late arrival", At: now + 90, Trace: "late" }]);
    await btn("下一页").click();
    await matches(/^fixture 0$/);
    assert.equal(await p.locator(".events tbody tr").count(), 6);
    await btn("上一页").click();
    await matches("检索超时");
    await label("检索方式").selectOption("BM25.Retrieve");
    await matches("命中 6 条");
    await label("日志级别").selectOption("INFO");
    await matches("命中 0 条");
    await label("关键词").fill("命中 6");
    await label("关键词").press("Enter");
    await matches("命中 6 条");
    assert.equal(await p.locator(".events tbody tr").count(), 1);
    await btn("同链路日志").click();
    await matches("BM25 开始检索");
    await btn("时间正序").waitFor();
    assert.deepEqual(await p.locator(".events .msg").allTextContents(), [
      "BM25 开始检索",
      "BM25 命中 6 条",
    ]);
    await btn("← 返回").click();
    await matches("命中 6 条");
    assert.equal(await p.locator(".events tbody tr").count(), 1);
    await btn("详情").click();
    await p
      .getByText(/Trace ID · t-abc/)
      .first()
      .click();
    await matches("命中 6 条");
    await btn("← 返回").click();
    await matches("命中 6 条");
    p.once("dialog", (d) => d.accept("本地测试"));
    await btn("保存视图").click();
    await btn("重置").click();
    await matches("检索超时");
    await label("监控项").selectOption("本地测试");
    await matches("命中 6 条");
    assert.equal(await label("检索方式").inputValue(), "BM25.Retrieve");
    await btn("重置").click();
    await label("检索方式").selectOption("Milvus.RetrieveByUser");
    await matches("命中 1 条");
    await label("日志级别").selectOption("ERROR");
    await matches("检索超时");
    await label("添加筛选").selectOption("code");
    await p.getByPlaceholder("精确匹配").fill("TEST_TIMEOUT");
    await btn("确定").click();
    await matches("检索超时");
    await label("时间范围").selectOption("custom");
    await matches("检索超时");
    const dt = p.locator("input[type=datetime-local]");
    await dt.first().fill("2030-02-01T18:02");
    await dt.last().fill("2030-02-01T18:01");
    await p.getByRole("alert").waitFor();
    await label("时间范围").selectOption("5");
    await matches("检索超时");
    await btn("重置").click();
    await label("时间范围").selectOption("60");
    await matches("命中 6 条");
    await btn("ERROR 1").click();
    await matches("检索超时");
    assert.equal(await label("日志级别").inputValue(), "ERROR");
    await btn("← 返回").click();
    await matches("late arrival");
    await send(
      [
        {
          Kind: "agent",
          Trace: "demo-agent",
          Span: "root",
          Name: "AgentRoot",
          Value: 12,
        },
        {
          Kind: "function",
          Trace: "demo-agent",
          Span: "leaf",
          Parent: "root",
          Name: "RankDocs",
          Value: 5,
        },
        ...["input", "step", "output"].map((Phase, i) => ({
          Trace: "demo-agent",
          Span: "leaf",
          Parent: "root",
          Level: "DEBUG",
          Message: "snapshot " + i,
          Extra: {
            Phase,
            Payload: {
              hits: [{ id: "doc-" + i, password: "private-fixture" }],
            },
          },
        })),
      ],
      Date.now() - 100,
    );
    await btn("刷新").click();
    await label("关键词").fill("doc-1");
    await label("关键词").press("Enter");
    await matches("snapshot 1");
    await btn("详情").click();
    await p.locator("pre.payload").waitFor();
    assert.ok(
      !(await p.locator("pre.payload").innerText()).includes("private-fixture"),
    );
    await btn("调用树").click();
    const nodes = p.locator(".trace-node");
    await nodes.first().waitFor();
    assert.equal(await nodes.count(), 2);
    assert.match(await nodes.first().innerText(), /AgentRoot/);
    assert.equal(await nodes.last().getAttribute("aria-pressed"), "true");
    await label("节点记录类型").selectOption("step");
    assert.equal(await p.locator(".node-detail pre.payload").count(), 1);
    await label("节点记录类型").selectOption("");
    assert.equal(await p.locator(".node-detail pre.payload").count(), 3);
    assert.match(await p.locator(".node-detail").innerText(), /中间结果/);
    assert.ok(
      !(await p.locator(".node-detail").innerText()).includes(
        "private-fixture",
      ),
    );
    await p.locator(".debug-rules summary").click();
    await label("调试用户 ID").fill("test-user");
    await btn("开启 DEBUG").click();
    await btn("停止调试").click();
    await p.getByText("动态 DEBUG · 0 条生效规则").waitFor();
    await btn("链路列表").click();
    await btn("demo-agent").click();
    await nodes.first().waitFor();
    await btn("← 返回").click();
    await matches("snapshot 1");
    await p.locator(".advanced summary").click();
    await label("查询表达式").fill(
      'payload.hits[0].id="doc-1" AND level=DEBUG',
    );
    await btn("应用表达式").click();
    await matches("snapshot 1");
    await btn("详情").click();
    await btn("前后各 50 条").click();
    await p.locator(".detail .scroll pre").first().waitFor();
    const session = { Session: "demo-session", Round: 1 };
    await send(
      [
        {
          Kind: "llm",
          Name: "demo-model",
          Trace: "demo-agent",
          Span: "root",
          Value: 100,
          Extra: {
            ...session,
            Payload: {
              Model: "demo-model",
              Input: 1000,
              Output: 200,
              Millis: 100,
              TTFT: 20,
              InputPrice: 2,
              OutputPrice: 4,
            },
          },
        },
        {
          Kind: "rag",
          Name: "mixed",
          Trace: "demo-agent",
          Span: "leaf",
          Value: 3,
          Extra: {
            ...session,
            Payload: {
              Millis: 3,
              Candidates: [
                {
                  ID: "doc-demo",
                  Vector: 2,
                  Fused: 1,
                  Score: 0.95,
                  Selected: true,
                },
              ],
            },
          },
        },
        { Kind: "resource", Name: "Goroutines", Resource: "local", Value: 5 },
      ],
      Date.now() - 100,
    );
    await btn("AI 分析").click();
    await p.getByText("demo-session", { exact: true }).first().waitFor();
    await btn("回放本轮").click();
    await p.locator(".turn").first().waitFor();
    await btn("关闭回放").click();
    await btn("demo-agent").click();
    await p.locator(".waterfall button").first().click();
    await btn("← 返回").click();
    await label("分析类型").selectOption("rag");
    await p.getByText("doc-demo", { exact: true }).waitFor();
    await label("分析类型").selectOption("llm");
    await p.getByText("demo-model", { exact: true }).waitFor();
    assert.equal(await p.getByText("0.002800", { exact: true }).count(), 2);
    await btn("运行监控").click();
    await p.getByText("Goroutines", { exact: true }).waitFor();
    await btn("告警管理").click();
    await btn("新增规则").click();
    await btn("静默 30 分钟").click();
    await btn("解除静默").waitFor();
    p.once("dialog", (d) => d.accept());
    await btn("删除规则").click();
    await p.getByText("暂无告警规则").waitFor();
    assert.deepEqual(errors, []);
    console.log(
      "Browser OK: nine tabs, alerts, AI analysis, runtime, advanced filters, waterfall, dynamic debug, trace tree, nested JSON, projects, drilldown, bulk rules, empty → live, late insert, pagination, method, level, text, trace, saved view, code, time",
    );
  } finally {
    await browser.close();
  }
})().catch((err) => {
  console.error(err);
  process.exitCode = 1;
});
