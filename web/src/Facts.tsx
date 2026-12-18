import {useLayoutEffect,useRef,useState,type ReactNode} from 'react'
import {ArrowLeft,ArrowRight,ChevronRight,FileCode2,GitFork,Link2,MessageSquare,SlidersHorizontal} from 'lucide-react'
import {roots,questions,tagsOf,describeInputs,type Fact,type Source,findFact,library,references,route,scope,time,uniq,version,workspace} from './model'
import {evidenceLink,lookup,children,codeLocation,diff,identity,kinds,revisions,subtitle,title,type Item} from './entities'
import {Reuse,ExportFact,Alert,Badge,Blank,SearchBox,useAction,useSession} from './ui'
import {ResultTable} from './Result'

const home=route('facts')
const entityRoute=({s,f,key}:Item)=>route('facts',s.id,f.id,key.split(':')[0],key)

export function Facts({page}:{page:string[]}){
  const {data,show}=useSession()
  const [copied,set]=useState('')
  const [,sid,fid,root,...trail]=page
  const s=data.scenarios.find(s=>s.id===sid)
  const f=s&&findFact(s,fid)
  const type=Object.hasOwn(kinds,root)?root:''
  const scopes=data.scenarios.flatMap(s=>s.facts.toReversed().map(f=>({s,f})))
  const panels:{id:string,name:string,href:string,node:ReactNode,detail?:boolean}[]=[]
  if(type){
    const items=scopes.flatMap(({s,f})=>Object.keys(f.versions||{}).filter(k=>k.startsWith(type+':')).map(key=>({s,f,key})))
    panels.push({id:'all'+type,name:kinds[type]+'列表',href:route('facts','','',type),node:<Catalog items={items} selected={trail[0]?.split('|')[0]} current={fid}/>})
  }else{
    panels.push({id:'scene',name:'场景列表',href:home,node:<Catalog items={scopes.map(c=>({...c,key:''}))} current={fid} scenes/>})
    if(f&&s&&f.versions){
      panels.push({id:f.id,name:'需求列表',href:library(s,f),node:<List items={roots(f).map(key=>({s,f,key}))} selected={trail[0]?.split('|')[0]} link={item=>route('facts',s.id,f.id,'',item.key)}/>})
    }
  }
  if(sid&&(!s||!f||!f.versions)){
    panels.push({id:'denied',name:'无法打开',href:home,node:<><Alert>该版本不存在或访问权限已变化。</Alert><button onClick={()=>show('env')}>检查代码环境</button></>})
  }else if(s&&f){
    let valid=type?Object.keys(f.versions).filter(k=>k.startsWith(type+':')):roots(f)
    for(let i=0;i<trail.length;i+=2){
      const [key,address='']=trail[i].split('|')
      if(!valid.includes(key))break
      const item={s,f,key}
      const base=['facts',sid,fid,type,...trail.slice(0,i)]
      const href=route(...base,trail[i])
      const detail=(target:string,openList=false)=>route(...base,key+(target?'|'+target:''),...(openList?['refs']:[]))
      const id=key.split(':')[1]
      const name=id.startsWith('G-')?title(item):id.length>16?id.slice(0,9)+'…'+id.slice(-4):id
      panels.push({id:route(...base,key),name,href,detail:true,node:<Detail item={item} address={address} detail={detail}/>})
      if(!trail[i+1])break
      valid=children(f,key,address)
      const prefix=base.concat(trail[i],'refs')
      const next=valid[0]?.split(':')[0]
      panels.push({id:route(...prefix),name:(kinds[next]||'引用')+'列表',href:route(...prefix),node:
        <List items={valid.map(key=>({s,f,key}))} selected={trail[i+2]?.split('|')[0]} link={({key})=>route(...prefix,key)}/>})
    }
  }
  const scroll=useRef<HTMLDivElement>(null)
  const path=page.join('|')
  const crumbs=useRef<HTMLDivElement>(null)
  useLayoutEffect(()=>{
    const el=scroll.current!
    el.scrollLeft=el.scrollWidth
    if(crumbs.current)crumbs.current.scrollLeft=crumbs.current.scrollWidth
    el.lastElementChild?.querySelector('h2')?.focus({preventScroll:true})
  },[path])
  return <div className="facts stack">
    <div className="heading">
      <h1>代码事实库</h1>
      <div className="row wrap">{s&&f&&f.versions&&<ExportFact s={s} f={f}/>}
      <button onClick={async()=>{
        try{await navigator.clipboard.writeText(location.href);set(location.hash)}catch{set('error')}
      }}><Link2/>{copied===location.hash?'已复制':copied==='error'?'请复制地址栏':'复制链接'}</button></div>
    </div>
    <nav className="row wrap tabs" aria-label="实体类型">
      <a className={!type?'active':''} href={home}>按场景</a>
      {Object.entries(kinds).map(([t,name])=><a className={type===t?'active':''} key={t} href={route('facts','','',t)}>{name}</a>)}
    </nav>
    <div className="crumbs row" ref={crumbs}>
      {panels.length>1&&<a href={panels.at(-2)?.href} aria-label="返回上一栏"><ArrowLeft/></a>}
      {panels.map((p,i)=><a key={i} href={p.href} aria-current={i===panels.length-1?'page':undefined}>{p.name}<ChevronRight/></a>)}
    </div>
    <div className="cascade" ref={scroll}>
      {panels.map(p=><section className={'pane '+(p.detail?'detail':'')} key={p.id}>
        <h2 tabIndex={-1}>{p.name}{p.detail?' · 详情':''}</h2>
        <div className="pane-body stack">{p.node}</div>
      </section>)}
    </div>
  </div>
}

