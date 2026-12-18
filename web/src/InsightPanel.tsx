import {useState} from 'react'
import {ArrowRight,ChevronDown,FileSearch,GitFork,ScanSearch} from 'lucide-react'
import {type Result} from './model'
import {checkProof,inspection,position,relationLabel,type FindingCheck,type Relation} from './insight'
import {quantity} from './progress'

const advice={
  blocked:['阻断','请补齐依据或修正冲突，退回后重新分析。'],
  review:['待核','请对照固定提交复核条件和结果，再决定是否采纳。'],
  checked:['已检查','已完成此项检查，仍需人工判断。']
}

function Check({check,result,link}:{check:FindingCheck,result:Result,link?:(id:string)=>string|undefined}){
  const proof=checkProof(result,check.evidence)
  const href=proof&&link?.(proof.id)
  const [label,action]=advice[check.state]||['状态未知','请复核检查结果。']
  return <li className="stack slim">
    <div className="row wrap">
      <span className={'badge insight-'+check.state}>{label}</span>
      <b>{check.repo}</b><code>{check.code}</code>
    </div>
    <p>{check.detail}</p>
    <small>{action}</small>
    {href&&proof?<a href={href}>查看证据 {proof.id} · {proof.title} <ArrowRight/></a>:
      proof&&!link?<details><summary>预览证据 {proof.id} · {proof.title}</summary><p>{proof.detail}</p></details>:
      check.evidence?<small className="insight-missing">证据不可用 · {check.evidence}，请核对本结论的引用版本。</small>:
      check.state!=='checked'&&<small>此项未关联证据，请补查原文。</small>}
  </li>
}

function Relations({items}:{items:Relation[]}){
  const [filter,set]=useState('')
  const visible=items.filter(r=>!filter||r.status===filter)
  return <section className="stack slim" aria-label="调用与依赖">
    <div className="row wrap spread">
      <h4><GitFork/> 调用与依赖 · {items.length}</h4>
      {items.length>1&&<select aria-label="关系状态" value={filter} onChange={e=>set(e.target.value)}>
        <option value="">全部状态</option>
        {['resolved','candidate','unresolved'].map(k=><option key={k} value={k}>{relationLabel(k)} · {items.filter(r=>r.status===k).length}</option>)}
      </select>}
    </div>
    {!items.length?<small>未提供关系记录，不能据此排除调用。</small>:<>
      <small>箭头从来源指向目标。静态解析仅定位代码，实际执行仍须核对条件与原文。</small>
      {!visible.length&&<small>当前状态没有匹配记录。</small>}
      {visible.map((r,i)=><details className="insight-edge" key={JSON.stringify([r.repo,r.file,r.line,r.from,r.to,r.status,i])}>
        <summary>
          <span className="row wrap">
            <span className={'badge insight-'+r.status}>{relationLabel(r.status)}</span>
            <code>{r.kind==='call'?'调用':r.kind==='dependency'?'依赖':r.kind||'类型未知'}</code><b>{r.from||'未知来源'} → {r.to||'未知目标'}</b>
          </span>
        </summary>
        <small>{r.repo}</small>
        <div className="insight-locations">
          <span>来源 <code>{position(r.file,r.line)}</code></span>
          <span>{r.status==='candidate'?'候选目标':'目标'} <code>{position(r.targetFile,r.targetLine)}</code></span>
        </div>
      </details>)}
    </>}
  </section>
}

export function InsightPanel({result,link}:{result:Result,link?:(id:string)=>string|undefined}){
  const view=inspection(result.insight)
  return <details className="insight">
    <summary>
      <span className="row wrap">
        <b><ScanSearch/> 分析依据与待核</b>
        {view.blocked>0&&<span className="badge insight-blocked">阻断 {view.blocked}</span>}
        {view.review>0&&<span className="badge insight-review">待核 {view.review}</span>}
        {!!view.partial&&<span className="badge insight-review">降级 {view.partial} 个文件</span>}
        <ChevronDown aria-hidden="true"/>
      </span>
    </summary>
    <div className="stack">
      <section className="stack slim" aria-label="核对与处置">
        <h4><FileSearch/> 核对与处置</h4>
        {view.checks.length?<ul>{view.checks.map((c,i)=><Check key={i} result={result} check={c} link={link}/>)}</ul>:
          <small>未提供核对记录，风险尚未确认。</small>}
      </section>
      <section className="stack slim" aria-label="增量预处理">
        <h4>增量预处理 · {view.indexes.length} 个仓库</h4>
        {view.files!=null&&view.reused!=null&&<b>复用 {quantity(view.reused)} / {quantity(view.files)} 个文件</b>}
        {view.indexes.length===0?<small>未提供处理统计。</small>:<>
          <small>仅统计授权范围内的文件。降级文件的作用域与绑定信息可能不完整，请核对同名声明和调用位置。</small>
          {view.indexes.map((x,i)=><div key={i} className="stack slim">
            <b>{x.repo}</b>
            <code>提交 {x.commit||'未知'}</code>
            {x.comparable && x.previous && <code>比较基线 {x.previous}</code>}
            <dl className="task-numbers insight-counts">
              <div><dt>范围文件</dt><dd>{quantity(x.files)}</dd></div>
              <div><dt>新解析</dt><dd>{quantity(x.parsed)}</dd></div>
              <div><dt>复用</dt><dd>{quantity(x.reused)}</dd></div>
              <div><dt>移除</dt><dd>{x.comparable === true ? quantity(x.removed) : '无可比基线'}</dd></div>
              <div><dt>降级</dt><dd>{quantity(x.partial)}</dd></div>
              <div><dt>符号</dt><dd>{quantity(x.symbols)}</dd></div>
              <div><dt>关系</dt><dd>{quantity(x.edges)}</dd></div>
            </dl>
          </div>)}
        </>}
      </section>
      <Relations items={view.relations}/>
    </div>
  </details>
}
