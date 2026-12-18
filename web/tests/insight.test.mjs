import assert from 'node:assert/strict'
import test from 'node:test'
import {inspection,checkProof,position,relationLabel} from '../src/insight.ts'

test('旧结果或空报告保留未知，不能推出没有调用或核查通过',()=>{
  for(const insight of [undefined,null,{},{checks:null,indexes:null,relations:null}]){
    const view=inspection(insight)
    assert.deepEqual(view.checks,[])
    assert.equal(view.blocked,0)
    assert.equal(view.reused,undefined)
    assert.equal(view.partial,undefined)
  }
})
test('增量以快照文件为分母，移除另计，降级不重复计文件，输入不被重排',()=>{
  const indexes=[{files:8,parsed:3,reused:5,removed:2,partial:1},{files:2,parsed:1,reused:1,removed:0,partial:1}]
  const checks=[{state:'checked'},{state:'review'},{state:'blocked'}]
  const view=inspection({indexes,checks})
  assert.equal(view.files,10)
  assert.equal(view.reused,6)
  assert.equal(view.partial,2)
  assert.equal(view.blocked,1)
  assert.equal(view.review,1)
  assert.deepEqual(view.checks.map(c=>c.state),['blocked','review','checked'])
  assert.equal(checks[0].state,'checked')
})
test('证据必须存在于当前结论，不用相同位置或同名目标补齐',()=>{
  const evidence=[{id:'local-e',sources:['s']}]
  assert.equal(checkProof({evidence},'local-e'),evidence[0])
  for(const id of ['other-e','',undefined])assert.equal(checkProof({evidence},id),undefined)
})
test('方向与关系状态区分，缺位置不补行号，未知类型绝不按已解析呈现',()=>{
  assert.equal(relationLabel('resolved'),'已解析')
  assert.equal(relationLabel('candidate'),'候选')
  assert.equal(relationLabel('unresolved'),'未解析')
  assert.equal(relationLabel('future'),'状态未知')
  assert.equal(position('pkg/f.go',7),'pkg/f.go:7')
  assert.equal(position('pkg/f.go',0),'pkg/f.go · 行号未知')
  assert.equal(position(undefined,1),'位置未知')
})