function Catalog({items,scenes=false,current,selected}:{items:Item[],scenes?:boolean,current?:string,selected?:string}){
  const [filter,set]=useState(current?'':'正式')
  const [tag,choose]=useState('')
  const [sid,scenario]=useState('')
  const [date,after]=useState('')
  const [unresolved,toggle]=useState(false)
  const [revision,rev]=useState('')
  const tags=(x:Item)=>[x.f.env.id,...tagsOf(x.f.design)].filter(Boolean)
  const names=new Map(items.map(({s})=>[s.id,s.name]))
  const filtered=items.filter(item=>{
    const {s,f,key}=item
    const release=s.approvals.find(a=>a.fact===f.id)
    return (!filter||scope(s,f)===filter)&&(!tag||tags(item).includes(tag))&&(!sid||s.id===sid)&&
      (!revision||Number(revision)===(scenes?version(s,f):f.versions[key]))&&
      (!date||(release&&Date.parse(release.at)>=Date.parse(date+'T00:00:00')))&&
      (!unresolved||s.comments.some(c=>!c.resolved&&c.fact===f.id&&(!key||c.target.split('/')[0]===key)))
  })
  const unique=new Set(filtered.map(item=>scenes?item.s.id:identity(item)))
  return <>
    <div className="row wrap tabs">{['正式','候选','历史',''].map(v=><button key={v} onClick={()=>set(v)} className={filter===v?'active':''}>{v||'全部'}</button>)}</div>
    <details><summary><SlidersHorizontal/>筛选版本与讨论</summary>
      <div className="stack slim">
        <select aria-label="场景" value={sid} onChange={e=>scenario(e.target.value)}><option value="">全部场景</option>{[...names].map(([id,name])=><option key={id} value={id}>{name}</option>)}</select>
        <select aria-label="标签" value={tag} onChange={e=>choose(e.target.value)}><option value="">全部标签</option>{uniq(items.flatMap(tags)).map(t=><option key={t}>{t}</option>)}</select>
        <label>{scenes?'场景版本':'实体版本'}<input value={revision} type="number" min="1" onChange={e=>rev(e.target.value)}/></label>
        <label>发布起始日<input value={date} type="date" onChange={e=>after(e.target.value)}/></label>
        <label className="inline"><input checked={unresolved} type="checkbox" onChange={e=>toggle(e.target.checked)}/>有未解决评论</label>
      </div>
    </details>
    <small>{unique.size} {scenes?'个场景':'个唯一实体版本'} · {filtered.length} 条记录</small>
    <List items={filtered} scenes={scenes} selected={selected} current={current} link={item=>scenes?library(item.s,item.f):entityRoute(item)}/>
  </>
}
function List({items,scenes,selected,link,current}:{items:Item[],selected?:string,link:(x:Item)=>string,scenes?:boolean,current?:string}){
  const [q,set]=useState('')
  const matches=items.filter(x=>[x.key,x.s.name,...questions(x.f.design).map(q=>q.question),...(scenes?[]:[title(x),subtitle(x)])].join(' ').toLowerCase().includes(q.trim().toLowerCase()))
  return <>
    <SearchBox value={q} onChange={set} placeholder={scenes?'搜索场景':'搜索标题或 ID'}/>
    {!matches.length&&<Blank title="暂无匹配记录"><p>{scenes?'可切换至候选或历史版本。':'请核对筛选与引用范围。'}</p></Blank>}
    {matches.map(x=>{
      const {s,f,key}=x
      const active=(!current||current===f.id)&&(scenes||selected===key)
      return <a key={f.id+key} href={link(x)} aria-current={active?'true':undefined} className="entity">
        <small>{!scenes&&key.split(':')[1]+' · v'+f.versions[key]+'.0 · '}S{version(s,f)} · {scope(s,f)}</small>
        <b>{scenes?s.name:title(x)}</b>
        <small>{scenes?f.design.question:s.name+' · '+subtitle(x)}</small>
        <ChevronRight/>
      </a>
    })}
  </>
}

