import {useState} from 'react'
import {Activity,ChevronRight,Clock3,FolderGit2,RotateCw,Square} from 'lucide-react'
import {type Design,type Run,type Scenario,type TaskReport,time} from './model'
import {activeTask,canInspect,dollars,intervention,modeName,quantity,runAction,taskSummary} from './progress'
import {Alert,Badge,Dialog,Repos,useAction,useSession} from './ui'

export function Deployment(){
  const {data}=useSession()
  const mode=data.analysisMode
  return mode?<div className="stack slim">
    <div className="row wrap"><Activity/><b>当前服务 · {modeName[mode]}</b></div>
    {mode!=='static'&&<small>执行可能产生模型费用。仅在已获授权时启动，模型判断须由人工核对。</small>}
  </div>:null
}

function Task({task:t,design}:{task:TaskReport,design:Design}){
  const question=t.questionId==='q1'?design:design.questions?.find(q=>q.id===t.questionId)
  return <details className="task">
    <summary>
      <span className="row wrap"><FolderGit2/><b>{t.repo}</b><Badge name={t.stage}/><small>{t.questionId} · {t.direction}</small></span>
      <span className="task-action">{t.operation||t.entry||'等待操作记录'}</span>
      <small>工具 {quantity(t.calls)} / {quantity(t.maxCalls)} 次 · {quantity(t.elapsedMs)} ms · 估算 {dollars(t.cost)}</small>
      {(t.code||t.message)&&<span className={intervention(t)?'task-error':''}>{t.code} {t.message}</span>}
    </summary>
    <div className="stack slim">
      {question&&<p>{question.question}</p>}
      <small>任务 {t.id} · 入口 {t.entry||'未指定'}</small>
      <code>提交 {t.commit||'尚未固定'}</code>
      <dl className="task-numbers">
        <div><dt>工具调用 / 上限</dt><dd>{quantity(t.calls)} / {quantity(t.maxCalls)}</dd></div>
        <div><dt>读取字节</dt><dd>{quantity(t.bytes)}</dd></div>
        <div><dt>模型轮次</dt><dd>{quantity(t.turns)}</dd></div>
        <div><dt>Token</dt><dd>{quantity(t.tokens)}</dd></div>
        <div><dt>估算费用</dt><dd>{dollars(t.cost)}</dd></div>
        <div><dt>单仓预算上限</dt><dd>{dollars(t.budgetUSD)}</dd></div>
      </dl>
      <b>工具轨迹</b>
      {t.operations?.length?<ol className="tool-list">{t.operations.map((op,i)=><li key={i}><code>{i+1} · {op}</code></li>)}</ol>:<small>尚无工具操作记录</small>}
    </div>
  </details>
}

export function TaskList({tasks,design,budget}:{tasks:TaskReport[],design:Design,budget?:number}){
  const [filter,select]=useState('all')
  const summary=taskSummary(tasks)
  if(!tasks.length)return null
  const matches=filter==='needs'?tasks.filter(intervention):filter==='active'?tasks.filter(activeTask):tasks
  return <section aria-label="仓库任务" className="stack slim task-list">
    <div className="row wrap spread"><h3>仓库任务</h3>
      <small role="status">已完成 {summary.done} / 已发现 {summary.total} · 涉及 {new Set(tasks.map(t=>t.repo)).size} 个仓库</small>
    </div>
    <progress aria-label="已完成的仓库任务" value={summary.done} max={summary.total}/>
    <div className="row wrap spread">
      <span>工具调用 {quantity(summary.calls)} 次</span>
      <span>Token {quantity(summary.tokens)}</span>
      <span>估算费用 {dollars(summary.cost)}</span>
      {budget!=null&&<span>运行预算上限 {dollars(budget)}</span>}
    </div>
    <small>仅统计本次尝试已发现的任务，后续可能新增。费用按固定美元费率估算，任一任务缺少用量时对应合计显示未知。</small>
    <div className="row wrap tabs">
      {[['all','全部',tasks.length],['active','执行中',summary.active],['needs','需介入',summary.needs]].map(([key,label,n])=>
        <button key={key} className={key===filter?'active':''} aria-pressed={filter===key} onClick={()=>select(String(key))}>{label} {n}</button>)}
    </div>
    {matches.map(t=><Task key={t.id} task={t} design={design}/>)}
    {!matches.length&&<small>当前没有匹配的任务。可切换到全部查看最新状态。</small>}
  </section>
}

export function Attempts({s,run,design,includeLast=false}:{s:Scenario,run:string,design:Design,includeLast?:boolean}){
  const {data}=useSession()
  const history=s.attempts?.filter(a=>a.id===run).toReversed()||[]
  if(!history.length)return null
  return <details><summary><Clock3/>{includeLast?'执行记录':'此前尝试'} · {history.length}</summary>
    {history.map(a=><div className="repo" key={a.attempt}>
      <div className="row wrap"><Badge name={a.status}/>第 {a.attempt} 次尝试 · {time(a.started)}</div>
      {canInspect(a,data.denied)?<><p>{a.message}</p><TaskList tasks={a.taskReports||[]} design={design} budget={a.budgetUSD}/></>:<Alert>仓库读取权限已变化，无法查看这次尝试。</Alert>}
    </div>)}
  </details>
}

export function RunProgress({s,run}:{s:Scenario,run:Run}){
  const {data,busy,show}=useSession()
  const act=useAction(s)
  const [confirm,ask]=useState(false)
  const action=runAction(run.status)
  const readable=canInspect(run,data.denied)
  const tasks=run.taskReports||[]
  return <>
    <div className="row wrap spread">
      <div className="row wrap"><Badge name={run.status}/><b>第 {run.attempt} 次尝试</b><small>{time(run.started)}</small></div>
      {action==='pause'?<button disabled={busy} onClick={()=>ask(true)}><Square/>取消本次执行</button>:
        action&&<button disabled={busy||!readable} onClick={()=>void act({op:action})}><RotateCw/>{action==='retry'?'重试运行':'继续执行'}</button>}
    </div>
    {confirm&&action==='pause'&&<Dialog title="取消本次执行" close={()=>ask(false)}>
      <div className="stack">
        <p>将停止整个场景当前的计算，保留已固定的输入。继续时会重新执行，已产生的模型用量可能计费。</p>
        <button className="primary" disabled={busy} onClick={()=>void act({op:'pause'})}>确认取消本次执行</button>
      </div>
    </Dialog>}
    {readable?<p role="status">{run.message}</p>:<Alert>仓库权限已变化，请恢复读取权限后继续。</Alert>}
    {(!readable||run.status==='failed'||tasks.some(intervention))&&<div className="row wrap">
      <button disabled={busy} onClick={()=>show('env')}>检查环境与权限<ChevronRight/></button>
      <small>请核对仓库与配置。要修改问题或输入，请退回前序阶段。</small>
    </div>}
    {readable&&tasks.length===0&&data.analysisMode==='sdk'&&run.status==='running'&&
      <small role="status">正在等待仓库任务报告 · 预计从 {s.design.entry} 开始，最多 {s.design.maxTasks} 项任务</small>}
    {readable&&<TaskList tasks={tasks} design={s.design} budget={run.budgetUSD}/>}
    <details><summary>本次运行与固定输入</summary>
      <div className="stack slim"><code>{run.id}</code>
        {run.check&&<small>监控检查 {run.check}</small>}
        <small>场景任务上限 {s.design.maxTasks} · 本次环境共 {run.env.repos.length} 个仓库</small>
        <Repos env={run.env}/>
      </div>
    </details>
    <Attempts s={s} run={run.id} design={s.design}/>
  </>
}
