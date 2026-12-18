import {blocksRelease} from './insight'
import {useMemo,useState} from 'react'
import {ShieldCheck} from 'lucide-react'
import {type Fact,type Scenario,conclusions,route} from './model'
import {reviewComplete,reviewPlan} from './review'
import {Alert,Dialog,Owner,useAction,useSession} from './ui'

export function Approval({s,f}:{s:Scenario,f:Fact}){
  const act=useAction(s)
  const {busy}=useSession()
  const [open,set]=useState(false)
  const [reviewed,record]=useState<Set<string>>(()=>new Set())
  const plan=useMemo(()=>reviewPlan(f),[f])
  const blocked=blocksRelease(f)
  const ready=!blocked&&s.candidate===f.id&&!f.issues.length&&f.base===s.baseline&&reviewComplete(plan,reviewed)
  const total=plan.rows.length
  return <>
    {blocked&&<Alert>存在阻断项，请展开“分析依据与待核”并处理后重新分析。</Alert>}
    {f.base!==s.baseline&&<Alert>基线已更新，请退回工作流重新分析。</Alert>}
    {!plan.valid&&<Alert>核对清单缺失或引用无法解析。请检查结论及其证据，重新生产候选后再审批。</Alert>}
    {total>0&&<section className="stack" aria-label="模型判断核对清单">
      <div className="row spread wrap"><h3>逐项核对模型判断</h3>
        <b aria-live="polite">已核对 {reviewed.size} / {total}</b>
      </div>
      <p>请逐项阅读判断和依据，确认适用条件、异常路径和返回值。若依据不足，请退回修改。切换候选或离开页面会清空勾选。</p>
      {plan.rows.map(({item,claim,proof,valid,position},i)=><fieldset className="review-item stack slim" key={item.id+'|'+i}>
        <legend>第 {i+1} 项 · {item.claim} · {position}</legend>
        <b>{claim?.title}</b>
        <code>{item.id}</code>
        <p>{item.text}</p>
        {proof.map((e,j)=>e?<div className="repo" key={j}>
          <b>{e.id} · {e.title}</b>
          <p>{e.detail}</p>
          {e.links?.map((l,k)=><small key={k}>{l.from} → {l.to} · {l.detail}</small>)}
          <a href={route('facts',s.id,f.id,'evidence','evidence:'+e.id)} target="_blank" rel="noreferrer">在新标签页查看证据与来源</a>
        </div>:<Alert key={j}>无法打开证据 {item.evidence[j]}</Alert>)}
        <label className="inline"><input type="checkbox" disabled={busy||!valid} checked={reviewed.has(item.id)}
          onChange={event=>{
            const checked=event.currentTarget.checked
            record(previous=>{
              const next=new Set(previous)
              if(checked)next.add(item.id)
              else next.delete(item.id)
              return next
            })
          }}/>我已核对第 {i+1} 项，确认依据支持此判断</label>
      </fieldset>)}
      <small>尚待核对 {total-reviewed.size} 项</small>
    </section>}
    <button className="primary" disabled={busy||!ready} onClick={()=>set(true)}><ShieldCheck/>审批并发布</button>
    {open&&ready&&<Dialog title="确认人工审批" close={()=>set(false)}>
      <div className="stack">
        <p>将 S{f.version} 的候选发布为新正式基线。请先核对结论、引用和适用前提。</p>
        <p>{conclusions(f).length} 条结论 · {f.env.repos.length} 个仓库 · {s.comments.filter(c=>c.fact===f.id&&!c.resolved).length} 条未解决评论</p>
        {total>0&&<b>已逐项核对 {reviewed.size} 条模型判断</b>}
        <code>原基线 · {f.base||'无'}</code><code>候选 · {f.id}</code><code>摘要 · {f.digest}</code>
        <Owner label="批准并发布" submit={async key=>{
          if(!ready||busy)return
          const action={op:'approve',digest:f.digest,...(total?{reviewed:[...reviewed]}:{})}
          if(await act(action,key))set(false)
        }}/>
      </div>
    </Dialog>}
  </>
}
