import {evidenceLink} from './entities'
import {blocksRelease} from './insight'
import {Attempts,Deployment,RunProgress,TaskList} from './RunProgress'
import {dollars,factTasks} from './progress'
import {Approval} from './Approval'
import {Fields,cleanDesign} from './Fields'
import {useState} from 'react'
import {ArrowRight,ChevronRight,GitBranch,History, Play, Plus, RotateCcw} from 'lucide-react'
import {type Design,type Environment,type Fact,type Conclusion,type Scenario,type Stage, conclusions,questions,describeInputs,findFact,last,stages,time,workspace} from './model'
import {Reuse,ExportFact,Alert,Badge,Blank,Dialog,Repos,ToFacts,useAction,useSession} from './ui'
import {Policy} from './Dashboard'
import {ResultTable} from './Result'

export function Workbench({page}:{page:string[]}){
  const {data,show}=useSession()
  const s=page[1]?data.scenarios.find(s=>s.id===page[1]):data.scenarios.at(-1)
  if(!s)return <Blank title={page[1]?'找不到该场景或无权查看':'还没有工作场景'}>
    <button className="primary" onClick={()=>show('create')}><Plus/>新建场景</button>
  </Blank>
  const current=last(s)
  const node=page[2]?s.nodes.find(n=>n.id===page[2]):current
  const env=data.envs.find(e=>e.id===s.env)!
  return <div className="stack">
    <div className="heading">
      <div className="row wrap"><h1>{s.name}</h1><Badge name={'S'+s.version}/></div>
      <select aria-label="切换场景" value={s.id} onChange={e=>location.hash=workspace(data.scenarios.find(v=>v.id===e.target.value)!)}>
        {data.scenarios.map(v=><option key={v.id} value={v.id}>{v.name}</option>)}
      </select>
    </div>
    <section className="box stack">
      <div className="row wrap spread">
        <b className="row"><History/>版本历史</b>
        <small>{Object.keys(s.versions).length} 个版本 · {s.nodes.length} 个节点 · {s.published.length} 次发布 · 当前进度 {current.id}</small>
      </div>
      <div className="history" tabIndex={0} role="region" aria-label="阶段历史">
        <div>版本</div>{stages.slice(1).map((t,i)=><div key={t}>{i+1} {t}</div>)}
        {Object.entries(s.versions).map(([v,status])=><div className="history-row" key={v}>
          <span>S{v} <Badge name={status}/></span>
          {stages.slice(1).map((t,i)=>{
            const n=s.nodes.find(n=>n.stage===i+1&&n.version===+v)
            return <span key={t}>{n?<a href={workspace(s,n===current?'':n.id)} aria-current={node===n?'step':undefined} className={current===n?'current':''} title={n.reason}>{n.id}</a>:'—'}</span>
          })}
        </div>)}
      </div>
    </section>
    <div className="work">
      {node?<section className="box stack" key={s.id+node.id+data.denied.join(',')}>
        <div className="row spread wrap"><h2>{node.id} · {stages[node.stage]}</h2>
          {node!==current?<a className="button" href={workspace(s)}>回到当前 {current.id}<ChevronRight/></a>:
          s.stage>1&&s.stage<7?<Back s={s}/>:s.stage===7?<Back s={s} change/>:null}
        </div>
        <small>S{node.version} · {node.actor} · {time(node.at)} · {node.reason}</small>
        {node!==current?<Frozen s={s} n={node}/>:s.stage<=3?<Editor s={s} env={env}/>:<Production s={s} env={env}/>}
      </section>:<Alert>节点不存在或无权查看</Alert>}
      <aside className="stack">
        <section className="box stack">
          <h3 className="row"><GitBranch/>场景信息</h3>
          <p>{s.design.question}</p>
          <small>{s.design.group||'未分组'} · 修订 {s.revision}</small>
          <details><summary>当前代码环境</summary><Repos env={env}/></details>
          {s.baseline&&<>
            <ToFacts s={s} f={findFact(s,s.baseline)}/>
            <small>{s.interval?'下次检查 '+time(s.next):'定时监控未启用'}</small>
            <Policy s={s}/>
          </>}
        </section>
        <section className="box stack">
          <h3>近期事件</h3>
          {data.events.filter(e=>e.scenario===s.id).slice(-8).reverse().map(e=><div className="event" key={e.seq}><small>#{e.seq} · {time(e.at)}</small><div>{e.message}</div></div>)}
        </section>
      </aside>
    </div>
  </div>
}
function Back({s,change=false}:{s:Scenario,change?:boolean}){
  const {busy}=useSession()
  const act=useAction(s)
  const [open,set]=useState(false)
  const label=change?'发起需求变更':'退回阶段'
  return <><button onClick={()=>set(true)}><RotateCcw/>{label}</button>
    {open&&<Dialog title={label} close={()=>set(false)}>
      <form className="stack" onSubmit={async e=>{
        e.preventDefault()
        const form=new FormData(e.currentTarget)
        if(await act({op:change?'change':'rollback',stage:Number(form.get('stage')),reason:String(form.get('reason'))})){set(false);location.hash=workspace(s)}
      }}>
        {!change&&<label>目标阶段<select name="stage">{stages.slice(1,s.stage).map((v,i)=><option key={v} value={i+1}>{v}</option>)}</select></label>}
        <label>原因<textarea name="reason" required rows={3}/></label>
        <small>{change?'新增工作版本。原基线与监控继续有效。':'当前工作版本会废弃，选择事实生产会直接重新运行。'}</small>
        <button className="primary" disabled={busy}>确认{label}</button>
      </form>
    </Dialog>}
  </>
}
function Editor({s,env}:{s:Scenario,env:Environment}){
  const {busy}=useSession()
  const act=useAction(s)
  const [d,set]=useState(s.design)
  const [drafts,add]=useState<{d:Design,items:Conclusion[]}[]>([])
  const [reset,remount]=useState(0)
  const preview=s.stage===2
  return <>
    {preview&&<Deployment/>}
    {preview&&<small>预览显示主问题全部列，生成后可选择输出列。离开本阶段后，临时结果和未采纳的设计会清除。</small>}
    <form className="stack" onSubmit={async e=>{
      e.preventDefault()
      const submitter=(e.nativeEvent as SubmitEvent).submitter as HTMLButtonElement
      if(submitter?.value==='preview'){
        const result=await act({op:'preview',design:{...cleanDesign(d),columns:[]}})
        if(result?.preview)add([...drafts,{d:cleanDesign(d),items:result.previews?.length?result.previews:[{id:'C1',title:d.question,result:result.preview}]}])
      }else if(await act({op:'advance',design:cleanDesign(d)}))location.hash=workspace(s)
    }}>
      <Fields key={reset} env={env} d={d} set={set} available={drafts.at(-1)?.items[0].result.columns}/>
      <small>未接入模型时，分析范围取决于解析器对语言和调用方式的支持。请复核未解析项。</small>
      <div className="row wrap">
        {preview&&<button value="preview" disabled={busy}><Play/>{busy?'处理中…':'生成预览'}</button>}
        <button className="primary" disabled={busy}>{['','确认需求，进入试点','采纳当前设计','确认设计，创建工作流'][s.stage]}<ArrowRight/></button>
      </div>
    </form>
    {drafts.map(({d,items},i)=><fieldset className="stack" key={i}>
      <div className="row wrap spread"><h3>临时草案 {i+1} · {items.length} 条结论</h3>
        <button disabled={busy} onClick={()=>{set(d);remount(reset+1)}}>填入当前设计</button>
        <button disabled={busy} onClick={async()=>{if(await act({op:'advance',design:cleanDesign(d)}))location.hash=workspace(s)}}>采纳草案 {i+1}</button>
      </div>
      <Inputs d={d}/>{items.map(c=><div key={c.id}><b>{c.title}</b><ResultTable result={c.result}/></div>)}
    </fieldset>)}
  </>
}
function Inputs({d}:{d:Design}){
  return <div className="stack slim">
    {questions(d).map((q,i)=><div key={i}><p>{q.group} · {q.question}</p><small>{q.entry} {q.hints?.join(' / ')}</small></div>)}
    {d.inputs&&describeInputs(d.inputs)&&<code>{describeInputs(d.inputs)}</code>}
    <small>最多 {d.maxTasks} 项任务</small>
    <small>主问题输出列 · {d.columns.join(' / ')||'全部'}</small>
  </div>
}
function Frozen({s,n}:{s:Scenario,n:Stage}){
  const next=s.nodes[s.nodes.indexOf(n)+1]
  const f=findFact(s,n.fact)||s.facts.find(f=>f.node===n.id)
  return <>
    <Badge name="历史节点 · 只读"/>
    <Inputs d={n.design}/>
    {n.stage===2&&<p>试点临时内容已清除。</p>}
    {next&&<><h3>流转至 {next.id} · {next.reason}</h3>{next.version===n.version&&n.stage<=3&&<Inputs d={next.design}/>}</>}
    {n.run&&<code>{n.run}</code>}
    {n.run&&!f&&<Attempts s={s} run={n.run} design={n.design} includeLast/>}
    {f&&<Review s={s} f={f}/>}
  </>
}
function Production({s,env}:{s:Scenario,env:Environment}){
  const {busy}=useSession()
  const act=useAction(s)
  const run=s.run
  const fact=findFact(s,s.stage===7?s.baseline:s.candidate)
  if(s.stage===4)return <>
    <Deployment/>
    <Inputs d={s.design}/>
    <ol>
      <li>固定 {env.name} 的仓库提交与分析条件。</li>
      <li>从 {s.design.entry} 核实入口、调用关系和返回路径。</li>
      <li>汇总需求、结论、证据与来源，自动检查引用。</li>
    </ol>
    <Repos env={env}/>
    <button className="primary" disabled={busy} onClick={()=>void act({op:'run'})}><Play/>开始事实生产</button>
  </>
  if(s.stage===5&&run)return <RunProgress key={run.id+'|'+run.attempt} s={s} run={run}/>
  return fact?<Review s={s} f={fact} active={s.stage===6}/>:<Alert>当前事实不可访问，请核对代码环境权限。</Alert>
}
function Review({s,f,active=false}:{s:Scenario,f:Fact,active?:boolean}){
  const {show}=useSession()
  const blocked=blocksRelease(f)
  const approved=s.approvals.find(a=>a.fact===f.id)
  if(!f.digest||!f.versions)return <>
    <Alert>当前身份缺少来源权限，暂时无法查阅、导出或审批此版本。</Alert>
    <button onClick={()=>show('env')}>检查代码环境</button>
  </>
  return <>
    <div className="row wrap"><Badge name={f.issues.length?'结构检查未通过':'结构检查通过'}/><Badge name={approved?'已发布':!active?'未发布':f.issues.length||blocked?'需退回处理':'待人工审批'}/><ToFacts s={s} f={f}/><ExportFact s={s} f={f}/></div>
    {active&&<button onClick={()=>document.getElementById('human-review')?.scrollIntoView({block:'start'})}>前往人工审阅<ChevronRight/></button>}
    {f.issues.map((t,i)=><Alert key={i}>{t}</Alert>)}
    <TaskList tasks={factTasks(f)} design={f.design} budget={f.run.budgetUSD}/>
    <Attempts s={s} run={f.run.id} design={f.design}/>
    <Inputs d={f.design}/>
    {conclusions(f).map(({id,title,result,reusedFrom})=><section className="stack slim" key={id}>
    <h3>{id} · {title}</h3>
    <Reuse s={s} id={id} from={reusedFrom}/>
    <ResultTable result={result} evidenceLink={evidenceLink(s,f)}/>
    <details><summary>运行与结构检查依据</summary>
      <div className="stack slim">
        <small>{result.engine} · {result.tasks.length} 项任务 · {result.sources.length} 个来源 · 第 {f.run.attempt} 次尝试</small>
        <small>运行 {time(f.run.started)} 至 {time(f.run.finished)}</small>
        {result.metrics&&<small>分析耗时 {result.metrics.elapsed_ms} 毫秒 · 文件 {result.metrics.files} 个 · 工具调用 {result.metrics.tool_calls} 次 · Token {result.metrics.tokens??'未记录'} · 估算费用 {dollars(result.metrics.cost)}</small>}
        <code>{f.run.id}</code><code>{f.digest}</code>
        {result.tasks.map((t,i)=><div key={i}>{t}</div>)}

      </div>
    </details>
    </section>)}
    <details><summary>固定仓库版本</summary><Repos env={f.env}/></details>
    {approved&&<small>发布为 S{approved.version} · {approved.actor} · {time(approved.at)}{approved.reviewed?.length?' · 已记录人工核对 '+approved.reviewed.length+' 项':''}</small>}
    {active&&<div id="human-review" className="stack"><Approval key={f.id+'|'+f.digest} s={s} f={f}/></div>}
  </>
}
