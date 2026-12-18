// Read-only M35 review walks. New synthetic states; no service, model or approval.
import {chromium} from 'playwright-core'
import assert from 'node:assert/strict'
import {readFile,mkdir,writeFile} from 'node:fs/promises'
import {join} from 'node:path'
import {performance} from 'node:perf_hooks'

const dist=process.env.ATLAS_WEB_DIST||'node_modules/.atlas-m36-ui'
const out=process.env.ATLAS_ARTIFACTS||'/private/tmp/atlas-m36/insight'
await mkdir(out,{recursive:true})
const repo='layout/renderer',commit='ab'.repeat(20)
function workspace(which){
  const conflict=which==='conflict',missing=which==='missing',newer=which==='new'
  const hash=newer?'cd'.repeat(20):commit
  const design={entry:repo,question:'空页面是否也会写入缓存？',columns:[],maxTasks:6,group:'文档渲染'}
  const env={id:'test-env',name:'离线模拟环境',revision:1,repos:[{id:repo,commit:hash,url:''}]}
  const summary=conflict?'所有页面都会写入缓存。':missing?'外部插件是否写入缓存仍需补查。':'仅非空页面调用写入函数。'
  const proof={id:'ev-write',title:'写入条件',detail:'空页面提前返回，写入位于条件之后。',sources:['src-branch']}
  const src={id:'src-branch',entry:'renderPage',repo,commit:hash,steps:[{id:'read-a',file:'page.go',line:18,end:24,kind:'read',detail:'检查提前返回和写入顺序。'}]}
  const edge={repo,from:'Render',to:'Write',kind:'call',status:'resolved',file:'page.go',line:23,targetFile:'cache.go',targetLine:11}
  const insight={
    indexes:[{repo,commit:hash,files:8,parsed:3,reused:5,removed:2,comparable:!missing,previous:!missing?'ac'.repeat(20):undefined,partial:1,symbols:21,edges:3}],
    relations:[newer?{...edge,from:'Preview',file:'preview.go',line:49}:edge,
      {...edge,status:'candidate',from:'Start',to:'Register',kind:'dependency',file:'setup.go',targetFile:'plugin.go',targetLine:2},
      {repo,status:'unresolved',from:'Invoke',to:'DynamicHandler',kind:'call',file:'plugin.go',line:8}],
    checks:[{repo,state:'checked',code:'range',detail:'已核对读取范围。'},
      {repo,state:'review',code:'dynamic',detail:'插件的实际绑定仍需复核。'},
      {repo,state:conflict||missing?'blocked':'checked',code:'write-path',detail:conflict?'无条件写入与提前返回冲突。':missing?'缺少插件执行位置。':'已定位写入条件。',evidence:missing?'missing-ref':proof.id}]
  }
  const result={summary,engine:'fixture',summaryEvidence:missing?'':proof.id,evidence:missing?[]:[proof],sources:missing?[]:[src],columns:[],rows:[],tasks:[],unknowns:[],insight:which==='legacy'?undefined:insight}
  const fact={id:'f',digest:hash,version:1,design,env,result,conclusions:[{id:'C1',title:design.question,result}],issues:[],base:'',
    run:{id:'local',attempt:1},requirements:[],
    versions:missing?{'conclusion:C1':1}:{'conclusion:C1':1,'evidence:ev-write':1,'source:src-branch':1},
    refs:{'conclusion:C1':{'evidence:ev-write':1},'evidence:ev-write':{'source:src-branch':1}}}
  if(which==='denied')Object.assign(fact,{digest:'',versions:null,result:{},conclusions:[],refs:null})
  const s={name:'缓存条件复核',id:'s',version:1,revision:1,stage:6,env:env.id,design,baseline:'',
    nodes:[{id:'n',stage:6,version:1,design}],published:[],versions:{1:'active'},
    candidate:fact.id,comments:[],facts:[fact],approvals:[],attempts:[]}
  return {seq:1,envs:[env],events:[],denied:which==='denied'?[repo]:[],scenarios:[s]}
}
const browser=await chromium.launch({channel:process.env.ATLAS_BROWSER||'chrome'})
const log=[]
try{
  for(const width of [1440,390]){
    const page=await browser.newPage({viewport:{width,height:940},serviceWorkers:'block'})
    page.setDefaultTimeout(6000)
    const errors=[]
    let state
    page.on('pageerror',err=>errors.push(err.message))
    await page.route('**/*',async route=>{
      const request=route.request(),url=new URL(request.url())
      if(url.origin!=='https://ui.invalid'||request.method()!=='GET'){errors.push('external or write request');return route.abort()}
      if(url.pathname==='/api/state')return route.fulfill({json:state})
      if(url.pathname==='/')return route.fulfill({path:join(dist,'index.html')})
      if(/^\/assets\/[\w-]+\.(js|css)$/.test(url.pathname))return route.fulfill({body:await readFile(join(dist,url.pathname)),contentType:url.pathname.endsWith('.js')?'text/javascript':'text/css'})
      return route.fulfill({status:404})
    })
    const view=page.locator('details.insight')
    const shot=async name=>{
      assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),name+' page overflow')
      assert.ok(await view.evaluateAll(v=>v.every(el=>el.scrollWidth<=el.clientWidth+1)),name+' panel overflow')
      await page.screenshot({path:join(out,width+'-'+name+'.png'),fullPage:true})
    }
    for(const which of ['normal','conflict','missing','legacy','refresh']){
      const start=performance.now()
      state=workspace(which)
      await page.goto('https://ui.invalid/?case='+which+'#/work/s')
      const approve=page.getByRole('button',{name:'审批并发布'})
      await approve.waitFor()
      if(which==='legacy'){
        assert.equal(await view.count(),0)
        await page.getByText('仅非空页面调用写入函数。',{exact:true}).first().waitFor()
      }else{
        const toggle=view.locator('summary').first()
        await toggle.focus()
        await page.keyboard.press('Enter')
        await view.getByText('插件的实际绑定仍需复核。').waitFor()
        assert.match(await toggle.innerText(),/分析依据与待核/)
        assert.match(await view.innerText(),/复用\s*5/)
        assert.match(await view.innerText(),/降级\s*1/)
        assert.match(await view.innerText(),which==='missing'?/无可比基线/:/比较基线/)
        await view.locator('summary').filter({hasText:'Render'}).click()
        await view.getByText('cache.go:11',{exact:true}).waitFor()
        await view.getByText('page.go:23',{exact:true}).waitFor()
        await view.locator('summary').filter({hasText:'Start'}).filter({hasText:'候选'}).waitFor()
        await view.locator('summary').filter({hasText:'Invoke'}).filter({hasText:'未解析'}).click()
        await view.getByText('位置未知',{exact:true}).first().waitFor()
        const filter=view.getByLabel('关系状态')
        await filter.selectOption('candidate')
        assert.equal(await view.locator('details.insight-edge').count(),1)
        await view.locator('summary').filter({hasText:'Start'}).waitFor()
        await filter.selectOption('')
        await view.locator('summary').filter({hasText:'Render'}).click()
        if(which==='conflict'||which==='missing')assert.equal(await approve.isDisabled(),true)
        if(which==='normal'||which==='conflict'){
          if(which==='conflict')await view.getByText('无条件写入与提前返回冲突。').waitFor()
          await shot(which)
          await view.getByRole('link',{name:/ev-write/}).click()
          const last=page.locator('.pane:last-child')
          await last.getByText('空页面提前返回，写入位于条件之后。').waitFor()
          await last.getByRole('link',{name:/查看来源/}).click()
          await last.locator('.entity').first().click()
          await last.getByText('page.go#L18–L24',{exact:true}).waitFor()
          await last.getByText(commit,{exact:true}).waitFor()
          await shot(which+'-source')
        }else if(which==='missing'){
          await view.getByText(/证据不可用/).waitFor()
          assert.equal(await view.getByRole('link').count(),0)
          await shot(which)
        }else{
          state=workspace('new');state.seq=2
          await page.getByRole('button',{name:'刷新'}).click()
          await view.locator('summary').filter({hasText:'Preview'}).waitFor()
          assert.doesNotMatch(await view.innerText(),/Render/)
          state=workspace('denied');state.seq=3
          await page.getByRole('button',{name:'刷新'}).click()
          await page.getByText(/当前身份缺少来源权限/).waitFor()
          assert.equal(await view.count(),0)
          assert.equal(await approve.count(),0)
          assert.equal(await page.getByRole('button',{name:'导出事实 JSON'}).count(),0)
        }
      }
      assert.deepEqual(errors,[])
      const entry={width,which,ms:Math.round(performance.now()-start),status:'pass'}
      log.push(entry);console.log(JSON.stringify(entry))
    }
    await page.close()
  }
}finally{
  await writeFile(join(out,'walks.json'),JSON.stringify({browser:browser.version(),log},null,2))
  await browser.close()
}
