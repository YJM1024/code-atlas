import type {Insight} from './insight'
export type Repo = {id:string,url:string,ref:string,commit?:string,time?:string}
export type Environment = {id:string,name:string,revision:number,repos:Repo[],catalog:boolean,inputs?:Record<string,string>,inputDigest?:string}
export type Question = {question:string,entry:string,group:string,hints?:string[]}
export type Design = Question & {inputs?:Record<string,string>,questions?:(Question & {id:string})[],columns:string[],maxTasks:number}
export type Stage = {id:string,version:number,stage:number,at:string,actor:string,reason:string,design:Design,fact?:string,run?:string}
export type AnalysisMode = 'static'|'model'|'sdk'
export type TaskReport = {
  id:string,questionId:string,repo:string,commit:string,
  stage:'queued'|'running'|'verifying'|'done'|'failed'|'blocked'|'cancelled',
  direction:string,entry:string,operation:string,calls:number,maxCalls:number,
  bytes:number,elapsedMs:number,turns:number,tokens?:number|null,cost?:number|null,
  budgetUSD:number,code?:string,message?:string,operations?:string[]
}
export type Run = {budgetUSD?:number,taskReports?:TaskReport[],id:string,attempt:number,status:string,message:string,started:string,finished?:string,env:Environment,check?:string}
export type Column = {id:string,title:string,evidence:string[]}
export type Row = {id:string,cells:Record<string,string>,evidence?:Record<string,string[]>}
export type Source = {id:string,repo:string,url?:string,time?:string,commit:string,entry:string,steps:Step[]}
export type Step = {readId?:string,digest?:string,id:string,file:string,line:number,end:number,kind:string,detail:string,function?:string,note?:string,parent?:string}
export type Evidence = {id:string,title:string,detail:string,sources:string[],links?:{from:string,to:string,detail:string}[]}
export type Result = {insight?:Insight,taskReports?:TaskReport[],reviewRequired?:boolean,summaryEvidence:string,metrics?:{tool_calls:number,files:number,bytes:number,elapsed_ms:number,tokens?:number,cost?:number},summary:string,columns:Column[],rows:Row[],sources:Source[],evidence:Evidence[],unknowns:string[],tasks:string[],engine:string}
export type Conclusion = {id:string,title:string,result:Result,reusedFrom?:string}
export type ReviewItem = {id:string,claim:string,text:string,evidence:string[]}
export type Fact = {reviewItems?:ReviewItem[],conclusions?:Conclusion[],id:string,version:number,digest:string,node:string,at:string,design:Design,env:Environment,result:Result,issues:string[],base:string,versions:Record<string,number>,refs:Record<string,Record<string,number>>,run:Run,requirements:{id:string,title:string,children?:string[],conclusions?:string[]}[]}
export type Comment = {id:string,at:string,fact:string,target:string,text:string,actor:string,resolved:boolean}
export type Event = {seq:number,at:string,scenario:string,message:string}
export type Check = {id:string,scenario:string,base:string,status:string,at:string,message:string,changes:string[],run?:string,fact?:string,env:Environment}
export type Scenario = {id:string,name:string,env:string,revision:number,version:number,stage:number,design:Design,nodes:Stage[],facts:Fact[],comments:Comment[],candidate:string,baseline:string,published:string[],run?:Run,interval:number,next?:string,versions:Record<number,string>,attempts:Run[],approvals:{fact:string,reviewed?:string[],digest:string,actor:string,at:string,version:number}[]}
export type State = {analysisMode?:AnalysisMode,envs:Environment[],scenarios:Scenario[],checks:Check[],events:Event[],seq:number,denied:string[]}
export type Action = {op:string,reviewed?:string[],scenario?:string,revision?:number,name?:string,env?:Environment,envId?:string,design?:Design,reason?:string,stage?:number,digest?:string,fact?:string,target?:string,text?:string,interval?:number,check?:string}
export type Reply = {state:State,id?:string,preview?:Result,previews?:Conclusion[],replay?:boolean}

