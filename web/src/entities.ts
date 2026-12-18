import { route,conclusions,describeInputs,citations, references, uniq, type Source, type Fact, type Scenario } from './model.ts'
export const kinds:Record<string,string>={requirement:'需求',conclusion:'结论',evidence:'证据',source:'来源'}
export type Item={s:Scenario,f:Fact,key:string}

export function lookup(f:Fact,key:string){
  const [type,id]=key.split(':')
  return conclusions(f).find(c=>type==='conclusion'?c.id===id:
    type==='source'?c.result.sources.some(x=>x.id===id):
    type==='evidence'&&c.result.evidence.some(x=>x.id===id))
}

export function title({f,key}:Item){
  const [type,id]=key.split(':')
  const claim=lookup(f,key)
  const {sources,evidence}=claim?.result||f.result
  switch(type){
    case 'requirement':return f.requirements.find(r=>r.id===id)?.title||id
    case 'conclusion':return claim?.title||id
    case 'evidence':return evidence.find(e=>e.id===id)?.title||id
    default:return sources.find(t=>t.id===id)?.repo||id
  }
}
export function subtitle({f,key}:Item){
  const [type,id]=key.split(':')
  const result=lookup(f,key)?.result||f.result
  const source=result.sources.find(t=>t.id===id)
  if(type==='source'&&source)return source.entry+' · '+source.commit.slice(0,9)
  if(type==='evidence'){
    const sources=result.evidence.find(t=>t.id===id)?.sources||[]
    return sources.length+' 个来源 · '+uniq(result.sources.filter(t=>sources.includes(t.id)).map(t=>t.repo)).join(' / ')
  }
  const refs=references(f,key)
  return (type==='conclusion'?'表格 · ':'')+refs.length+' 项'+(kinds[refs[0]?.split(':')[0]]||'引用')
}
export function children(f:Fact, key:string, address:string){
  const targets=references(f,key)
  if(!address||!key.startsWith('conclusion:'))return targets
  const result=lookup(f,key)?.result
  if(!result)return []
  if(address==='/field:summary')return targets.filter(k=>k==='evidence:'+result.summaryEvidence)
  const row=address.match(/\/row:([^/]+)/)?.[1]
  const col=address.match(/\/col:([^/]+)/)?.[1]
  const ids=citations(result,row,col)
  return targets.filter(k=>ids.includes(k.slice('evidence:'.length)))
}
export function identity({s,f,key}:Item){
  return [s.id,key,f.versions[key]].join('/')
}
export function revisions({s,key}:Item){
  const versions=new Map<number,Fact>()
  for(const f of s.facts){
    const v=f.versions?.[key]
    if(v&&!versions.has(v))versions.set(v,f)
  }
  return Array.from(versions.values())
}
export function codeLocation(src:Source,f:Fact,file:string,line:number,end:number){
  const url=src.url||f.env.repos.find(r=>r.id===src.repo)?.url||''
  if(!/^https:\/\/(github\.com|gitlab\.com|opendev\.org|android\.googlesource\.com)\/[\w.-]+(?:\/[\w.-]+)*$/.test(url)||!/^([a-f0-9]{40}|[a-f0-9]{64})$/i.test(src.commit))return
  if([url,file].some(path=>path.split('/').some(part=>part==='.'||part==='..')))return
  const base=url.replace(/\.git$/,'')
  const path=src.commit+'/'+file.split('/').map(encodeURIComponent).join('/')
  switch(new URL(base).hostname){
    case 'gitlab.com':return base+'/-/blob/'+path+'#L'+line+'-'+end
    case 'opendev.org':return base+'/src/commit/'+path+'#L'+line+'-L'+end
    case 'android.googlesource.com':return base+'/+/'+path+'#'+line
    default:return base+'/blob/'+path+'#L'+line+'-L'+end
  }
}

function attributes(f:Fact,key:string):Record<string,string>{
  const [,id]=key.split(':')
  const fields:Record<string,string>={}
  const claim=lookup(f,key)
  const result=claim?.result||f.result
  for(const target of references(f,key)) fields['引用 '+target]='v'+f.versions[target]+'.0'
  const req=f.requirements.find(x=>x.id===id)
  if(req)fields['问题']=req.title
  if(key.startsWith('conclusion:')&&claim){
    fields['概述']=result.summary
    fields['需求']=claim.title
    fields['条件']=describeInputs(f.design.inputs)
    fields['列']=result.columns.map(c=>c.title).join(' / ')
    for(const r of result.rows)for(const c of result.columns)fields[r.id+' · '+c.title]=[r.cells[c.id],...citations(result,r.id,c.id)].join(' · ')
  }
  const evidence=result.evidence.find(x=>x.id===id)
  if(evidence){
    fields['标题']=evidence.title
    fields['推导']=evidence.detail
    for(const l of evidence.links||[])fields[l.from+' → '+l.to]=l.detail
  }
  const src=result.sources.find(x=>x.id===id)
  if(src){
    fields['提交']=src.commit
    fields['入口']=src.repo+' · '+src.entry
    for(const step of src.steps)fields[step.id]=[step.kind,step.parent,step.function,step.file,step.line,step.end,step.detail,step.note].filter(Boolean).join(' · ')
  }
  return fields
}
export function diff(a:Fact,b:Fact,key:string){
  const before=attributes(a,key),after=attributes(b,key)
  return uniq([...Object.keys(before),...Object.keys(after)]).filter(field=>before[field]!==after[field])
    .map(field=>({field,before:before[field],after:after[field]}))
}

export function evidenceLink(s:Scenario,f:Fact){
  return (id:string)=>{
    const key='evidence:'+id
    if(f.digest&&f.versions?.[key])return route('facts',s.id,f.id,'evidence',key)
  }
}
