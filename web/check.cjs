const { chromium } = require("playwright");
const assert = require("node:assert/strict");
(async () => {
  const b = await chromium.launch(
    process.platform === "win32" ? { channel: "msedge" } : {},
  );
  try {
    const p = await b.newPage({ viewport: { width: 1366, height: 850 } });
    p.setDefaultTimeout(6000);
    p.on("pageerror", (error) => console.log(error.message));
    await p.goto("http://127.0.0.1:8787");
    const project = p.getByLabel("项目", { exact: true });
    const click = async (name) =>
      p.getByRole("button", { name, exact: true }).first().click();
    await project.selectOption("ZTimer");
    await click("日志");
    await p.getByLabel("时间范围").selectOption("custom");
    const dt = p.locator('input[type="datetime-local"]');
    await dt.first().fill("2026-12-06T16:48");
    await dt.last().fill("2026-12-06T23:40");
    await p.locator("tbody tr").first().waitFor();
    assert.equal(await p.locator("tbody tr").count(), 80);
    await click("详情");
    await p.locator("pre").waitFor();
    await click("收起");
    await click("下一页");
    await p.getByText(/^2 \/ /).waitFor();
    const search=p.getByLabel("关键词");
    await search.fill("scheduler_");
    await search.press("Enter");
    await p.getByText(/238,060/).first().waitFor();
    await click("重置");
    await p.getByLabel("日志级别").selectOption("ERROR");
    await p.locator(".events .danger").first().waitFor();
    await project.selectOption("InterviewAgent");
    await p.getByLabel("时间范围").selectOption("30");
    await p
      .getByText(/本地接入检查/)
      .first()
      .waitFor();
    await click("被调监控");
    await p.locator(".trend").first().waitFor();
    await p.locator(".metrics .danger").click();
    await click("关联日志");
    await p.locator(".events tbody").waitFor();
    await click("← 返回");
    await p.locator(".metrics").waitFor();
    await click("被调监控");
    await p.getByLabel("统计对象").selectOption("agent");
    await click("下钻函数");
    await p.locator(".events tbody").waitFor();
    await click("业务监控");
    await p.locator(".trend").waitFor();
    await click("资源监控");
    await p.locator(".trend").waitFor();
    await p.reload();
    await p.locator(".metrics").waitFor();
    assert.equal(await project.inputValue(), "InterviewAgent");
    console.log(
      "OK: project, logs, filters, pagination, drilldown, resource, reload",
    );
    if (process.env.WT_SHOT) await p.screenshot({ path: process.env.WT_SHOT });
  } finally {
    await b.close();
  }
})();