export const stages=['','需求讨论','试点分析','产出设计','工作流创建','事实生产','检查与审阅','定时监控']
export const status: Record<string,string>={queued:'排队中',blocked:'受阻',verifying:'核验中',cancelled:'已取消',active:'执行中',published:'已完成',abandoned:'已废弃',running:'运行中',paused:'已暂停',failed:'失败',done:'已完成',checking:'正在检查',analyzing:'正在分析',pending:'待分析',unchanged:'无变化',review:'待审阅',stale:'基线已过期'}
export const time=(at?:string)=>at ? new Date(at).toLocaleString('zh-CN',{month:'2-digit',day:'2-digit',hour:'2-digit',minute:'2-digit',second:'2-digit',hour12:false}):'—'
export const uniq=<T,>(values:T[])=>Array.from(new Set(values))
export const design = (env:Environment):Design=>({
  question:'',entry:env.repos[0]?.id||'',group:'',columns:[],maxTasks:32,
})
export const conclusions=(f:Fact)=>f.conclusions?.length?f.conclusions:[{id:'C1',title:f.design.question,result:f.result}]
export const roots=(f:Fact)=>{
  const nested=new Set(f.requirements.flatMap(r=>r.children||[]))
  return f.requirements.filter(r=>!nested.has(r.id)).map(r=>'requirement:'+r.id)
}
export const questions=(d:Design)=>[d,...d.questions||[]]
export const tagsOf=(d:Design)=>questions(d).flatMap(q=>q.group.split('/')).filter(Boolean)
export function parseInputs(raw:string) {
  const entries=new Map<string,string>()
  for(const line of raw.split('\n')){
    if(!line.trim())continue
    const sep=line.indexOf('='), key=line.slice(0,sep).trim(), value=line.slice(sep+1).trim()
    if(sep<1||!key||!value||entries.has(key))throw Error('配置请按每行 键=值 填写，名称不可重复，值不可为空')
    entries.set(key,value)
  }
  return Object.fromEntries(entries)
}
export const describeInputs=(inputs?:Record<string,string>)=>Object.entries(inputs||{}).map(([k,v])=>k+'='+v).join('\n')
export const findFact=(s:Scenario,id?:string)=>s.facts.find(f=>f.id===id)
export const last=(s:Scenario)=>s.nodes[s.nodes.length-1]
export const pending=(s:Scenario)=>s.stage===6?'待审阅':s.stage===5&&s.run?.status==='failed'?'待恢复':s.stage===5&&s.run?.status==='paused'?'待继续':s.stage<5?'待确认':''
export const scope=(s:Scenario,f:Fact)=>s.baseline===f.id?'正式':s.candidate===f.id?'候选':'历史'
export const version=(s:Scenario,f:Fact)=>s.approvals.find(a=>a.fact===f.id)?.version??f.version

// Array fields are nil in a fresh Go workspace. Optional objects remain optional.
export function normalize<T>(key:string, value:T):T|never[]{
  if(value===null && ['envs','scenarios','checks','events','denied','repos','columns','nodes','facts','comments','published','attempts','approvals','changes','issues','requirements','rows','sources','evidence','tasks','unknowns','steps','links'].includes(key))return []
  return value
}
export function mergeState(prev:State|undefined, next:State):State {
  if(!prev)return next
  if(next.seq<prev.seq)return prev
  if(next.events[0]?.seq===1)return next
  return {...next,events:[...prev.events,...next.events.filter(e=>e.seq>prev.seq)].slice(-500)}
}

export const route=(...parts:string[])=>'#/'+parts.map(encodeURIComponent).join('/')
export function parseRoute(hash:string){
  try{return hash.slice(2).split('/').map(decodeURIComponent)}catch{return []}
}
export const workspace=(s:Scenario,node='')=>route('work',s.id,node)
export const library=(s:Scenario,f:Fact)=>route('facts',s.id,f.id)
export function citations(result:Result,row?:string,col?:string) {
  const a=result.rows.find(r=>r.id===row)?.evidence
  const b=result.columns.find(c=>c.id===col)
  return uniq([...(a?.['*']||[]),...(a?.['']||[]),...(b?.evidence||[]),...(col&&a?.[col]||[])])
}
export function references(f:Fact,key:string,reverse=false){
  if(reverse)return Object.keys(f.refs||{}).filter(k=>f.refs[k]?.[key]===f.versions[key])
  return Object.entries(f.refs?.[key]||{}).filter(([k,v])=>f.versions[k]===v).map(([k])=>k)
}
