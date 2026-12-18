export const groups = ['trust', 'facts', 'dispatch', 'verify', 'refresh', 'cost'] as const
export const windows = ['精确引文', '完整窗口'] as const
export const states = {
  fail: '未通过', unmeasured: '未测量', observe: '观察', pass: '通过', inapplicable: '不适用',
}
export const grades = {
  E: '完整且引用充分', S: '语义完整但缺引证', P: '部分回答', X: '错误', U: '未答',
}

export type MetricState = keyof typeof states
export type GroupId = typeof groups[number]
export type WindowName = typeof windows[number]
export type Metric = { label: string; value: string; detail: string; state: MetricState }
export type Group = { id: GroupId; title: string; metrics: Metric[] }
export type Row = {
  id: string; system: string; window: WindowName; version: string
  before: boolean; started: boolean; completed: boolean; candidate: boolean
  blocked: number; grades: string; relation: string; decision: string; cost: string
  stage: string; reason: string; trace: string
}
export type Report = {
  version: string; build: string; scope: string; warnings: string[]; groups: Group[]; rows: Row[]
}

// Rebuild the public shape explicitly. Input may contain private companion
// fields, which must never be serialised into the portable report.
function object(value: unknown): Record<string, unknown> {
  if (!value || typeof value !== 'object' || Array.isArray(value)) throw Error('数据项必须是对象')
  return value as Record<string, unknown>
}
function list(value: unknown): unknown[] {
  if (!Array.isArray(value)) throw Error('缺少数据列表')
  return value
}
function string(value: unknown) {
  if (typeof value !== 'string') throw Error('数据字段必须是文本')
  return value
}
function flag(value: unknown) {
  if (typeof value !== 'boolean') throw Error('题目状态必须是布尔值')
  return value
}
function oneOf<T extends string>(value: unknown, options: readonly T[]): T {
  if (!options.includes(value as T)) throw Error('遇到未知的指标、状态或窗口')
  return value as T
}
function metric(input: unknown): Metric {
  const m = object(input)
  return {
    label: string(m.label), value: string(m.value), detail: string(m.detail),
    state: oneOf(m.state, Object.keys(states) as MetricState[]),
  }
}
function row(input: unknown): Row {
  const r = object(input)
  if (typeof r.blocked !== 'number' || !Number.isSafeInteger(r.blocked) || r.blocked < 0) {
    throw Error('阻断次数必须是非负整数')
  }
  const grade = string(r.grades)
  if (!/^[ESPXU]*$/.test(grade)) throw Error('未知的必要项评分')
  return {
    id: string(r.id), system: string(r.system), window: oneOf(r.window, windows), version: string(r.version),
    before: flag(r.before), started: flag(r.started), completed: flag(r.completed), candidate: flag(r.candidate),
    blocked: r.blocked, grades: grade, relation: string(r.relation), decision: string(r.decision),
    cost: string(r.cost), stage: string(r.stage), reason: string(r.reason), trace: string(r.trace),
  }
}
export function rowKey(r: Row) {
  return JSON.stringify([r.window, r.version, r.system, r.id])
}
export function parseReport(input: unknown): Report {
  const data = object(input)
  const parsed = list(data.groups).map(item => {
    const g = object(item)
    return { id: oneOf(g.id, groups), title: string(g.title), metrics: list(g.metrics).map(metric) }
  })
  if (parsed.length !== groups.length || new Set(parsed.map(g => g.id)).size !== groups.length) {
    throw Error('报告必须包含六个不同的指标组')
  }
  const rows = list(data.rows).map(row)
  if (new Set(rows.map(rowKey)).size !== rows.length) throw Error('同窗口、版本和系统内题号重复')
  return {
    version: string(data.version), build: string(data.build), scope: string(data.scope),
    warnings: list(data.warnings).map(string), groups: parsed, rows,
  }
}

export function percent(n: number, total: number) {
  return total ? new Intl.NumberFormat('zh-CN', { style: 'percent', maximumFractionDigits: 1 }).format(n / total) : '—'
}

export function snapshot(rows: Row[], window: WindowName, version: string) {
  const selected = rows.filter(r => r.window === window && r.version === version)
  const systems = new Map<string, { system: string; total: number; before: number; started: number }>()
  for (const r of selected) {
    const s = systems.get(r.system) ?? { system: r.system, total: 0, before: 0, started: 0 }
    s.total++
    s.before += Number(r.before)
    s.started += Number(r.started)
    systems.set(r.system, s)
  }
  const rank = [...systems.values()].sort((a, b) =>
    a.started * b.total - b.started * a.total || a.system.localeCompare(b.system))
  const weakest = rank.filter(s => s.started * rank[0].total === rank[0].started * s.total)
  return {
    rows: selected, rank, weakest,
    total: selected.length,
    before: selected.filter(r => r.before).length,
    started: selected.filter(r => r.started).length,
    completed: selected.filter(r => r.completed).length,
    candidate: selected.filter(r => r.candidate).length,
    blocked: selected.filter(r => r.blocked > 0).length,
    blocks: selected.reduce((n, r) => n + r.blocked, 0),
  }
}

export const filters = {
  all: '全部状态', missing: '必要仓未启动', incomplete: '未完成', candidate: '有候选', blocked: '有阻断', gaps: '必要项有缺口',
}
export type Filters = { system: string; stage: string; status: keyof typeof filters; query: string }
export const initial: Filters = { system: '', stage: '', status: 'all', query: '' }
export function filterRows(rows: Row[], f: Filters) {
  const query = f.query.trim().toLowerCase()
  return rows.filter(r => {
    if (f.system && r.system !== f.system || f.stage && r.stage !== f.stage) return false
    if (query && ![r.id, r.system, r.trace, r.relation, r.reason, r.decision, r.cost, r.version, r.stage]
      .some(s => s.toLowerCase().includes(query))) return false
    switch (f.status) {
      case 'missing': return !r.started
      case 'incomplete': return !r.completed
      case 'candidate': return r.candidate
      case 'blocked': return r.blocked > 0
      case 'gaps': return !r.grades || /[^E]/.test(r.grades)
      default: return true
    }
  })
}
