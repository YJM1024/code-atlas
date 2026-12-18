import { createHash } from 'node:crypto'
import { mkdir, readFile, writeFile } from 'node:fs/promises'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { build } from 'vite'
import { parseReport } from './src/measurement/model.ts'

const root = dirname(fileURLToPath(import.meta.url))
const [, , input, output] = process.argv
if (!input || !output || resolve(input) === resolve(output)) {
  throw Error('用法 node web/build-measurement.mjs 输入.json 输出.html')
}
const data = parseReport(JSON.parse(await readFile(input, 'utf8')))
const json = JSON.stringify(data).replace(/[<>&\u2028\u2029]/g, c => '\\u' + c.charCodeAt(0).toString(16).padStart(4, '0'))
const result = await build({
  root,
  configFile: false,
  envFile: false,
  publicDir: false,
  logLevel: 'error',
  build: {
    write: false,
    cssCodeSplit: false,
    modulePreload: false,
    sourcemap: false,
    rollupOptions: {
      input: resolve(root, 'src/measurement/main.tsx'),
      output: { format: 'iife', inlineDynamicImports: true },
    },
  },
})
const assets = [result].flat().flatMap(bundle => bundle.output)
const script = assets.find(a => a.type === 'chunk')?.code
const css = assets.find(a => a.type === 'asset' && a.fileName.endsWith('.css'))?.source
if (!script || typeof css !== 'string' || assets.length !== 2 || /<\/(?:style|script)/i.test(script + css)) {
  throw Error('离线构建需要一份可内联的脚本和一份样式表')
}
function digest(content) {
  return "'sha256-" + createHash('sha256').update(content).digest('base64') + "'"
}
const policy = [
  "default-src 'none'", "base-uri 'none'", "form-action 'none'", "connect-src 'none'",
  'script-src ' + digest(script), 'style-src ' + digest(css),
].join('; ')
const parts = {
  CSP: '<meta http-equiv="Content-Security-Policy" content="' + policy + '">',
  STYLE: '<style>' + css + '</style>',
  DATA: '<script type="application/json" id="measurement-data">' + json + '</script>',
  SCRIPT: '<script>' + script + '</script>',
}
const template = await readFile(resolve(root, 'measurement.html'), 'utf8')
const html = template.replace(/<!--REPORT-(CSP|STYLE|DATA|SCRIPT)-->/g, (_, slot) => parts[slot])
await mkdir(dirname(resolve(output)), { recursive: true })
await writeFile(output, html)
console.log('已生成单文件离线报告，共 %d 组指标、%d 条分窗记录', data.groups.length, data.rows.length)
