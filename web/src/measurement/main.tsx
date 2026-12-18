import { useRef, useState } from 'react'
import { createRoot } from 'react-dom/client'
import {
  ArrowDownRight, ArrowUpRight, CheckCircle2, ChevronDown, CircleAlert, CircleDot,
  CircleHelp, CircleMinus, FileSearch, Gauge, ListFilter, Network, RefreshCw,
  ScanSearch, Search, ShieldCheck, Waypoints,
} from 'lucide-react'
import {
  filterRows, filters, grades, initial, parseReport, percent, rowKey, snapshot, states, windows,
  type Filters, type Group, type MetricState, type Report, type Row, type WindowName,
} from './model.ts'
import './report.css'

const groupIcons = {
  trust: ShieldCheck, facts: FileSearch, dispatch: Waypoints, verify: ScanSearch, refresh: RefreshCw, cost: Gauge,
}
const stateIcons = {
  pass: CheckCircle2, fail: CircleAlert, observe: CircleDot, unmeasured: CircleHelp, inapplicable: CircleMinus,
}

function Badge({ state }: { state: MetricState }) {
  const Icon = stateIcons[state]
  return <span className={'badge ' + state}><Icon size={14} aria-hidden />{states[state]}</span>
}

function groupStatus(group: Group) {
  return (Object.keys(states) as MetricState[]).find(s => group.metrics.some(m => m.state === s)) ?? 'unmeasured'
}

function Measures({ groups }: { groups: Group[] }) {
  const first = groups.find(g => groupStatus(g) === 'fail') ?? groups[0]
  const [open, setOpen] = useState<string>(first.id)
  return <section aria-labelledby="metrics">
    <div className="section-head">
      <h2 id="metrics">六组指标</h2>
      <button className="text-button" onClick={() => setOpen(open ? '' : first.id)}>
        {open ? '展开全部指标' : '仅看首要指标'}
      </button>
    </div>
    <div className="metrics panel">
      <div role="group" aria-label="选择指标组" className="groups">
        {groups.map(group => {
          const Icon = groupIcons[group.id]
          return <button key={group.id} aria-pressed={open === group.id}
            onClick={() => setOpen(group.id)} aria-controls="metrics-body">
            <span className="group-title"><Icon aria-hidden size={17}/>{group.title}</span>
            <Badge state={groupStatus(group)} />
          </button>
        })}
      </div>
      <div id="metrics-body">
        {groups.map(g => <section key={g.id} hidden={!!open && open !== g.id} aria-label={g.title}>
          <h3>{g.title}<span>{g.metrics.length} 项</span></h3>
          {g.metrics.length === 0 && <p className="empty">暂无已记录指标</p>}
          {g.metrics.map((m, i) => <div key={i} className="metric">
            <span>{m.label}</span>
            <strong>{m.value || '—'}</strong>
            <Badge state={m.state} />
            <span className="detail">{m.detail || '未提供口径'}</span>
          </div>)}
        </section>)}
      </div>
    </div>
  </section>
}

function CaseDetail({ row }: { row: Row }) {
  return <details className="case">
    <summary>
      <strong className="mono">{row.id}</strong>
      <span className="system">{row.system}</span>
      <span className="decision">{row.decision || '未记录结论'}</span>
      <span className="step">{row.stage || '未分配'}</span>
      <span className={row.blocked ? 'blocked' : 'quiet'}>{row.blocked ? row.blocked + ' 次阻断' : '无阻断'}</span>
      <ChevronDown className="chevron" aria-hidden size={18} />
    </summary>
    <div className="case-content">
      <h4>{row.reason || '未记录原因'}</h4>
      <dl>
        <div><dt>责任步骤</dt><dd>{row.stage || '未分配'}</dd></div>
        <div><dt>关联核验</dt><dd>{row.relation || '未记录'}</dd></div>
        <div><dt>成本与缺口</dt><dd>{row.cost || '未测量'}</dd></div>
        <div><dt>受影响版本</dt><dd className="mono">{row.version}</dd></div>
        <div><dt>证据窗口</dt><dd>{row.window}</dd></div>
        <div><dt>脱敏证据标识</dt><dd className="mono">{row.trace || '未提供'}</dd></div>
      </dl>
      <p className="path">必要仓 · 上版{row.before ? '已' : '未'}启动 → 本版{row.started ? '已' : '未'}启动
        <span>{row.completed ? '已完成' : '未完成'}</span><span>{row.candidate ? '有候选' : '无候选'}</span></p>
      <div className="grades" aria-label="必要项评分">
        {row.grades ? [...row.grades].map((g, i) =>
          <span key={i}>第 {i + 1} 项 <b>{g}</b> {grades[g as keyof typeof grades]}</span>) : '暂无必要项评分'}
      </div>
    </div>
  </details>
}

