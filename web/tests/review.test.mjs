import test from 'node:test'
import assert from 'node:assert/strict'
import {reviewPlan,reviewComplete} from '../src/review.ts'

const result={
  rows:[{id:'row-a'}],columns:[{id:'col-a',title:'判断'}],
  evidence:[{id:'ref',title:'实际分支',detail:'返回前执行校验'}],
}
const claim={id:'C-q2',title:'问题二',result:{...result,reviewRequired:true}}
const fact={
  conclusions:[{id:'C1',result:{...result,evidence:[{id:'other'}]}},claim],
  reviewItems:[
    {id:'summary-2',claim:claim.id,text:'摘要',evidence:['ref']},
    {id:'cell-2',claim:claim.id,text:'单元格',evidence:['ref']},
  ],
}
test('静态结论保持原有审批流程',()=>{
  const plan=reviewPlan({conclusions:[{id:'C1',result}]})
  assert.equal(plan.rows.length,0)
  assert.equal(reviewComplete(plan,new Set()),true)
})
test('按结论解析依据，定位摘要与单元格，默认禁用审批',()=>{
  const plan=reviewPlan(fact)
  assert.equal(plan.valid,true)
  assert.deepEqual(plan.rows.map(row=>row.position),['摘要','行 row-a · 判断'])
  assert.equal(plan.rows[1].proof[0].detail,'返回前执行校验')
  assert.equal(reviewComplete(plan,new Set()),false)
  assert.equal(reviewComplete(plan,new Set(['summary-2'])),false)
  assert.equal(reviewComplete(plan,new Set(['legacy','summary-2'])),false)
})
test('清单缺失、截断、ID 重复、证据缺失、跨结论错引均阻止审批',()=>{
  const [summary,cell]=fact.reviewItems
  for(const reviewItems of [undefined,[],[summary],[summary,summary],
    [summary,{...cell,evidence:[]}],[summary,{...cell,claim:'unknown'}],
    [summary,{...cell,evidence:['other']}]]){
    assert.equal(reviewPlan({...fact,reviewItems}).valid,false)
  }
})
