// Read-only UI fixture. No service, credentials, review interactions or approvals.
import {chromium} from 'playwright-core'
import assert from 'node:assert/strict'
import {readFile,mkdir} from 'node:fs/promises'
import {join} from 'node:path'

const proof={id:'ref-1',title:'入口分支',detail:'仅当调用参数满足条件时返回结果。',sources:[]}
const result={
  reviewRequired:true,engine:'test',summary:'返回结果',summaryEvidence:proof.id,
  evidence:[proof],rows:[{id:'row-one',cells:{first:'正常返回'}}],
  columns:[{id:'first',title:'返回路径',evidence:[proof.id]}],tasks:[],unknowns:[],sources:[]
}
const design={entry:'demo/app',question:'函数在什么条件下返回？',columns:[],maxTasks:32,group:'测试'}
const env={id:'env',name:'界面测试环境',repos:[],revision:1}
const fact={
  id:'test-candidate',digest:'fixture',version:1,design,env,result,issues:[],versions:{},base:'',
  conclusions:[{id:'C1',title:design.question,result}],
  reviewItems:[
    {id:'item-1',claim:'C1',text:result.summary,evidence:[proof.id]},
    {id:'item-2',claim:'C1',text:'返回路径 · 正常返回',evidence:[proof.id]},
  ],
  run:{attempt:1}
}
const state={seq:1,envs:[env],events:[],denied:[],scenarios:[{
  name:'模型核对界面测试',id:'s',version:1,revision:1,stage:6,env:env.id,design,baseline:'',
  nodes:[{id:'n',stage:6,version:1,design}],published:[],versions:{1:'active'},
  candidate:fact.id,comments:[],facts:[fact],approvals:[]
}]}
const out=process.env.ATLAS_ARTIFACTS
const dist=process.env.ATLAS_WEB_DIST||'dist'
if(out)await mkdir(out,{recursive:true})
const browser=await chromium.launch({channel:process.env.ATLAS_BROWSER||'chrome'})
try{
  for(const width of [1440,390]){
    const page=await browser.newPage({viewport:{width,height:900}})
    page.setDefaultTimeout(15000)
    const errors=[]
    page.on('pageerror',err=>errors.push(err.message))
    await page.route('**/*',async route=>{
      const request=route.request()
      const url=new URL(request.url())
      if(url.origin!=='https://ui.invalid'||request.method()!=='GET'){
        errors.push('unexpected request')
        return route.abort()
      }
      if(url.pathname==='/api/state')return route.fulfill({json:state})
      if(url.pathname==='/')return route.fulfill({path:join(dist,'index.html')})
      if(/^\/assets\/[\w-]+\.(js|css)$/.test(url.pathname)){
        return route.fulfill({body:await readFile(join(dist,url.pathname)),contentType:url.pathname.endsWith('.js')?'text/javascript':'text/css'})
      }
      return route.fulfill({status:404})
    })
    await page.goto('https://ui.invalid/#/work/s')
    await page.getByRole('button',{name:'前往人工审阅'}).click()
    const list=page.getByRole('region',{name:'模型判断核对清单'})
    await list.waitFor()
    assert.equal(await list.getByRole('checkbox').count(),2)
    assert.equal(await list.locator('input:checked').count(),0)
    assert.equal(await list.getByText(proof.detail).count(),2)
    assert.equal(await page.getByRole('button',{name:'审批并发布'}).isDisabled(),true)
    assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true)
    await page.getByRole('button',{name:'审批并发布'}).scrollIntoViewIfNeeded()
    if(out)await page.screenshot({path:join(out,'review-fixture-'+width+'.png')})
    assert.deepEqual(errors,[])
    console.log(width,'模型清单界面样例，默认未勾选，审批禁用，无写请求')
    await page.close()
  }
}finally{await browser.close()}
