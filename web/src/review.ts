import {conclusions,type Fact} from './model.ts'

// The service owns the list. A missing or unresolved reference must never
// turn an item that needs human review into a static approval.
export function reviewPlan(f:Fact){
  const claims=conclusions(f)
  const byId=new Map(claims.map(c=>[c.id,c]))
  const seen=new Set<string>()
  const counts=new Map<string,number>()
  const rows=(f.reviewItems||[]).map(item=>{
    const claim=byId.get(item.claim)
    const index=counts.get(item.claim)||0
    counts.set(item.claim,index+1)
    const columns=claim?.result.columns||[]
    const row=claim?.result.rows[Math.floor((index-1)/columns.length)]
    const position=index===0?'摘要':row?'行 '+row.id+' · '+columns[(index-1)%columns.length].title:'单元格'
    const proof=(item.evidence||[]).map(id=>claim?.result.evidence.find(e=>e.id===id))
    const valid=!!item.id&&!seen.has(item.id)&&!!item.text?.trim()&&proof.length>0&&proof.every(Boolean)
    seen.add(item.id)
    return {item,claim,proof,valid,position}
  })
  const valid=rows.every(r=>r.valid)&&claims.every(c=>
    !c.result.reviewRequired||counts.get(c.id)===1+c.result.rows.length*c.result.columns.length)
  return {rows,valid}
}

export function reviewComplete(plan:ReturnType<typeof reviewPlan>,reviewed:ReadonlySet<string>){
  return plan.valid&&plan.rows.length===reviewed.size&&plan.rows.every(r=>reviewed.has(r.item.id))
}
