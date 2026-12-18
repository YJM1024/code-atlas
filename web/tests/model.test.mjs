import assert from 'node:assert/strict'
import test from 'node:test'
import {route,parseRoute,mergeState,normalize,citations,references} from '../src/model.ts'
import {children,diff,identity,revisions,codeLocation} from '../src/entities.ts'
const key='conclusion:C1'
const result={sources:[],evidence:[],summary:'条件判断',summaryEvidence:'E5',columns:[{id:'delivery',title:'配送',evidence:['E2']}],rows:[
  {id:'80',cells:{delivery:'否'},evidence:{'*':['E1','E2'],delivery:['E3']}},
  {id:'50',cells:{delivery:'是'}}
]}
const refs={'evidence:E1':1,'evidence:E2':2,'evidence:E3':1,'evidence:E5':1}
const f={id:'a',design:{},result,versions:{[key]:2,...refs},refs:{[key]:refs},requirements:[]}
test('分享链接保留版本、路径与中文选区，损坏编码安全回退',()=>{
  const parts=['facts','场景','a','','conclusion:C1|/row:80/col:delivery','refs','evidence:E2']
  assert.deepEqual(parseRoute(route(...parts)),parts)
  assert.deepEqual(parseRoute('#/%xx'),[])
})
test('共享状态兼容空数组，增量事件续读去重，旧响应不覆盖当前数据',()=>{
  const a=JSON.parse('{"envs":null,"scenarios":null,"seq":1,"events":[{"seq":1}]}',normalize)
  const b=mergeState(a,{seq:2,events:[{seq:2}]})
  assert.deepEqual(a.envs,[])
  assert.deepEqual(a.scenarios,[])
  assert.equal(mergeState(b,a),b)
  assert.equal(mergeState(b,{seq:2,events:[{seq:2}]}).events.length,2)
})
test('金额选区合并行列与单元格，排序不改变匹配',()=>{
  assert.deepEqual(citations(result,'80','delivery'),['E1','E2','E3'])
  assert.deepEqual(citations({...result,rows:result.rows.toReversed()},'50','delivery'),['E2'])
  assert.deepEqual(children(f,key,'/field:summary'),['evidence:E5'])
})
test('实体按场景、类型、ID、版本去重，双向引用必须匹配版本',()=>{
  const changed={...f,id:'b',versions:{...f.versions,[key]:3,'evidence:E2':1}}
  const s={id:'s',facts:[f,{...f,id:'republished'},changed]}
  assert.equal(revisions({s,f,key}).length,2)
  assert.notEqual(identity({s,f,key}),identity({s:{id:'s2'},f,key}))
  assert.deepEqual(references(f,'evidence:E2',true),[key])
  assert.deepEqual(references(changed,'evidence:E2',true),[])
  assert.equal(references(changed,key).includes('evidence:E2'),false)
})
test('版本比较区分单元格改动和引用升级',()=>{
  const b=structuredClone(f)
  b.versions['evidence:E2']=b.refs[key]['evidence:E2']=3
  b.result.rows[0].cells.delivery='是'
  assert.deepEqual(diff(f,b,key).map(x=>x.field),['引用 evidence:E2','80 · 配送'])
})
test('源码定位仅对受支持的固定 GitHub 提交生成链接',()=>{
  const source={url:'https://github.com/test/test',commit:'a'.repeat(40)}
  assert.match(codeLocation(source,f,'a b.java',2,4),/a%20b.java#L2-L4$/)
  assert.equal(codeLocation({...source,url:'javascript:alert(1)'},f,'a',1,1),undefined)
})

import {design,roots,parseInputs,describeInputs,tagsOf,questions,conclusions} from '../src/model.ts'
import {lookup,title,subtitle} from '../src/entities.ts'
test('新建场景不依赖样本，配置前提可往返，重复或缺值拒绝',()=>{
  assert.equal(design({repos:[]}).question,'')
  assert.equal(design({repos:[{id:'unit/start'}]}).entry,'unit/start')
  const value=parseInputs('键=value=1\nflag=off\n')
  assert.deepEqual(parseInputs(describeInputs(value)),value)
  assert.throws(()=>parseInputs('key=1\nkey=2'))
  assert.throws(()=>parseInputs('key='))
  assert.throws(()=>parseInputs('=value'))
})
test('多根需求递归浏览，追加问题按结论匹配依据和来源',()=>{
  const next='conclusion:C-q2'
  const src={id:'q2-S1',entry:'Run',repo:'unit/core',commit:'1'.repeat(40),steps:[]}
  const evidence={id:'q2-E1',title:'返回值',sources:[src.id]}
  const r={...result,summaryEvidence:evidence.id,sources:[src],evidence:[evidence],
    columns:[{id:'ret',title:'返回',evidence:[evidence.id]}],rows:[{id:'r',cells:{ret:'x'}}]}
  const multi={...f,requirements:[{id:'A',children:['B','C']},{id:'B'},{id:'C'},{id:'D'}],
    design:{question:'主问题',group:'a/b',questions:[{question:'追加问题',group:'c/d'}]},
    versions:{...f.versions,[next]:1,'evidence:q2-E1':1,'requirement:B':1,'requirement:C':1},
    refs:{...f.refs,[next]:{'evidence:q2-E1':1},'requirement:A':{'requirement:B':1,'requirement:C':1}},
    conclusions:[...conclusions(f),{id:'C-q2',title:'追加问题',result:r}]}
  assert.deepEqual(roots(multi),['requirement:A','requirement:D'])
  assert.deepEqual(children(multi,'requirement:A',''),['requirement:B','requirement:C'])
  assert.deepEqual(children(multi,next,'/row:r/col:ret'),['evidence:q2-E1'])
  assert.deepEqual(children(multi,next,'/field:summary'),['evidence:q2-E1'])
  assert.equal(title({f:multi,key:next}),'追加问题')
  assert.equal(title({f:multi,key:'evidence:q2-E1'}),'返回值')
  assert.equal(lookup(multi,'source:q2-S1').result,r)
  assert.match(subtitle({f:multi,key:'source:q2-S1'}),/Run/)
  assert.deepEqual(tagsOf(multi.design),['a','b','c','d'])
  assert.equal(questions(multi.design).length,2)
  const changed=structuredClone(multi)
  changed.conclusions[1].result.rows[0].cells.ret='y'
  assert.deepEqual(diff(multi,changed,next).map(x=>x.field),['r · 返回'])
  assert.deepEqual(diff(multi,changed,key),[])
})
test('多平台固定提交链接及路径限制',()=>{
  const commit='a'.repeat(40)
  for(const [host,part] of [['opendev.org/org/repo','/src/commit/'],['android.googlesource.com/org/sub/repo','/+/'],['gitlab.com/org/sub/repo','/-/blob/']]){
    const src={url:'https://'+host+'.git',commit}
    assert.ok(codeLocation(src,f,'lib/data.go',2,3).startsWith('https://'+host+part+commit+'/lib/data.go#'))
    assert.equal(codeLocation(src,f,'../data.go',2,3),undefined)
    assert.equal(codeLocation({...src,commit:'main'},f,'data.go',2,3),undefined)
  }
})