function Drilldown({ report }: { report: Report }) {
  const [current, setCurrent] = useState<WindowName>(() => windows.find(w => report.rows.some(r => r.window === w)) ?? windows[0])
  const [version, setVersion] = useState(report.build)
  const [filter, setFilter] = useState<Filters>(initial)
  const heading = useRef<HTMLHeadingElement>(null)
  const versions = [...new Set(report.rows.filter(r => r.window === current).map(r => r.version))]
  const activeVersion = versions.includes(version) ? version : versions[0] ?? report.build
  const snap = snapshot(report.rows, current, activeVersion)
  const shown = filterRows(snap.rows, filter)
  const stages = [...new Set(snap.rows.map(r => r.stage).filter(Boolean))]
  function drill(condition: Partial<Filters>) {
    setFilter({ ...initial, ...condition })
    heading.current?.focus()
    heading.current?.scrollIntoView({ block: 'start' })
  }
  const tiles = [
    { label: '必要仓启动', count: snap.started, action: '查看未启动', status: 'missing' },
    { label: '完成', count: snap.completed, action: '查看未完成', status: 'incomplete' },
    { label: '有候选', count: snap.candidate, action: '查看候选', status: 'candidate' },
    { label: '出现阻断', count: snap.blocked, action: '查看阻断', status: 'blocked' },
  ] as const
  return <section aria-labelledby="coverage">
    <div className="section-head wrap">
      <h2 id="coverage">分窗口分析</h2>
      <div className="toggle" role="group" aria-label="证据窗口">
        {windows.map(w => <button key={w} aria-pressed={current === w} onClick={() => {
          setCurrent(w)
          setFilter(initial)
        }}>{w}</button>)}
      </div>
    </div>
    <div className="context-line">
      <p aria-live="polite">本区按{current}单独统计，共 {snap.rank.length} 个系统、{snap.total} 题。上方指标保留各自口径。</p>
      <label>受影响版本
        <select aria-label="受影响版本" value={activeVersion} disabled={versions.length <= 1} onChange={e => {
          setVersion(e.target.value)
          setFilter(initial)
        }}>
          {(versions.length ? versions : [report.build]).map(v => <option key={v}>{v}</option>)}
        </select>
      </label>
    </div>
    <div className="totals panel">
      {tiles.map(t => <button key={t.status} disabled={!snap.total} onClick={() => drill({ status: t.status })}>
        <span>{t.label}</span>
        <strong>{percent(t.count, snap.total)} <small>{t.count} / {snap.total} 题</small></strong>
        <span className="link">{t.action}<ArrowDownRight size={15} aria-hidden/></span>
      </button>)}
    </div>
    <section className="systems panel" aria-labelledby="systems">
      <div className="ranking">
        <h3 id="systems">必要仓启动率</h3>
        {!snap.total ? <p>该窗口暂无题目，无法比较系统。</p> : <>
          <span className="quiet">最低启动率</span>
          <strong>{percent(snap.weakest[0].started, snap.weakest[0].total)}</strong>
          <p>{snap.weakest.map(s => s.system).join('、')}{snap.weakest.length > 1 && ' 并列'}</p>
          <p className="quiet">分母为各系统在本窗口、本版本的题数。点击系统查看对应题目。</p>
        </>}
      </div>
      {!!snap.total && <div className="bars">
        <div className="bar-head"><span>系统</span><span>本版启动率</span><span>本版题数</span><span>上版题数</span></div>
        {snap.rank.map(s => {
          const low = snap.weakest.includes(s)
          return <button key={s.system} className={low ? 'low' : ''} onClick={() => drill({ system: s.system })}
            aria-label={'查看系统 ' + s.system + ' 的题目，本版启动 ' + s.started + '/' + s.total + '，上版 ' + s.before + '/' + s.total}>
            <b>{s.system}</b>
            <span className="bar">
              <progress max={s.total} value={s.started} aria-hidden="true" />
              <span>{percent(s.started, s.total)}</span>
            </span>
            <span>{s.started} / {s.total}</span>
            <span className="quiet">{s.before} / {s.total}</span>
          </button>
        })}
      </div>}
    </section>
    <section aria-labelledby="cases">
      <div className="section-head wrap">
        <h2 ref={heading} tabIndex={-1} id="cases">逐题复核</h2>
        <span className="quiet">本窗口共 {snap.blocked} 题触发 {snap.blocks} 次阻断</span>
      </div>
      <div className="panel">
        <div className="filters">
          <label>系统<select aria-label="系统" value={filter.system} onChange={e => setFilter({ ...filter, system: e.target.value })}>
            <option value="">全部系统</option>{snap.rank.map(s => <option key={s.system}>{s.system}</option>)}
          </select></label>
          <label>责任步骤<select aria-label="责任步骤" value={filter.stage} onChange={e => setFilter({ ...filter, stage: e.target.value })}>
            <option value="">全部步骤</option>{stages.map(s => <option key={s}>{s}</option>)}
          </select></label>
          <label>状态<select aria-label="状态" value={filter.status} onChange={e => setFilter({ ...filter, status: e.target.value as Filters['status'] })}>
            {Object.entries(filters).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
          </select></label>
          <label className="search">查找题目<span><Search size={16} aria-hidden/>
            <input type="search" placeholder="题号、原因、成本或证据标识" value={filter.query}
              onChange={e => setFilter({ ...filter, query: e.target.value })} /></span>
          </label>
          <button className="text-button" onClick={() => setFilter(initial)}><ListFilter size={16} aria-hidden/>重置筛选</button>
        </div>
        <div className="results" role="status">{current} · {activeVersion} · 显示 {shown.length} / {snap.total} 题</div>
        <div className="case-head" aria-hidden="true"><span>题号</span><span>系统</span><span>结论</span><span>责任步骤</span><span>阻断</span></div>
        {shown.map(row => <CaseDetail key={rowKey(row)} row={row} />)}
        {!shown.length && <p className="empty">{snap.total ? '未找到匹配题目，可重置筛选后重试。' : '该窗口没有可复核的题目。'}</p>}
      </div>
    </section>
  </section>
}

function App({ report }: { report: Report }) {
  const all = report.groups.flatMap(g => g.metrics)
  const failures = all.filter(m => m.state === 'fail').length
  const unmeasured = all.filter(m => m.state === 'unmeasured').length
  return <>
    <a className="skip" href="#cases">跳转至逐题复核</a>
    <header><div className="shell">
      <div className="brand"><Network size={23} aria-hidden/>代码图谱</div>
      <span>离线评估 · v{report.version}</span><code>{report.build}</code>
    </div></header>
    <main className="shell">
      <div className="intro">
        <div><h1>评估决策报告</h1><p>{report.scope}</p></div>
        <a href="#coverage" className="jump">查看分窗分析 <ArrowUpRight size={17} aria-hidden/></a>
      </div>
      <aside className={failures ? 'notice caution' : 'notice'} aria-label="评估边界">
        <CircleAlert size={19} aria-hidden/>
        <div><strong>{all.length} 项指标中，{failures} 项未通过，{unmeasured} 项未测量</strong>
          {report.warnings.map((note, i) => <p key={i}>{note}</p>)}
        </div>
      </aside>
      <Measures groups={report.groups}/>
      <Drilldown report={report}/>
      <footer>本报告仅包含离线汇总、题目状态和脱敏标识。未测量项不能作为通过凭据。</footer>
    </main>
  </>
}

const root = createRoot(document.getElementById('root')!)
try {
  const report = parseReport(JSON.parse(document.getElementById('measurement-data')!.textContent ?? ''))
  root.render(<App report={report}/>)
} catch {
  root.render(<p role="alert">无法读取评估数据，请用完整的离线报告重新打开。</p>)
}
