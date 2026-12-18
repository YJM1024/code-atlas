import {canInspect,taskSummary} from './progress'
import {useState} from 'react'
import {Activity, BellRing, ChevronDown, ChevronRight, CircleCheck, FolderGit2, Hourglass, Layers3, ListChecks, Plus, Radio, RotateCw, Trash2, ArrowRight, GitBranch} from 'lucide-react'
import {type Scenario,type Environment,type Design,type Repo,design,findFact,last,pending,status,stages,time,uniq,workspace,questions,tagsOf} from './model'
import {Badge,Blank,Dialog,Owner,SearchBox,Stats,ToFacts,useAction,useSession,Repos} from './ui'
import {Fields,cleanDesign} from './Fields'

export function Overview(){
  const {data,show}=useSession()
  const [query,search]=useState('')
  const [state,filter]=useState('')
  const [owner,setOwner]=useState('')
  const [tag,setTag]=useState('')
  const [todo,toggle]=useState(false)
  const scenarios=data.scenarios.toReversed()
  const owners=uniq(scenarios.flatMap(s=>s.nodes.map(n=>n.actor)))
  const tags=uniq(scenarios.flatMap(s=>s.nodes.flatMap(n=>[s.env,...tagsOf(n.design)])).filter(Boolean))
  const list=scenarios.map(s=>({s,items:Object.entries(s.versions).reverse().flatMap(([v,st])=>{
    const n=s.nodes.findLast(n=>n.version===+v)
    return n&&(!state||st===state)&&(!owner||n.actor===owner)&&(!tag||[s.env,...tagsOf(n.design)].includes(tag))&&
      (!todo||(+v===s.version&&pending(s)))&&[s.name,s.id,s.env,...questions(n.design).map(q=>q.question)].join(' ').toLowerCase().includes(query.trim().toLowerCase())?[{n,st}]:[]
  })})).filter(x=>x.items.length)
  const create=<button className="primary" onClick={()=>show(data.envs.length?'create':'env')}><Plus/>{data.envs.length?'新建场景':'添加代码环境'}</button>
  if(!scenarios.length)return <div className="stack">
    <div className="heading"><h1>场景总览</h1>{create}</div>
    <section className="hero box">
      <div className="stack">
        <b className="accent"><GitBranch/>首个分析场景</b>
        <h1>从业务问题，追到代码依据</h1>
        <p>先添加仓库与版本，再按场景提出问题。核对结论所引用的代码后，由负责人审批发布。</p>
        <div className="row"><button className="primary" onClick={()=>show(data.envs.length?'create':'env')}>{data.envs.length?'开始分析':'配置首个环境'}<ArrowRight/></button>
        {data.envs.length>0&&<button onClick={()=>show('env')}>管理环境</button>}</div>
      </div>
      <div className="illustration" role="img" aria-label="需求指向结论，结论引用证据，证据引用来源">
        <b>需求</b><ArrowRight/><b>结论</b><ArrowRight/><b>证据</b><ArrowRight/><b>来源</b>
      </div>
    </section>
    <h2>{data.envs.length?'可用代码环境':'支持的代码托管平台'}</h2>
    {!data.envs.length&&<section className="box row wrap spread">{['GitHub','GitLab.com','OpenDev','Android Gitiles'].map(v=><b className="row" key={v}><FolderGit2/>{v}</b>)}</section>}
    {data.envs.map(e=><section className="box row wrap spread" key={e.id}>
      <div className="row"><FolderGit2/><b>{e.name}</b><small>r{e.revision}</small></div>
      <div className="row wrap">{e.repos.map(r=><code key={r.id}>{r.id}</code>)}</div>
      <button onClick={()=>show('env')}>查看仓库<ChevronRight/></button>
    </section>)}
  </div>
  return <div className="stack">
    <div className="heading"><h1>场景总览</h1>{create}</div>
    <Stats items={[
      ['全部场景',scenarios.length,<Layers3/>],
      ['执行中版本',scenarios.flatMap(s=>Object.values(s.versions)).filter(v=>v==='active').length,<Activity/>],
      ['待审阅候选',scenarios.filter(s=>s.candidate).length,<ListChecks/>],
      ['监控中场景',scenarios.filter(s=>s.interval).length,<Radio/>],
    ]}/>
    <div className="row wrap filters"><SearchBox value={query} onChange={search} placeholder="搜索场景或问题"/>
      <select value={state} aria-label="版本状态" onChange={e=>filter(e.target.value)}><option value="">全部状态</option>{['active','published','abandoned'].map(k=><option value={k} key={k}>{status[k]}</option>)}</select>
      <select value={owner} aria-label="负责人" onChange={e=>setOwner(e.target.value)}><option value="">全部负责人</option>{owners.map(k=><option key={k}>{k}</option>)}</select>
      <select value={tag} aria-label="标签" onChange={e=>setTag(e.target.value)}><option value="">全部标签</option>{tags.map(k=><option key={k}>{k}</option>)}</select>
      <label className="inline"><input type="checkbox" checked={todo} onChange={e=>toggle(e.target.checked)}/>仅待办</label>
    </div>
    {list.map(({s,items})=><details className="scenario box" key={s.id} open>
      <summary><div className="row wrap spread"><div className="row"><ChevronDown/><FolderGit2/><b>{s.name}</b><small>{Object.keys(s.versions).length} 版</small></div>
        <div className="row wrap"><small>{s.env}</small><small>{s.baseline?'正式基线 S'+s.approvals.at(-1)?.version:'未发布'}</small><small>{s.interval?'监控已启用':'监控未启用'}</small>{pending(s)&&<Badge name={pending(s)}/>}</div></div>
      </summary>
      <div className="version head"><span>版本</span><span>执行状态</span><span>阶段进度</span><span>负责人</span><span>最近更新</span><span>下一步</span></div>
      {items.map(({n,st})=>{
        const current=n.id===last(s).id
        return <a key={n.id} className="version" href={workspace(s,current?'':n.id)}>
          <b>S{n.version}</b><span><Badge name={st}/></span>
          <div>{stages[n.stage]}<div className="progress">{stages.slice(1).map((t,i)=><i key={t} className={i<n.stage?'on':''}/>)}</div></div>
          <span>{n.actor}</span><small>{time(n.at)}</small><b className="accent">{current?pending(s)||'查看进度':'回看节点'}<ChevronRight/></b>
        </a>
      })}
    </details>)}
    {!list.length&&<Blank title="未找到匹配版本"><button onClick={()=>{search('');filter('');setOwner('');setTag('');toggle(false)}}>清除筛选</button></Blank>}
  </div>
}

