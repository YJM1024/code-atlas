import {conclusions,type Fact,type Result} from './model.ts'

export type Snapshot = {
  repo:string,commit:string,files:number,parsed:number,reused:number,
  removed:number,comparable?:boolean,previous?:string,partial:number,symbols:number,edges:number
}
export type Relation = {
  repo:string,file:string,line:number,targetFile?:string,targetLine?:number,
  from:string,to:string,kind:string,status:'resolved'|'candidate'|'unresolved'
}
export type FindingCheck = {
  repo:string,state:'blocked'|'review'|'checked',code:string,detail:string,evidence?:string
}
export type Insight = {indexes?:Snapshot[],relations?:Relation[],checks?:FindingCheck[]}

const priority={blocked:0,review:1,checked:2}
export function inspection(info?:Insight){
  const indexes=info?.indexes||[]
  const checks=(info?.checks||[]).toSorted((a,b)=>priority[a.state]-priority[b.state])
  function sum(key:'files'|'reused'|'partial'){
    return indexes.length&&indexes.every(i=>Number.isFinite(i[key]))
      ?indexes.reduce((n,i)=>n+i[key],0):undefined
  }
  return {indexes,relations:info?.relations||[],checks,files:sum('files'),reused:sum('reused'),partial:sum('partial'),
    blocked:checks.filter(c=>c.state==='blocked').length,review:checks.filter(c=>c.state==='review').length}
}

export const blocksRelease=(fact:Fact)=>conclusions(fact).some(c=>c.result.insight?.checks?.some(check=>check.state==='blocked'))
export const checkProof=(result:Result,id?:string)=>id?result.evidence?.find(e=>e.id===id):undefined
export function relationLabel(status:string){
  switch(status){
    case 'resolved':return '已解析'
    case 'candidate':return '候选'
    case 'unresolved':return '未解析'
    default:return '状态未知'
  }
}
export function position(file?:string,line?:number){
  if(!file)return '位置未知'
  return line&&line>0?file+':'+line:file+' · 行号未知'
}
