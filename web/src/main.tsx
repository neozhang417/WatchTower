import {useState,useEffect} from 'react'
import {createRoot} from 'react-dom/client'
import './style.css'

const views = ['被调监控','主调监控','资源监控','业务监控','日志']
function App(){
 const [projects,setProjects]=useState<string[]>([])
 const [project,choose]=useState('')
 const [view,open]=useState(views[0])
 const [err,setErr]=useState(false)
 useEffect(()=>{
   fetch('/api/projects').then(r=>r.json()).then((list:string[])=>{
    setProjects(list)
    const saved=localStorage.getItem('project')||''
    choose(list.includes(saved)?saved:list[0])
   }).catch(()=>setErr(true))
 },[])
 return <>
 <header><b><i>◈</i> 望塔</b><select aria-label="项目" value={project} onChange={e=>{
  choose(e.target.value);localStorage.setItem('project',e.target.value)
 }}>{projects.map(p=><option key={p}>{p}</option>)}</select>
 <small>本地工作区</small></header>
 <main>
 <nav>{views.map(v=><button key={v} aria-pressed={v===view} onClick={()=>open(v)}>{v}</button>)}</nav>
 <section><strong>{project} / {view}</strong>
 <article><svg width="96" height="54" viewBox="0 0 96 54" fill="none" strokeWidth="3" strokeLinecap="round" strokeLinejoin="round"><path stroke="#dee6f4" d="M4 4v45h88M4 18h88M4 33h88"/><path stroke="#385cde" d="M5 36h17l8-11 12 7 14-23 13 20 10-9h12"/></svg>
 <h2>{err?'项目列表加载失败':'等待接入数据'}</h2>
 <p>{err?'请检查本地服务后刷新。':project+' 的'+view+'尚未接入。'}</p></article></section>
 </main></>
}
createRoot(document.getElementById('root')!).render(<App/>)
