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
    async function send(es) {
      const r = await fetch(origin + "/api/ingest", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(
          es.map((e, i) => ({ ...base, At: now + i, ...e })),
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
    ]);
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
    await send([{Message: "late arrival", At: now + 90, Trace: "late"}]);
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
    assert.deepEqual(await p.locator(".events .msg").allTextContents(),
      ["BM25 开始检索", "BM25 命中 6 条"]);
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
    assert.deepEqual(errors, []);
    console.log(
      "Browser OK: empty → live, 86 rows, pagination, method, level, text, trace, saved view, code, time",
    );
  } finally {
    await browser.close();
  }
})().catch((err) => {
  console.error(err);
  process.exitCode = 1;
});