export function Create({close}:{close:()=>void}){
  const {act,data,busy}=useSession()
  const [env,choose]=useState(data.envs.at(-1)!)
  const [name,setName]=useState('')
  const [d,set]=useState<Design>(design(env))
  return <Dialog title="新建场景" close={close}>
    <form className="stack" onSubmit={async e=>{
      e.preventDefault()
      const result=await act({op:'create',name,envId:env.id,design:cleanDesign(d)})
      const s=result?.state.scenarios.find(s=>s.id===result.id)
      if(s){close();location.hash=workspace(s)}
    }}>
      <label>场景名称<input required value={name} onChange={e=>setName(e.target.value)}/></label>
      <label>代码环境<select value={env.id} onChange={e=>{
        const next=data.envs.find(v=>v.id===e.target.value)!
        choose(next);set(design(next));setName('')
      }}>{data.envs.map(v=><option key={v.id} value={v.id}>{v.name} · r{v.revision}</option>)}</select></label>
      <Fields key={env.id} env={env} d={d} set={set}/>
      <button className="primary" disabled={busy}>创建并进入工作台<ArrowRight/></button>
    </form>
  </Dialog>
}

const repo=():Repo=>({id:'',url:'',ref:'main'})
const newEnv=():Environment=>({id:'',name:'',revision:0,catalog:false,repos:[repo()]})
export function Environments({close}:{close:()=>void}){
  const {data,act,busy}=useSession()
  const [env,set]=useState<Environment>(data.envs[0]||newEnv())
  const [target,manage]=useState('')
  const denied=data.denied.includes(target)
  const update=(i:number,fields:Partial<Repo>)=>set({...env,repos:env.repos.map((r,j)=>j===i?{...r,...fields}:r)})
  return <Dialog title="代码环境" close={close}>
    {target?<div className="stack">
      <p>{denied?'恢复':'撤销'}对 <b>{target}</b> 的读取权限。所有引用该仓库的场景都会受影响。</p>
      <Owner label={denied?'确认恢复权限':'确认撤销权限'} submit={async key=>{if(await act({op:denied?'allow':'deny',target},key))manage('')}}/>
      <button onClick={()=>manage('')}>返回环境</button>
    </div>:<div className="stack">
      <div className="row wrap">
        {data.envs.map(e=><button key={e.id} className={e.id===env.id?'active':''} onClick={()=>set(e)}>{e.name} · r{e.revision}</button>)}
        <button onClick={()=>set(newEnv())}><Plus/>新环境</button>
      </div>
      <form className="stack" onSubmit={async e=>{e.preventDefault();if(await act({op:'environment',env}))close()}}>
        <div className="grid">
          <label>环境 ID<input required disabled={!!env.revision} value={env.id} onChange={e=>set({...env,id:e.target.value})}/></label>
          <label>名称<input required value={env.name} onChange={e=>set({...env,name:e.target.value})}/></label>
        </div>
        <label className="inline"><input type="checkbox" checked={env.catalog} onChange={e=>set({...env,catalog:e.target.checked})}/>使用服务目录辅助定位</label>
        <small>支持 GitHub、GitLab.com、OpenDev 和 Android Gitiles。请填写公开仓库根地址，不含账号或凭据。仓库 ID 使用两段英文、数字标识，以 / 分隔。</small>
        {env.repos.map((r,i)=><fieldset key={i} className="stack slim">
          <div className="row spread"><b>仓库 {i+1}</b><div className="row">
            {data.envs.some(e=>e.repos.some(x=>x.id===r.id))&&<button type="button" onClick={()=>manage(r.id)}>{data.denied.includes(r.id)?'恢复权限':'撤销权限'}</button>}
            <button type="button" className="icon" aria-label="移除仓库" disabled={env.repos.length===1} onClick={()=>set({...env,repos:env.repos.filter((_,j)=>i!==j)})}><Trash2/></button>
          </div></div>
          <label>仓库 ID<input required placeholder="连接名/仓库名" pattern="[A-Za-z0-9][A-Za-z0-9._\-]*/[A-Za-z0-9][A-Za-z0-9._\-]*" title="使用字母或数字开头，每段可包含 . _ -" value={r.id} onChange={e=>update(i,{id:e.target.value})}/></label>
          <label>仓库 HTTPS 地址<input required type="url" value={r.url} onChange={e=>update(i,{url:e.target.value})}/></label>
          <label>提交或分支<input required value={r.ref} onChange={e=>update(i,{ref:e.target.value})}/></label>
        </fieldset>)}
        <div className="row spread"><button type="button" disabled={env.repos.length>=32} onClick={()=>set({...env,repos:[...env.repos,repo()]})}><Plus/>添加仓库</button><button disabled={busy} className="primary">保存环境</button></div>
      </form>
    </div>}
  </Dialog>
}

