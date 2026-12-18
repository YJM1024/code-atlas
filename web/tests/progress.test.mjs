import assert from 'node:assert/strict'
import test from 'node:test'
import {canInspect,dollars,factTasks,quantity,runAction,taskSummary} from '../src/progress.ts'

const first={id:'first',repo:'demo/a',calls:4,stage:'done',tokens:0,cost:0}
const pending={id:'next',repo:'demo/b',calls:1,stage:'verifying'}
test('已发现、执行中、核验中、完成、受阻分开计数，缺失用量不能当作零',()=>{
  const tasks=[first,pending,{...pending,stage:'running'},{...pending,stage:'blocked'},{...pending,stage:'queued'},{...pending,stage:'failed'}]
  assert.deepEqual(taskSummary(tasks),{total:6,done:1,active:2,needs:2,calls:9,cost:undefined,tokens:undefined})
  assert.equal(dollars(null),'未知')
  assert.equal(quantity(undefined),'未知')
  assert.equal(quantity(0),'0')
  assert.equal(dollars(0),'$0.00')
  assert.equal(dollars(0.0000001),'< $0.000001')
  const complete=taskSummary([first,{...pending,tokens:14,cost:0.023456}])
  assert.equal(complete.cost,0.023456)
  assert.equal(complete.tokens,14)
})
test('运行快照优先，复用结论的旧任务不会重复计费',()=>{
  const fact={run:{taskReports:[first]},conclusions:[{result:{taskReports:[first]}},{reusedFrom:'old',result:{taskReports:[pending]}}]}
  assert.deepEqual(factTasks(fact),[first])
  assert.deepEqual(factTasks({...fact,run:{}}),[first])
  assert.deepEqual(factTasks({...fact,conclusions:[],design:{},result:{},run:{}}),[])
})
test('撤销任何声明仓或已发现仓权限后隐藏任务记录',()=>{
  const run={env:{repos:[{id:'demo/a'}]},taskReports:[pending]}
  assert.ok(canInspect(run,[]))
  assert.equal(canInspect(run,['demo/a']),false)
  assert.equal(canInspect(run,['demo/b']),false)
})
test('仅允许对运行中、已暂停、失败状态发出匹配的恢复动作',()=>{
  assert.deepEqual(['running','paused','failed','done','cancelled'].map(runAction),['pause','resume','retry',undefined,undefined])
})
