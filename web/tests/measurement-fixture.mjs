import { execFileSync } from 'node:child_process'
import { writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

export const build = 'f1e2d3c4b5a6'
export const injection = '</script><img src="https://invalid.example/" onerror="document.title=1"> $& <!--REPORT-STYLE--> \u2028\u2029'
export const privateMarker = 'REMOVE_PRIVATE_FIXTURE_FIELD'
const common = {
  before: false, started: true, completed: true, candidate: true, blocked: 0,
  grades: 'EEE', relation: '已核验', decision: '已复核', cost: '未记录工具成本',
  stage: '核验', reason: '必要项均有证据', trace: 'TEST-01', version: build,
  window: '精确引文', raw: privateMarker,
}
const row = (id, system, fields) => ({ ...common, id, system, ...fields })

export function fixture() {
  return {
    version: '2.0', build, scope: '离线演示 · 全部为合成数据', warnings: ['本页仅演示报告交互。'],
    raw: privateMarker,
    groups: [
      ['trust', '评估可信度', 'pass'], ['facts', '事实质量', 'observe'],
      ['dispatch', '派工覆盖', 'fail'], ['verify', '关联核验', 'observe'],
      ['refresh', '更新维护', 'inapplicable'], ['cost', '资源成本', 'unmeasured'],
    ].map(([id, title, state]) => ({
      id, title, raw: privateMarker,
      metrics: [{
        label: title + '指标', value: state === 'unmeasured' ? '未测量' : '3 / 5',
        state, detail: '分母为合成样本 5 题', raw: privateMarker,
      }],
    })),
    rows: [
      row('P01', 'S01', { before: true, started: false, completed: false, candidate: false,
        grades: 'ESPXU', blocked: 3, relation: '证据不足', decision: '需补证据', stage: '派工',
        reason: '必要仓未启动', cost: '缺少计费数据', trace: 'TEST-FAIL' }),
      row('P02', 'S01', { before: true }),
      row('P03', 'S02', { started: false, completed: false, candidate: false, grades: '' }),
      row('P04', 'S02'),
      row('P05', 'S03', { blocked: 1, grades: 'EEP', reason: '缺少消费端引用' }),
      row('P01', 'S01', { window: '完整窗口' }),
      row('P01', 'S01', { version: 'aabbccddeeff' }),
    ],
  }
}

export async function compile(dir, input = fixture()) {
  const path = join(dir, 'input.json')
  const target = join(dir, 'offline.html')
  await writeFile(path, JSON.stringify(input))
  const script = fileURLToPath(new URL('../build-measurement.mjs', import.meta.url))
  execFileSync(process.execPath, [script, path, target])
  return target
}
