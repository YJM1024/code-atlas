import {createContext, useContext, useEffect, useRef, useState, type ReactNode} from 'react'
import { X, ArrowRight, AlertCircle, BookOpen, LockKeyhole, Search } from 'lucide-react'
import { type State,type Scenario,type Action,type Reply,type Environment,type Fact, status,library,version,scope,findFact,route } from './model'

export type Session={
  data:State
  act:(action:Action,owner?:string)=>Promise<Reply|undefined>
  busy:boolean
  download:(sid:string,fid:string)=>Promise<void>
  problem:string
  show:(name:string)=>void
}
export const SessionContext=createContext<Session>(null!)
export const useSession=()=>useContext(SessionContext)
export function useAction(s:Scenario){
  const {act}=useSession()
  return (action:Action,owner?:string)=>act({...action,scenario:s.id,revision:s.revision},owner)
}
export function Alert({children}:{children:ReactNode}) {
  return children?<div role="alert" className="alert"><AlertCircle/>{children}</div>:null
}
export function Badge({name}:{name:string}) {
  return <span className={'badge '+name}>{status[name]||name}</span>
}
export function Blank({title,children}:{title:string,children?:ReactNode}){
  return <div className="blank"><BookOpen/><h3>{title}</h3>{children}</div>
}
export function SearchBox({value,onChange,placeholder}:{value:string,onChange:(value:string)=>void,placeholder:string}){
  return <label className="search"><Search/><input aria-label={placeholder} type="search" placeholder={placeholder} value={value} onChange={e=>onChange(e.target.value)}/></label>
}
export function Dialog({title,close,children}:{title:string,close:()=>void,children:ReactNode}){
  const ref=useRef<HTMLDialogElement>(null)
  const {problem,busy}=useSession()
  useEffect(()=>{
    const el=ref.current!
    el.showModal()
    return ()=>el.close()
  },[])
  return <dialog aria-label={title} ref={ref} onCancel={e=>{e.preventDefault();if(!busy)close()}}>
    <div className="row spread"><h2>{title}</h2><button aria-label="关闭" className="icon" disabled={busy} onClick={close}><X/></button></div>
    <Alert>{problem}</Alert>
    {children}
  </dialog>
}
export function Owner({submit,label}:{submit:(value:string)=>void,label:string}){
  const {busy}=useSession()
  const [key,set]=useState('')
  return <form className="stack" onSubmit={e=>{e.preventDefault();submit(key.trim());set('')}} autoComplete="off">
    <label>负责人密钥<input type="password" placeholder="数据目录中的 owner.key" autoComplete="off" required value={key} onChange={e=>set(e.target.value)}/></label>
    <button className="primary" disabled={busy||!key.trim()}><LockKeyhole/>{label}</button>
  </form>
}
export function Repos({env}:{env:Environment}){
  const {data}=useSession()
  return <div className="stack slim">
    <b>{env.name} · r{env.revision}</b>
    {Object.entries(env.inputs||{}).map(([k,v])=><code key={k}>{k}={v}</code>)}
    {env.inputDigest&&<small>输入摘要 · {env.inputDigest}</small>}
    <small>{env.catalog?'启用服务目录':'按代码检索'} · {env.repos.length} 个仓库</small>
    {env.repos.map(r=><div className="repo" key={r.id}>
      <b>{r.id}</b> {data.denied.includes(r.id)&&<Badge name="无权读取"/>}
      <code>{r.commit||r.ref}</code>
      <small>{r.url} {r.time}</small>
    </div>)}
  </div>
}
export function Reuse({s,id,from}:{s:Scenario,id:string,from?:string}){
  if(!from)return null
  const source=findFact(s,from)
  const key='conclusion:'+id
  return <div className="row wrap">
    <Badge name="复用已审结论"/>
    {source?.digest&&source.versions?.[key]
      ?<a href={route('facts',s.id,source.id,'conclusion',key)}>查看原结论 · S{version(s,source)} · {id}<ArrowRight/></a>
      :<small>原事实暂不可访问</small>}
  </div>
}
export function ExportFact({s,f}:{s:Scenario,f:Fact}){
  const {download,busy}=useSession()
  return <button disabled={busy} onClick={()=>void download(s.id,f.id)}>导出事实 JSON</button>
}
export function ToFacts({s,f}:{s:Scenario,f?:Fact}){
  return f?.digest?<a className="button" href={library(s,f)}>S{version(s,f)} · {scope(s,f)}事实<ArrowRight/></a>:null
}
export function Stats({items}:{items:[string,number,ReactNode][]}){
  return <div className="stats">{items.map(([name,count,icon])=><div key={name}><i>{icon}</i><div>{name}<strong>{count}</strong></div></div>)}</div>
}
