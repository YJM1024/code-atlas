import {useState} from 'react'
import {Plus, Trash2} from 'lucide-react'
import {type Environment,type Design,type Question,type Column,describeInputs,parseInputs} from './model'

function Prompt({env,q,change}:{env:Environment,q:Question,change:(p:Partial<Question>)=>void}){
  const valid=env.repos.some(r=>r.id===q.entry)
  return <>
    <label>业务问题<textarea required rows={2} placeholder="描述要核查的行为、触发条件和预期输出" value={q.question} onChange={e=>change({question:e.target.value})}/></label>
    <div className="grid">
      <label>需求分组<input placeholder="多级分组用 / 隔开" value={q.group} onChange={e=>change({group:e.target.value})}/></label>
      <label>起始仓库<select required value={valid?q.entry:''} onChange={e=>change({entry:e.target.value})}>
        {!valid&&<option value="">重新选择仓库</option>}
        {env.repos.map(r=><option key={r.id}>{r.id}</option>)}
      </select></label>
    </div>
    <label>检索线索<textarea rows={2} placeholder="符号、路径、接口等，每行一项（选填）" value={q.hints?.join('\n')||''} onChange={e=>change({hints:e.target.value.split('\n')})}/></label>
  </>
}

export function cleanDesign(d:Design):Design{
  const clean=(q:Question)=>q.hints?.map(h=>h.trim()).filter(Boolean)
  return {...d,hints:clean(d),questions:d.questions?.map(q=>({...q,hints:clean(q)}))}
}

export function Fields({env,d,set,available=[]}:{env:Environment,d:Design,set:(d:Design)=>void,available?:Column[]}){
  const [raw,edit]=useState(describeInputs(d.inputs))
  const more=d.questions||[]
  const choices=new Map(available.map(c=>[c.id,c.title]))
  for(const k of d.columns)if(!choices.has(k))choices.set(k,k)
  return <>
    <Prompt env={env} q={d} change={patch=>set({...d,...patch})}/>
    {more.map(q=><fieldset className="stack slim" key={q.id}>
      <div className="row spread"><b>追加问题 · {q.id}</b>
        <button type="button" onClick={()=>set({...d,questions:more.filter(t=>t!==q)})}><Trash2/>移除问题</button></div>
      <Prompt env={env} q={q} change={patch=>set({...d,questions:more.map(t=>t===q?{...q,...patch}:t)})}/>
    </fieldset>)}
    <button type="button" onClick={()=>{
      const id='q'+(1+Math.max(1,...more.map(q=>/^q\d+$/.test(q.id)?Number(q.id.slice(1)):0)))
      set({...d,questions:[...more,{id,question:'',group:d.group,entry:d.entry}]})
    }}><Plus/>追加问题</button>
    <label>配置前提<textarea rows={2} value={raw} placeholder="每行填写 键=值，请勿输入密钥" onChange={e=>{
      edit(e.target.value)
      try{
        const inputs=parseInputs(e.target.value)
        e.target.setCustomValidity('')
        set({...d,inputs})
      }catch(err){e.target.setCustomValidity((err as Error).message)}
    }}/></label>
    <label>任务上限<input type="number" min={1} max={256} required value={Number.isNaN(d.maxTasks)?'':d.maxTasks} onChange={e=>set({...d,maxTasks:e.target.valueAsNumber})}/></label>
    {choices.size>0&&<fieldset className="stack slim"><legend>主问题输出列</legend>
      <label className="inline"><input type="radio" checked={!d.columns.length} onChange={()=>set({...d,columns:[]})}/>全部列（跟随分析结果）</label>
      <div className="row wrap">{[...choices].map(([id,name])=><label key={id} className="inline">
        <input type="checkbox" checked={d.columns.includes(id)} onChange={e=>{
          set({...d,columns:e.target.checked?[...d.columns,id]:d.columns.filter(v=>v!==id)})
        }}/>{name}
      </label>)}</div>
    </fieldset>}
  </>
}
