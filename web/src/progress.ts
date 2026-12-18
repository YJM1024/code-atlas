import {conclusions,type Fact,type Run,type TaskReport} from './model.ts'

export const modeName={static:'静态分析',model:'模型分析',sdk:'Agents SDK'}
export const intervention=(t:TaskReport)=>t.stage==='blocked'||t.stage==='failed'
export const activeTask=(t:TaskReport)=>t.stage==='running'||t.stage==='verifying'
export function runAction(status:string){
  switch(status){
    case 'running':return 'pause'
    case 'paused':return 'resume'
    case 'failed':return 'retry'
  }
}

export function factTasks(f:Fact){
  if(f.run.taskReports?.length)return f.run.taskReports
  return conclusions(f).flatMap(c=>c.reusedFrom?[]:c.result.taskReports||[])
}

export function canInspect(run:Run,denied:string[]){
  return !run.env?.repos?.some(r=>denied.includes(r.id))&&!run.taskReports?.some(t=>denied.includes(t.repo))
}

const missing='未知'
export const quantity=(value?:number|null)=>value!=null&&Number.isFinite(value)?value.toLocaleString('zh-CN'):missing
export function dollars(value?:number|null){
  if(value==null||!Number.isFinite(value))return missing
  if(value>0&&value<0.000001)return '< $0.000001'
  return '$'+value.toLocaleString('en-US',{minimumFractionDigits:2,maximumFractionDigits:6})
}
export function taskSummary(tasks:TaskReport[]){
  function sum(key:'tokens'|'cost'){
    if(!tasks.length||tasks.some(t=>t[key]==null||!Number.isFinite(t[key])))return undefined
    return tasks.reduce((n,t)=>n+t[key]!,0)
  }
  return {
    total:tasks.length,done:tasks.filter(t=>t.stage==='done').length,
    active:tasks.filter(activeTask).length,needs:tasks.filter(intervention).length,
    calls:tasks.reduce((n,t)=>n+t.calls,0),tokens:sum('tokens'),cost:sum('cost')
  }
}
