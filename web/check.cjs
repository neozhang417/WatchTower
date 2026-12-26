const {chromium}=require('playwright');
(async()=>{
const b=await chromium.launch({args:['--no-sandbox']})
try{
const p=await b.newPage()
p.setDefaultTimeout(3000)
await p.goto('http://127.0.0.1:8787')
await p.selectOption('select','ZTimer')
await p.getByText('日志',{exact:true}).click()
await p.getByText('ZTimer / 日志').waitFor()
await p.reload()
await p.getByText('ZTimer / 被调监控').waitFor()
await p.selectOption('select','InterviewAgent')
await p.getByText('InterviewAgent / 被调监控').waitFor()
console.log(await p.title(),'ok')
}finally{await b.close()}
})()
