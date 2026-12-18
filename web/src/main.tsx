import {useEffect,useState,useRef,useCallback} from 'react'
import {createRoot} from 'react-dom/client'
import {Activity,KeyRound,LayoutGrid,PanelsTopLeft,LibraryBig,RefreshCw,ServerCog} from 'lucide-react'
import {type Action,type Reply,type State,mergeState,normalize,parseRoute,route} from './model'
import {Alert,SessionContext,Dialog} from './ui'
import {Overview,Create,Environments,Monitor} from './Dashboard'
import {Workbench} from './Workbench'
import {Facts} from './Facts'
import './style.css'

const pages=[['overview','场景总览',LayoutGrid],['work','场景工作台',PanelsTopLeft],['monitor','监控中心',Activity],['facts','代码事实库',LibraryBig]] as const

class Rejection extends Error {
  status:number
  constructor(message:string,status:number){super(message);this.status=status}
}
type Health={status:string,format:number,active:number,capacity:number,seq:number,scenarios:number,checks:number}
const local=['localhost','127.0.0.1','[::1]'].includes(location.hostname)

async function request<T>(url:string,key:string,body?:string):Promise<T>{
  const res=await fetch('/api/'+url,{cache:'no-store',method:body?'POST':'GET',body,
    headers:{'X-Atlas-Client':'web',...(body?{'Content-Type':'application/json'}:{}),...(key?{Authorization:'Bearer '+key}:{})}})
  const raw=await res.text()
  if(!res.ok)throw new Rejection(JSON.parse(raw).error||res.statusText,res.status)
  const value=JSON.parse(raw,normalize)
  return value
}
function App(){
  const [hash,setHash]=useState(location.hash)
  const [data,setData]=useState<State>()
  const [problem,error]=useState('')
  const [connection,warn]=useState('')
  const [busy,setBusy]=useState(false)
  const [health,report]=useState<Health>()
  const [modal,open]=useState('')
  const [token,setToken]=useState('')
  const session=useRef(''), generation=useRef(0), seq=useRef(0), sending=useRef(false)
  const retry=useRef<{payload:string,id:string}|null>(null)
  const page=parseRoute(hash)
  const current=pages.find(p=>p[0]===page[0])||pages[0]
  const show=(name:string)=>{
    error('')
    open(name==='create'&&!data?.envs.length?'env':name)
    if(name==='health'){
      report(undefined)
      request<Health>('health',session.current).then(report).catch(()=>error('无法获取当前运行状态'))
    }
  }
  async function download(sid:string,fid:string){
    setBusy(true);error('')
    try{
      const res=await fetch('/api/facts/'+encodeURIComponent(sid)+'/'+encodeURIComponent(fid),{
        cache:'no-store',headers:{'X-Atlas-Client':'web',...(session.current?{Authorization:'Bearer '+session.current}:{})}
      })
      if(!res.ok)throw Error()
      const url=URL.createObjectURL(await res.blob())
      const a=document.createElement('a')
      a.href=url;a.download=sid+'-'+fid+'.json';a.click()
      window.setTimeout(()=>URL.revokeObjectURL(url),30000)
    }catch{error('导出失败，请检查访问权限和连接后重试。')}
    finally{setBusy(false)}
  }
  const close=()=>show('')
  const accept=(next:State)=>{
    seq.current=next.seq
    setData(prev=>mergeState(prev,next))
    warn('')
  }
  const refresh=useCallback(async()=>{
    if(sending.current)return
    const ticket=++generation.current
    try{
      const state=await request<State>('state?since='+seq.current,session.current)
      if(generation.current===ticket)accept(state)
    }catch(e){
      if(generation.current!==ticket)return
      if(e instanceof Rejection&&[401,403].includes(e.status)){
        const attempted=!!session.current
        session.current='';setData(undefined);seq.current=0;open('');retry.current=null
        warn(attempted||e.status===403?e.message:'请登录工作区')
      }
      else warn('连接中断。请检查本地服务后刷新。')
    }
  },[])
  useEffect(()=>{
    const navigate=()=>{
      setHash(location.hash);open('');error('');retry.current=null
      void refresh()
    }
    window.addEventListener('hashchange',navigate)
    window.addEventListener('focus',refresh)
    void refresh()
    return ()=>{window.removeEventListener('hashchange',navigate);window.removeEventListener('focus',refresh)}
  },[refresh])
  useEffect(()=>{
    document.title=current[1]+' · 代码图谱'
    window.scrollTo(0,0)
  },[current])
  useEffect(()=>{
    if(!data&&!session.current&&connection)return
    const handle=window.setInterval(refresh,connection?6000:3000)
    return ()=>clearInterval(handle)
  },[data,connection,refresh])
  async function act(action:Action,owner?:string){
    if(sending.current)return
    const payload=JSON.stringify(action)
    const requestId=retry.current?.payload===payload?retry.current.id:crypto.randomUUID()
    sending.current=true;setBusy(true);error('')
    generation.current++
    try{
      const reply=await request<Reply>('action',owner||session.current,JSON.stringify({...action,requestId}))
      retry.current=null
      accept(reply.state)
      return reply
    }catch(e){
      if(e instanceof Rejection){retry.current=null;error(e.message)}
      else{
        if(action.op!=='preview')retry.current={payload,id:requestId}
        error('未收到回执。核对当前状态后，可原样重试。')
      }
    }finally{
      sending.current=false;setBusy(false);void refresh()
    }
  }
  const login=<form className="stack" onSubmit={e=>{
    e.preventDefault();session.current=token.trim();setToken('');close()
    seq.current=0;setData(undefined);retry.current=null;void refresh()
  }}>
    {!data&&<><h1>连接代码图谱</h1><code>{location.host}</code></>}
    <label>工作区访问令牌<input autoComplete="off" type="password" value={token} onChange={e=>setToken(e.target.value)} placeholder={local?"本机默认可留空":"输入管理员提供的 editor.key"}/></label>
    <small>访问令牌仅保存在当前页面内存中。清空后连接可退出身份。审批时单独输入负责人密钥。</small>
    <button disabled={busy} className="primary">连接工作区</button>
  </form>
  return <SessionContext.Provider value={{data:data!,act,busy,problem,show,download}}>
    <header><div className="top">
      <a className="brand" href="#/overview">
        <svg viewBox="0 0 32 32" aria-hidden="true"><path fill="#5b50df" d="M16 1 31 9.5 16 18 1 9.5Z"/><path fill="#332d8f" d="M1 14 14 21.5V31L1 23.5Z"/><path fill="#918bff" d="M31 14 18 21.5V31L31 23.5Z"/></svg>代码图谱
      </a>
      <nav>{pages.map(([id,title,Icon])=><a key={id} href={route(id)} aria-current={current[0]===id?'page':undefined}><Icon/>{title}</a>)}</nav>
      <div className="row tools">
        <button className="icon" title="运行状态" aria-label="运行状态" disabled={!data||busy} onClick={()=>show('health')}><Activity/></button>
        <button className="icon" title="刷新" aria-label="刷新" onClick={()=>void refresh()} disabled={busy}><RefreshCw className={busy?'spin':''}/></button>
        <button className="icon" disabled={!data||busy} onClick={()=>show('env')} title="代码环境" aria-label="代码环境"><ServerCog/><span>代码环境</span></button>
        <button className="icon" disabled={!data||busy} aria-label="访问身份" title="访问身份" onClick={()=>show('auth')}><KeyRound/></button>
      </div>
    </div></header>
    <main>
      <Alert>{(connection!=='请登录工作区'&&connection)||(!modal&&problem)}</Alert>
      {!data?<section className="box sign">{connection?login:'正在连接工作区…'}</section>:
        current[0]==='work'?<Workbench page={page}/>:current[0]==='monitor'?<Monitor/>:
        current[0]==='facts'?<Facts page={page}/>:<Overview/>}
    </main>
    {data&&modal==='health'&&<Dialog title="运行状态" close={close}>
      {health?<div className="stack">
        <h3>{health.status==='ok'?'服务正常':health.status}</h3>
        <p>并发任务 {health.active} / {health.capacity}</p>
        <p>场景 {health.scenarios} · 检查 {health.checks} · 事件序号 {health.seq}</p>
        <small>数据格式 v{health.format} · {location.host}</small>
        <button onClick={()=>show('health')}>更新状态</button>
      </div>:!problem&&'正在获取状态…'}
    </Dialog>}
    {data&&(modal==='env'?<Environments close={close}/>:modal==='create'?<Create close={close}/>:modal==='auth'?<Dialog title="访问身份" close={()=>{setToken('');close()}}>{login}</Dialog>:null)}
  </SessionContext.Provider>
}
createRoot(document.getElementById('root')!).render(<App/>)
