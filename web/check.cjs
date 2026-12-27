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
        Service: "ztimer",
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
    const helper = require("node:fs").readFileSync(
      require("node:path").join(__dirname, "../sdk/browser/wait.mjs"),
      "utf8",
    );
    const measurements = await p.evaluate(async (code) => {
      const { beginWait } = await import(
        "data:text/javascript;charset=utf-8," + encodeURIComponent(code)
      );
      const values = [];
      const stopped = beginWait(() => values.push(-1));
      stopped.rendered();
      stopped.cancel();
      await new Promise((resolve) => {
        const wait = beginWait((ms) => {
          values.push(ms);
          resolve();
        });
        const output = document.createElement("output");
        output.textContent = "first content";
        document.body.appendChild(output);
        wait.rendered();
        wait.rendered();
      });
      return values;
    }, helper);
    assert.equal(measurements.length, 1);
    assert.ok(measurements[0] > 0);
    const t = Date.now() - 5000;
    await send(
      [
        {
          Kind: "agent",
          Name: "decision-node",
          Span: "decision",
          Trace: "degraded-trace",
          Extra: {
            Status: "DEGRADED",
            Business: "ERROR",
            Reason: "callback failed",
            HTTPStatus: 503,
          },
        },
        {
          Kind: "rag",
          Name: "fusion-probe",
          Trace: "degraded-trace",
          Span: "decision",
          Extra: {
            Payload: {
              Candidates: [
                { ID: "selected-demo", Selected: true, Score: 0.84 },
              ],
              Decision: {
                Source: "document",
                Routes: [
                  { Name: "Milvus", Status: "SUCCESS", Hits: 2, Millis: 6 },
                ],
                SelectedBy: ["Milvus"],
                AfterDedup: 2,
                Rerank: {
                  Name: "cross",
                  Status: "TIMEOUT",
                  Reason: "use original order",
                  Millis: 123,
                },
              },
            },
          },
        },
        {
          Kind: "rag",
          Name: "design-probe",
          Extra: {
            Payload: {
              Candidates: [],
              Decision: { Source: "bypass", Reason: "design" },
            },
          },
        },
        {
          Kind: "wait",
          Name: "visible",
          Extra: {
            Session: "roundtrip",
            Round: 1,
            Payload: {
              ModelStart: 2,
              FirstContent: 22,
              FirstPush: 24,
              Visible: 41,
              Thinking: 12345,
            },
          },
        },
        {
          Kind: "wait",
          Name: "pushed",
          Extra: {
            Session: "not-confirmed",
            Round: 2,
            Payload: { FirstPush: 15 },
          },
        },
        ...[
          "planned",
          "queued",
          "started",
          "callback",
          "writeback",
          "finished",
        ].map((Name, i) => ({
          Kind: "task",
          Project: "ZTimer",
          Service: "ztimer",
          Name,
          Task: "zt-job",
          Value: i,
          Extra: {
            Status: "SUCCESS",
            Business: i === 5 ? "ERROR" : "",
            Payload: {
              Scheduled: t,
              Occurred: t + i * 10,
              Attempt: i ? "exec-a" : "",
              GraceMillis: 100,
            },
          },
        })),
        {
          Kind: "task",
          Project: "ZTimer",
          Service: "xtimer",
          Name: "planned",
          Task: "zt-late",
          Extra: {
            Payload: { Scheduled: t, Occurred: t - 1000, GraceMillis: 100 },
          },
        },
      ],
      t,
    );
    await btn("Agent 调试").click();
    await label("执行状态").selectOption("DEGRADED");
    await label("业务结果").selectOption("ERROR");
    await btn("查询链路").click();
    await btn("degraded-trace").click();
    await p
      .locator(".node-detail")
      .getByText(/callback failed/)
      .first()
      .waitFor();
    assert.match(await p.locator(".node-detail").innerText(), /业务失败/);
    await btn("AI 分析").click();
    await label("分析类型").selectOption("rag");
    await p.getByText(/重排降级 100%/).waitFor();
    await p
      .locator("tr")
      .filter({ hasText: "fusion-probe" })
      .getByRole("button")
      .click();
    await p.getByText("use original order", { exact: true }).waitFor();
    await p.getByText("selected-demo", { exact: true }).waitFor();
    await label("分析类型").selectOption("wait");
    await p.getByText(/平均等待 41 ms/).waitFor();
    await p
      .getByRole("cell", { name: "已推送，未确认显示", exact: true })
      .waitFor();
    assert.match(
      await p.locator("tr").filter({ hasText: "roundtrip" }).innerText(),
      /12,345.*2.*20.*2.*24.*41/s,
    );
    await label("等待结果").selectOption("pushed");
    await btn("查询").click();
    await p.getByText(/浏览器确认 0 \/ 1/).waitFor();
    assert.equal(await p.getByRole("cell", { name: "roundtrip" }).count(), 0);
    await p.getByRole("cell", { name: "not-confirmed", exact: true }).waitFor();
    await btn("运行监控").click();
    await p.getByText("已接收", { exact: true }).first().waitFor();
    await btn("告警管理").click();
    await label("监测指标").selectOption("heartbeat");
    await label("监测名称").fill("scheduler");
    await btn("新增规则").click();
    await p.getByText(/心跳中断 scheduler/).waitFor();
    await label("项目").selectOption("ZTimer");
    await btn("业务监控").click();
    await btn("任务执行").click();
    await btn("zt-job").click();
    await p.getByText("HTTP 回调", { exact: true }).waitFor();
    await label("任务状态").selectOption("missing");
    await btn("zt-late").waitFor();
    assert.equal(await btn("zt-job").count(), 0);
    await btn("← 业务指标").click();
    await btn("任务执行").waitFor();
    await label("项目").selectOption("InterviewAgent");
    const pairTime = Date.now() - 4000;
    for (const after of [false, true]) {
      const Trace = after ? "probe-after" : "probe-before";
      const Span = after ? "b" : "a";
      const events = [
        {
          Kind: "agent",
          Name: "Plan",
          Value: after ? 200 : 400,
          Extra: {
            Status: after ? "SUCCESS" : "DEGRADED",
            Retries: after ? 0 : 2,
          },
        },
        {
          Kind: "function",
          Span: Span + "1",
          Parent: Span,
          Name: "rank",
          Value: after ? 50 : 100,
          Extra: { Started: pairTime - 170 },
        },
        {
          Kind: "function",
          Span: Span + "2",
          Parent: Span,
          Name: "rank",
          Value: 20,
          Extra: { Started: pairTime - 50 },
        },
        {
          Kind: "function",
          Span: Span + "3",
          Parent: Span,
          Name: after ? "new-step" : "obsolete",
          Value: 4,
        },
        {
          Message: "input",
          Level: "DEBUG",
          Extra: {
            Phase: "input",
            Payload: {
              options: { topK: after ? 9 : 4 },
              phone: "private-number",
              password: "secret-fixture",
            },
          },
        },
        {
          Message: "output",
          Level: "DEBUG",
          Extra: { Phase: "output", Payload: { ok: after } },
        },
        {
          Kind: "rag",
          Name: "hybrid",
          Extra: {
            Payload: {
              Candidates: [
                {
                  ID: "moving",
                  Vector: after ? 1 : 4,
                  Fused: after ? 1 : 3,
                  Selected: after,
                  Score: 0.8,
                },
                {
                  ID: after ? "added-doc" : "removed-doc",
                  BM25: 1,
                  Score: 0.5,
                },
              ],
            },
          },
        },
        {
          Kind: "llm",
          Name: "test",
          Extra: {
            Payload: { Model: "test", Input: after ? 100 : 200, Output: 50 },
          },
        },
        {
          Level: "ERROR",
          Code: "E_TEST",
          Message: "load task " + (after ? 33 : 44) + " timeout",
          Extra: { Site: "probe.go:12" },
        },
      ];
      await send(
        events.map((e) => ({ Trace, Span, User: Trace + "-user", ...e })),
        pairTime + (after ? 100 : 0),
      );
    }
    await btn("日志管理").click();
    await btn("错误聚类").click();
    const group = p.locator(".incident-list tr").filter({ hasText: "E_TEST" });
    await group.getByRole("button").click();
    assert.equal(await group.locator("td").nth(3).innerText(), "2");
    assert.equal(await group.locator("td").nth(4).innerText(), "2");
    await btn("查看现场").click();
    await p.getByText("完整性未知", { exact: true }).waitFor();
    const pending = p.waitForEvent("download");
    await p.getByRole("link", { name: "导出脱敏现场" }).first().click();
    const file = await pending;
    const exported = require("node:fs").readFileSync(await file.path(), "utf8");
    assert.equal(JSON.parse(exported).rows.length, 9);
    assert.doesNotMatch(
      exported,
      /secret-fixture|private-number|probe-after-user/,
    );
    await btn("链路列表").click();
    const chooseTrace = async (id, action) =>
      p
        .locator("tbody tr")
        .filter({ hasText: id })
        .getByRole("button", { name: action, exact: true })
        .click();
    await chooseTrace("probe-before", "设为基准");
    await chooseTrace("probe-after", "与基准对比");
    const compared = p.locator(".comparison");
    await compared.getByText("/options/topK", { exact: true }).waitFor();
    const comparedRow = (name) =>
      compared.locator("tbody tr").filter({ hasText: name }).first();
    assert.match(await comparedRow("总 Token").innerText(), /250.*150.*-100/s);
    assert.match(await comparedRow("rank #2").innerText(), /20.*20/s);
    assert.match(await comparedRow("new-step").innerText(), /新增/);
    assert.match(await comparedRow("obsolete").innerText(), /移除/);
    assert.match(
      await comparedRow("moving").innerText(),
      /变化.*未采用.*采用/s,
    );
    assert.match(await comparedRow("added-doc").innerText(), /新增/);
    assert.match(await comparedRow("removed-doc").innerText(), /移除/);
    assert.match(await comparedRow("重试次数").innerText(), /2.*0.*-2/s);
    await btn("交换 A / B").click();
    await compared
      .locator("tr")
      .filter({ hasText: "new-step" })
      .filter({ hasText: "移除" })
      .waitFor();
    await btn("关闭对比").click();
    await btn("对比 Trace").click();
    await label("基准 Trace ID").fill("probe-before");
    await label("对比 Trace ID").fill("unknown-probe");
    await btn("开始对比").click();
    await p.getByText(/B 链路查询失败/).waitFor();
    assert.deepEqual(errors, []);
    console.log(
      "Browser OK: incident clusters, full export, trace comparison, diagnostics, outcomes, RAG decisions, waiting time, task lifecycle, heartbeat, nine tabs, alerts, AI analysis, runtime, advanced filters, waterfall, dynamic debug, trace tree, nested JSON, projects, drilldown, bulk rules, empty → live, late insert, pagination, method, level, text, trace, saved view, code, time",
    );
  } finally {
    await browser.close();
  }
})().catch((err) => {
  console.error(err);
  process.exitCode = 1;
});