type DetailProps={item:Item,address:string,detail:(target:string,openList?:boolean)=>string}
function Detail({item,address,detail}:DetailProps){
  const {s,f,key}=item
  const [type,id]=key.split(':')
  const targets=children(f,key,address)
  const refs=references(f,key,true)
  const claim=lookup(f,key)
  const evidence=claim?.result.evidence.find(e=>e.id===id)
  const source=claim?.result.sources.find(e=>e.id===id)
  const question=id==='C1'||id==='R-q1'?f.design:f.design.questions?.find(q=>id==='C-'+q.id||id==='R-'+q.id)
  const approval=s.approvals.find(a=>a.fact===f.id)
  const node=s.nodes.find(n=>n.id===f.node)
  const next=kinds[targets[0]?.split(':')[0]]
  return <>
    <div className="row wrap"><Badge name={kinds[type]}/><code>v{f.versions[key]}.0</code><small>{s.name} · S{version(s,f)} {scope(s,f)}</small></div>
    <h3>{title(item)}</h3>
    <small>{f.env.name} · {question?.group||uniq(questions(f.design).map(q=>q.group).filter(Boolean)).join('、')||'未分组'}</small>
    {question&&<small>起始仓库 {question.entry} {question.hints?.join(' · ')}</small>}
    {describeInputs(f.design.inputs)&&<code>{describeInputs(f.design.inputs)}</code>}
    {type==='requirement'&&<p>覆盖 {f.env.repos.length} 个仓库的声明范围。</p>}
    {type==='conclusion'&&<Reuse s={s} id={id} from={claim?.reusedFrom}/>}
    {type==='conclusion'&&claim&&<ResultTable result={claim.result} evidenceLink={evidenceLink(s,f)} selected={address} pick={a=>location.hash=detail(a,true)}/>}
    {type==='evidence'&&evidence&&<>
      <p>{evidence.detail}</p>
      {evidence.links?.map((l,i)=><div className="repo" key={i}><code>{l.from} → {l.to}</code>{l.detail}</div>)}
    </>}
    {type==='source'&&source&&<Trace src={source} f={f} address={address} detail={detail}/>}
    {address&&<div className="row wrap"><code>{address}</code><a href={detail('')}>清除选区</a></div>}
    {next&&<a className="button primary" href={detail(address,true)}>查看{next} · {targets.length}<ArrowRight/></a>}
    {type==='conclusion'&&address&&!next&&<small>当前选区没有直接依据。可选择具体单元格。</small>}
    <details><summary><GitFork/>双向引用与版本历史</summary>
      <div className="stack">
        {refs.length>0&&<div className="stack slim"><b>引用此版本</b>{refs.map(k=><a key={k} className="ref" href={entityRoute({s,f,key:k})}>{title({s,f,key:k})} · v{f.versions[k]}.0</a>)}</div>}
        <div className="stack slim">{references(f,key).map(k=><a key={k} className="ref" href={entityRoute({s,f,key:k})}>{k.split(':')[1]} · {title({s,f,key:k})} · v{f.versions[k]}.0</a>)}</div>
        <Compare item={item}/>
      </div>
    </details>
    <details><summary>版本信息与生产节点</summary>
      <div className="stack slim"><code>{key} · {f.id}</code>
        <span>{node?.actor} · {time(f.at)} · {node?.reason}</span>
        {approval&&<span>{approval.actor} · {time(approval.at)} 发布</span>}
        <a href={workspace(s,f.node)}>回到生产节点 {f.node}<ChevronRight/></a>
      </div>
    </details>
    <Comments item={item} address={address} detail={detail}/>
  </>
}
function Trace({src,f,address,detail}:{src:Source,f:Fact,address:string,detail:DetailProps['detail']}){
  const repo=f.env.repos.find(r=>r.id===src.repo)
  return <>
    <b><FileCode2/>{src.entry}</b>
    <code>{src.commit}</code>
    <small>{src.time||repo?.time}</small>
    <div className="stack">
      {src.steps.map(step=>{
        const url=codeLocation(src,f,step.file,step.line,step.end)
        const label=step.file+'#L'+step.line+'–L'+step.end
        const target='/step:'+step.id
        return <div className={'step stack slim '+(address===target?'chosen':'')} key={step.id}>
          <a href={detail(target)}>{step.id} · {step.kind} {step.function}</a>
          <small>{step.parent&&'上级 '+step.parent+' · '}{step.detail}</small>
          {step.note&&<span>{step.note}</span>}
          {step.readId&&<small>读取回执 {step.readId}</small>}
          {step.digest&&<code>内容摘要 {step.digest}</code>}
          {url?<a href={url} target="_blank" rel="noreferrer">{label}</a>:<code>{label}</code>}
        </div>
      })}
    </div>
  </>
}
function Compare({item}:{item:Item}){
  const {s,f,key}=item
  const list=revisions(item)
  const [left,from]=useState(list.at(-2)?.id)
  const [right,to]=useState(f.id)
  const a=findFact(s,left)||list[0],b=findFact(s,right)||f
  const changes=list.length>1?diff(a,b,key):[]
  return <>
    <b>版本演变 · {list.length} 版</b>
    <div className="row wrap versions">{list.map(v=><a key={v.id} href={entityRoute({s,f:v,key})}>v{v.versions[key]}.0</a>)}</div>
    <details><summary>引用版本树</summary>
      <ul className="lineage">{list.map(v=><li key={v.id}>
        <a href={entityRoute({s,f:v,key})}>v{v.versions[key]}.0 · S{version(s,v)} · {time(v.at)}</a>
        <ul>{references(v,key).map(k=><li key={k}>
          <a href={entityRoute({s,f:v,key:k})}>{k.split(':')[1]} · v{v.versions[k]}.0 · {title({s,f:v,key:k})}</a>
        </li>)}</ul>
      </li>)}</ul>
    </details>
    {list.length>1&&<>
      <div className="grid">{[a,b].map((v,i)=><label key={i}>{i?'对照版本':'起始版本'}
        <select value={v.versions[key]} onChange={e=>(i?to:from)(list.find(x=>x.versions[key]===Number(e.target.value))!.id)}>
          {list.map(x=><option key={x.id} value={x.versions[key]}>v{x.versions[key]}.0</option>)}
        </select>
      </label>)}</div>
      {!changes.length&&<small>所选内容一致</small>}
      {changes.map(x=><div className="stack slim" key={x.field}><b>{x.field}</b><del>{x.before||'—'}</del><ins>{x.after||'—'}</ins></div>)}
    </>}
  </>
}
function Comments({item,address,detail}:DetailProps){
  const {s,f,key}=item
  const act=useAction(s)
  const {busy}=useSession()
  const comments=s.comments.filter(c=>c.fact===f.id&&c.target.split('/')[0]===key)
  const [reply,respond]=useState('')
  const parent=comments.find(c=>c.id===reply)
  const target=parent?parent.target+'/reply:'+parent.id:key+address
  return <details><summary><MessageSquare/>评论 · {comments.length}</summary>
    <div className="stack slim">
      {comments.map(c=><div className="repo" key={c.id}>
        <small>{c.actor} · {time(c.at)} {c.resolved?'· 已解决':''}</small>
        <a href={detail(c.target.split('/reply:')[0].slice(key.length))}>{c.target.split('/reply:')[0]}</a>
        {c.target.includes('/reply:')&&<small>回复 · {comments.find(x=>x.id===c.target.split('/reply:').at(-1))?.text}</small>}
        <p>{c.text}</p>
        <div className="row"><button onClick={()=>respond(c.id)}>回复</button>
          {!c.resolved&&<button disabled={busy} onClick={()=>void act({op:'resolve',target:c.id})}>解决</button>}</div>
      </div>)}
      {parent&&<button onClick={()=>respond('')}>取消回复</button>}
      <form className="stack slim" key={target} onSubmit={async e=>{
        e.preventDefault()
        const form=e.currentTarget
        if(await act({op:'comment',fact:f.id,target,text:String(new FormData(form).get('text'))})){form.reset();respond('')}
      }}>
        <label>{parent?'回复 '+parent.text:'定位 · '+target}<textarea name="text" rows={2} required maxLength={1000}/></label>
        <button disabled={busy}>添加评论</button>
      </form>
    </div>
  </details>
}
