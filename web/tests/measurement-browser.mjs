import assert from 'node:assert/strict'
import { mkdir, mkdtemp, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'
import { chromium } from 'playwright-core'
import { compile, fixture, injection } from './measurement-fixture.mjs'

const dir = await mkdtemp(join(tmpdir(), 'atlas-measure-browser-'))
const artifacts = process.env.ATLAS_ARTIFACTS
let browser
try {
  if (artifacts) await mkdir(artifacts, { recursive: true })
  const report = fixture()
  report.rows[0].reason += ' ' + injection
  const url = pathToFileURL(await compile(dir, report)).href
  browser = await chromium.launch({ channel: process.env.ATLAS_BROWSER || 'chrome' })
  for (const width of [1440, 390]) {
    const page = await browser.newPage({ viewport: { width, height: 945 }, offline: true })
    page.setDefaultTimeout(6500)
    const errors = []
    page.on('pageerror', error => errors.push(error.message))
    page.on('console', m => { if (m.type() === 'error') errors.push(m.text()) })
    await page.route(/^https?:\/\//, route => {
      errors.push('出现外部请求')
      return route.abort()
    })
    async function layout(name) {
      assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true)
      if (artifacts) await page.screenshot({ path: join(artifacts, 'measurement-' + width + '-' + name + '.png'), fullPage: true })
    }
    const button = name => page.getByRole('button', { name })
    const results = page.locator('.results')
    await page.goto(url)
    await page.getByRole('heading', { name: '评估决策报告' }).waitFor()
    assert.equal(await page.locator('.groups button').count(), 6)
    assert.match(await page.locator('.ranking').innerText(), /S01、S02 并列/)
    await layout('summary')
    await button(/资源成本/).click()
    assert.match(await page.locator('#metrics-body').innerText(), /资源成本指标/)
    await button('展开全部指标').click()
    assert.equal(await page.locator('#metrics-body section:visible').count(), 6)
    await button('仅看首要指标').click()
    await button(/查看阻断/).click()
    assert.match(await results.innerText(), /显示 2 \/ 5 题/)
    assert.equal(await page.locator('#cases').evaluate(el => el === document.activeElement), true)
    const first = page.locator('summary').first()
    await first.focus()
    await first.press('Enter')
    const detail = await page.locator('details[open]').innerText()
    for (const text of ['成本与缺口', '缺少计费数据', '受影响版本', '派工', 'TEST-FAIL', '第 5 项', injection.slice(0, 12)]) {
      assert.ok(detail.includes(text), text)
    }
    assert.equal(await page.locator('img').count(), 0)
    await layout('detail')
    await page.getByRole('searchbox').fill('p05')
    assert.match(await results.innerText(), /显示 1 \/ 5 题/)
    await page.getByLabel('责任步骤', { exact: true }).selectOption('派工')
    assert.match(await results.innerText(), /显示 0 \/ 5 题/)
    await button('重置筛选').click()
    assert.match(await results.innerText(), /显示 5 \/ 5 题/)
    await button(/查看系统 S01/).click()
    assert.match(await results.innerText(), /显示 2 \/ 5 题/)
    await page.getByLabel('受影响版本', { exact: true }).selectOption('aabbccddeeff')
    assert.match(await results.innerText(), /aabbccddeeff · 显示 1 \/ 1 题/)
    await button('完整窗口').click()
    assert.match(await results.innerText(), /完整窗口 · f1e2d3c4b5a6 · 显示 1 \/ 1 题/)
    assert.deepEqual(errors, [])
    console.log('%dpx 离线构建、钻取、筛选及窗口切换通过', width)
    await page.close()
  }
} finally {
  await browser?.close()
  await rm(dir, { recursive: true, force: true })
}