export function Policy({s}:{s:Scenario}){
  const run=useAction(s)
  const {busy}=useSession()
  const [edit,set]=useState(false)
  return <div className="row wrap">
    <button disabled={busy} onClick={()=>void run({op:'check'})}><RotateCw/>立即检查</button>
    <button onClick={()=>set(true)}>监控设置</button>
    {edit&&<Dialog title="监控设置" close={()=>set(false)}>
      <form className="stack" onSubmit={async e=>{
        e.preventDefault()
        if(await run({op:'monitor',interval:Number(new FormData(e.currentTarget).get('seconds'))}))set(false)
      }}>
        <label>检查间隔（秒）<input required type="number" min="0" max="31536000" name="seconds" defaultValue={s.interval}/></label>
        <small>填 0 停用。每天检查一次可填 86400。服务运行时生效。</small>
        <button className="primary" disabled={busy}>保存监控策略</button>
      </form>
    </Dialog>}
  </div>
}
export function Monitor(){
  const {data,act,busy,show}=useSession()
  const [filter,set]=useState(0)
  const published=data.scenarios.filter(s=>s.baseline)
  const checks=data.checks.toReversed()
  const groups=[[],['checking'],['analyzing'],['review','published'],['failed','paused','pending']]
  const list=checks.filter(c=>!filter||groups[filter].includes(c.status))
  return <div className="stack">
    <div className="heading"><h1>监控中心</h1><button onClick={()=>show('env')}>管理权限</button></div>
    <Stats items={[
      ['启用策略',published.filter(s=>s.interval).length,<Radio/>],
      ['正在检查',checks.filter(c=>c.status==='checking').length,<Hourglass/>],
      ['正在分析',checks.filter(c=>c.status==='analyzing').length,<Activity/>],
      ['待审阅',checks.filter(c=>c.status==='review').length,<BellRing/>],
    ]}/>
    {published.map(s=><section className="box row wrap spread" key={s.id}>
      <div className="stack slim"><a className="accent" href={workspace(s)}>{s.name}<ChevronRight/></a>
        <small>正式基线 S{s.approvals.at(-1)?.version} · {s.interval?'每 '+s.interval+' 秒 · 下次 '+time(s.next):'监控未启用'}</small>
        <small>上次发布 {time(s.approvals.at(-1)?.at)} · 上次分析成功 {time(s.facts.at(-1)?.run.finished)}</small>
        <small>最近发起 {time(checks.find(c=>c.scenario===s.id)?.at)} · 上次完成检查的发起时间 {time(checks.find(c=>c.scenario===s.id&&['pending','analyzing','paused','unchanged','published','review'].includes(c.status))?.at)}</small>
      </div>
      <Policy s={s}/>
    </section>)}
    <div className="row wrap tabs">{['检查历史','正在检查','正在分析','有新产出','需人工处理'].map((v,i)=><button key={v} className={filter===i?'active':''} onClick={()=>set(i)}>{v}</button>)}</div>
    {!list.length&&<Blank title={published.length?'暂无匹配的检查记录':'尚无已发布的场景'}><p>{published.length?'可立即检查正式基线，或设置定时策略。':'场景获批发布后，可在这里跟踪仓库变化。'}</p></Blank>}
    {list.map(c=>{
      const s=data.scenarios.find(s=>s.id===c.scenario)!
      const f=findFact(s,c.base)
      const run=s.run
      const progress=run&&run.check===c.id&&run.taskReports?.length&&canInspect(run,data.denied)?taskSummary(run.taskReports):null
      return <section className="box stack" key={c.id}>
        <div className="row spread wrap"><div className="row wrap"><CircleCheck/><b>{s.name}</b><Badge name={c.status}/><small>{time(c.at)}</small></div>
          <div className="row wrap"><ToFacts s={s} f={f}/><ToFacts s={s} f={findFact(s,c.fact)}/></div></div>
        <p>{c.message}</p>
        {progress&&<a href={workspace(s)}>分析任务完成 {progress.done} / {progress.total} · 需介入 {progress.needs} · 查看仓库轨迹<ChevronRight/></a>}
        {c.changes.map(t=><code key={t}>{t}</code>)}
        <details><summary>检查范围与运行</summary><code>{c.id} {c.run}</code><Repos env={c.env}/></details>
        <div className="row wrap"><a className="button" href={workspace(s)}>查看工作台<ChevronRight/></a>
          {c.status==='paused'&&s.baseline===c.base&&s.stage===5&&s.run?.status==='paused'&&c.run===s.run.id&&
            <button disabled={busy} onClick={()=>void act({op:'resume',scenario:s.id,revision:s.revision,check:c.id})}>继续分析</button>}
          {['failed','pending'].includes(c.status)&&s.baseline===c.base&&<button disabled={busy} onClick={()=>void act({op:c.run&&c.run===s.run?.id&&s.stage===5?'retry':'recheck',scenario:s.id,revision:s.revision,check:c.id})}>重试</button>}
        </div>
      </section>
    })}
  </div>
}
