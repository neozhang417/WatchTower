// Run after the InterviewAgent TestLocalRAGLogs integration probe.
const {chromium}=require("playwright");
const assert=require("node:assert/strict");
(async()=>{
 const b=await chromium.launch(process.platform==="win32"?{channel:"msedge"}:{});
 try{
 const p=await b.newPage({viewport:{width:1366,height:850}});
 await p.goto("http://127.0.0.1:8787");
 p.setDefaultTimeout(6000);
 await p.getByText("RAG 检索日志",{exact:true}).waitFor();
 await p.locator(".events tbody tr").first().waitFor();
 assert.deepEqual(await p.getByLabel("项目",{exact:true}).locator("option").allTextContents(),["InterviewAgent"]);
 await p.getByLabel("检索方式").selectOption("BM25.Retrieve");
 await p.getByText(/命中 6 条/).first().waitFor();
 await p.getByLabel("日志级别").selectOption("INFO");
 await p.getByText(/命中 0 条/).first().waitFor();
 await p.getByRole("button",{name:"详情"}).first().click();
 await p.getByText(/Trace ID ·/).first().click();
 await p.locator(".events tbody tr").first().waitFor();
 await p.getByRole("button",{name:"重置"}).click();
 await p.getByLabel("检索方式").selectOption("Milvus.RetrieveByUser");
 await p.getByText(/命中 1 条/).first().waitFor();
 await p.getByLabel("日志级别").selectOption("ERROR");
 await p.getByText(/MILVUS_FIELD_TYPE/).first().waitFor();
 await p.getByRole("button",{name:"重置"}).click();
 await p.locator(".events tbody tr").first().waitFor();
 if(process.env.WT_SHOT)await p.screenshot({path:process.env.WT_SHOT});
 console.log("RAG-only filters, hits, misses, traces and errors OK");
 }finally{await b.close()}
})();
