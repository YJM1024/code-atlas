// Read only the packaged public report. No application server or model is involved.
import assert from 'node:assert/strict'
import { chromium } from 'playwright-core'
import { resolve, join } from 'node:path'
import { mkdir, readFile } from 'node:fs/promises'
import { pathToFileURL } from 'node:url'
import { createHash } from 'node:crypto'

const html = resolve(process.argv[2])
const out = resolve(process.argv[3])
await mkdir(out, {recursive:true})
console.log('report', createHash('sha256').update(await readFile(html)).digest('hex'))
const browser = await chromium.launch({ channel: 'chrome' })
try {
  for (const width of [1440,390]) {
    const page = await browser.newPage({viewport:{width,height:960},offline:true})
    const errors = []
    page.on('pageerror', error => errors.push(error.message))
    page.on('console', message => { if (message.type()==='error') errors.push(message.text()) })
    await page.route(/^https?:/, route => { errors.push('unexpected network');return route.abort() })
    await page.goto(pathToFileURL(html).href)
    const results=page.locator('.results')
    await results.waitFor()
    assert.match(await results.innerText(), /显示 40 \/ 40 题/)
    assert.equal(await page.locator('.groups button').count(),6)
    assert.equal(await page.locator('.bars button').count(),8)
    assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true)
    await page.screenshot({path:join(out,width+'-overview.png')})
    await page.getByRole('searchbox').fill('P08')
    assert.match(await results.innerText(), /显示 1 \/ 40 题/)
    await page.locator('summary').first().click()
    assert.match(await page.locator('details[open]').innerText(),/部分回答/)
    assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true)
    await page.getByRole('button',{name:'完整窗口'}).click()
    assert.match(await results.innerText(), /完整窗口.*40 题/)
    assert.deepEqual(errors,[])
    console.log(width,'offline, 6 groups, 8 systems, 40 paired questions, partial evidence drill-down passed')
    await page.close()
  }
} finally {
  await browser.close()
}
