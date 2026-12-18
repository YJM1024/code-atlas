import {InsightPanel} from './InsightPanel'
import {type Result,citations} from './model'
import {Alert} from './ui'

export function ResultTable({result,selected='',pick,evidenceLink}:{result:Result,evidenceLink?:(id:string)=>string|undefined,selected?:string,pick?:(address:string)=>void}){
  const {columns,rows}=result
  function cell(value:string,row?:string,col?:string){
    const address=(row?'/row:'+row:'')+(col?'/col:'+col:'')
    const ids=citations(result,row,col)
    return pick?<button className={selected===address?'chosen':''} onClick={()=>pick(address)} aria-pressed={selected===address} title={ids.join(' · ')||'无直接依据'}>
      <strong>{value}</strong>{ids.length>0&&<small>{ids.join(' · ')}</small>}
    </button>:<span>{value}</span>
  }
  return <div className="stack slim">
    {result.reviewRequired&&<small>模型判断 · 结构检查仅核验格式和引用，判断是否成立需人工核对。</small>}
    <p>{result.summary}</p>
    {result.insight&&<InsightPanel result={result} link={evidenceLink}/>}
    {pick&&result.summaryEvidence&&<button aria-pressed={selected==='/field:summary'} onClick={()=>pick('/field:summary')}>摘要依据 · {result.summaryEvidence}</button>}
    {rows.length>0&&<div className="table" tabIndex={0} role="region" aria-label="结论表格">
      <table><thead><tr><th>行</th>{columns.map(c=><th key={c.id}>{cell(c.title,undefined,c.id)}</th>)}</tr></thead>
      <tbody>{rows.map(r=><tr key={r.id}>
        <th>{cell(r.id,r.id)}</th>
        {columns.map(c=><td key={c.id}>{cell(r.cells[c.id]??'—',r.id,c.id)}</td>)}
      </tr>)}</tbody></table>
    </div>}
    {pick&&<small>选择行、列或单元格可展开对应依据。</small>}
    {result.unknowns.map((t,i)=><Alert key={i}>{t}</Alert>)}
  </div>
}
