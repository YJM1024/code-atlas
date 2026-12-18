import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { mkdtemp, readFile, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'
import { Script } from 'node:vm'
import { filterRows, initial, parseReport, percent, snapshot } from '../src/measurement/model.ts'
import { build, compile, fixture, injection, privateMarker } from './measurement-fixture.mjs'

test('分窗和版本维持独立分母，保留全部并列最低系统', () => {
  const { rows } = parseReport(fixture())
  const snap = snapshot(rows, '精确引文', build)
  assert.deepEqual([snap.total, snap.before, snap.started, snap.completed, snap.candidate], [5, 2, 3, 3, 3])
  assert.deepEqual([snap.blocked, snap.blocks], [2, 4])
  assert.deepEqual(snap.weakest.map(s => s.system), ['S01', 'S02'])
  assert.deepEqual(snap.rank[0], { system: 'S01', total: 2, before: 2, started: 1 })
  assert.equal(snapshot(rows, '完整窗口', build).total, 1)
  assert.equal(snapshot(rows, '精确引文', 'aabbccddeeff').total, 1)
  assert.deepEqual(snapshot(rows, '完整窗口', 'aabbccddeeff').weakest, [])
  assert.equal(percent(0, 0), '—')
  assert.equal(percent(1, 3), '33.3%')
})

test('筛选可从阻断、系统及缺口追到题号', () => {
  const { rows } = snapshot(parseReport(fixture()).rows, '精确引文', build)
  const ids = f => filterRows(rows, { ...initial, ...f }).map(r => r.id)
  assert.deepEqual(ids({ status: 'blocked' }), ['P01', 'P05'])
  assert.deepEqual(ids({ status: 'missing' }), ['P01', 'P03'])
  assert.deepEqual(ids({ status: 'incomplete' }), ['P01', 'P03'])
  assert.deepEqual(ids({ status: 'candidate' }), ['P02', 'P04', 'P05'])
  assert.deepEqual(ids({ status: 'gaps' }), ['P01', 'P03', 'P05'])
  assert.deepEqual(ids({ stage: '派工', system: 'S01', query: '  test-fail ' }), ['P01'])
  assert.deepEqual(ids({ status: 'blocked', query: '缺少计费' }), ['P01'])
  assert.deepEqual(ids({ query: 'P02', system: 'S02' }), [])
})

test('无法确认口径或重复的行会被拒绝', () => {
  for (const mutate of [
    f => f.groups.pop(),
    f => { f.groups[1].id = 'trust' },
    f => { f.groups[0].metrics[0].state = 'wrong' },
    f => f.rows.push(f.rows[0]),
    f => { f.rows[0].grades = 'Z' },
    f => { f.rows[0].blocked = -1 },
    f => { f.rows[0].window = '其他窗口' },
    f => { f.rows[0].started = 'false' },
  ]) {
    const f = fixture()
    mutate(f)
    assert.throws(() => parseReport(f))
  }
})

test('离线文件自包含，剔除附加字段，转义 JSON 并对脚本和样式做完整性约束', async t => {
  const dir = await mkdtemp(join(tmpdir(), 'atlas-measure-test-'))
  t.after(() => rm(dir, { recursive: true, force: true }))
  const f = fixture()
  f.rows[0].reason = injection
  const html = await readFile(await compile(dir, f), 'utf8')
  assert.ok(!html.includes(privateMarker))
  assert.doesNotMatch(html, /<img |<script [^>]*src=|<link |<!--REPORT-/i)
  // React contains a literal opening tag in a JS string. Only closing
  // delimiters can terminate these two raw-text elements.
  assert.equal(html.match(/<\/script>/gi)?.length, 2)
  const data = html.match(/<script type="application\/json" id="measurement-data">([^<]*)<\/script>/)[1]
  assert.doesNotMatch(data, /[<>&\u2028\u2029]/)
  assert.deepEqual(JSON.parse(data), parseReport(f))
  const script = html.match(/<script>([\s\S]*?)<\/script>/)[1]
  const style = html.match(/<style>([\s\S]*?)<\/style>/)[1]
  assert.doesNotThrow(() => new Script(script))
  for (const [type, content] of [['script', script], ['style', style]]) {
    const hash = createHash('sha256').update(content).digest('base64')
    assert.ok(html.includes(type + "-src 'sha256-" + hash + "'"))
  }
  assert.match(html, /default-src 'none'/)
  assert.match(html, /connect-src 'none'/)
})
