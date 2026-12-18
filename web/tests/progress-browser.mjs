// Production bundle with an isolated, in-memory API. No real worker, model or account.
import {chromium} from 'playwright-core'
import assert from 'node:assert/strict'
import {readFile,mkdir} from 'node:fs/promises'
import {join} from 'node:path'

const {ATLAS_ARTIFACTS:out,ATLAS_WEB_DIST:dist='dist'}=process.env
if(out)await mkdir(out,{recursive:true})
const browser=await chromium.launch({channel:process.env.ATLAS_BROWSER||'chrome'})
try{
  for(const width of [1440,390]){
    const page=await browser.newPage({viewport:{width,height:970}})
    page.setDefaultTimeout(15000)
    const errors=[],actions=[]
    page.on('pageerror',e=>errors.push(e.message))
    const design={entry:'demo/app',question:'下游异常如何返回到调用方？',columns:[],maxTasks:12,group:'调用路径'}
    const env={id:'env',name:'测试环境',revision:1,repos:[{id:'demo/app'},{id:'demo/library'}]}
    const task={id:'t1',questionId:'q1',repo:'demo/app',commit:'f'.repeat(40),stage:'done',direction:'入口',entry:'handler',operation:'分析完成',calls:6,maxCalls:16,turns:3,elapsedMs:15800,bytes:3411,tokens:1542,cost:0.01238,budgetUSD:0.08,operations:['files','search','read','callers','read','read']}
    const second={...task,id:'t2',repo:'demo/library',direction:'下游',entry:'parse',stage:'verifying',operation:'核验本次读取',calls:2,operations:['search','read'],tokens:null,cost:null}
    const run={id:'r',attempt:1,started:'2026-12-17T15:00:00Z',env,status:'running',message:'正在分析跨仓调用',taskReports:[task,second]}
    const s={id:'s',name:'调用路径核查',stage:5,design,run,revision:1,version:1,env:'env',attempts:[],nodes:[{id:'n',stage:5,version:1,design}],published:[],versions:{1:'active'},facts:[],approvals:[],comments:[]}
    const state={analysisMode:'sdk',seq:1,envs:[env],events:[],denied:[],scenarios:[s]}
    await page.route('**/*',async route=>{
      const req=route.request(), url=new URL(req.url())
      if(url.origin!=='https://ui.invalid'){errors.push('external request');return route.abort()}
      if(url.pathname==='/api/action'){
        const {op,scenario,revision}=req.postDataJSON()
        actions.push(op)
        if(scenario!==s.id||revision!==s.revision)errors.push('invalid action context')
        if(op==='pause'){
          run.status='paused';run.message='输入已保留';second.stage='cancelled'
        }else if(op==='resume'||op==='retry'){
          s.attempts.push(structuredClone(run))
          run.status='running';run.attempt++;run.taskReports=[];run.message='从固定输入恢复'
        }else errors.push('unexpected operation')
        state.seq++;s.revision++
        return route.fulfill({json:{state}})
      }
      if(url.pathname==='/api/state')return route.fulfill({json:state})
      if(url.pathname==='/')return route.fulfill({path:join(dist,'index.html')})
      if(/^\/assets\/[\w-]+\.(js|css)$/.test(url.pathname))return route.fulfill({body:await readFile(join(dist,url.pathname)),contentType:url.pathname.endsWith('.js')?'text/javascript':'text/css'})
      return route.fulfill({status:404})
    })
    const button=name=>page.getByRole('button',{name,exact:true})
    const capture=async name=>{
      assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),'overflow '+name)
      if(out)await page.screenshot({path:join(out,'task-'+width+'-'+name+'.png'),fullPage:true})
    }
    await page.goto('https://ui.invalid/#/work/s')
    await page.getByText('估算费用 未知',{exact:true}).waitFor()
    await button('执行中 1').click()
    await page.locator('.task summary').click()
    await page.getByText('2 · read',{exact:true}).waitFor()
    await capture('progress')
    await button('取消本次执行').click()
    assert.deepEqual(actions,[])
    await button('确认取消本次执行').click()
    await button('继续执行').click()
    await page.getByText('第 2 次尝试',{exact:true}).waitFor()
    Object.assign(run,{status:'failed',message:'下游任务需要介入',taskReports:[task,{...second,stage:'blocked',code:'LIMIT',message:'工具用量达到上限',operation:'等待核查'}]})
    state.seq++;s.revision++
    await button('刷新').click()
    await button('需介入 1').click()
    await page.getByText('LIMIT 工具用量达到上限').waitFor()
    await capture('blocked')
    await button('重试运行').click()
    await page.getByText('第 3 次尝试',{exact:true}).waitFor()
    await page.getByText('此前尝试 · 2').click()
    await page.getByText('LIMIT 工具用量达到上限').waitFor()
    state.denied.push('demo/app');state.seq++
    await button('刷新').click()
    await page.getByText(/仓库权限已变化/).waitFor()
    assert.equal(await page.locator('.task').count(),0)
    assert.deepEqual(actions,['pause','resume','retry'])
    assert.deepEqual(errors,[])
    console.log(width,'进度、工具轨迹、用量未知、介入、取消与恢复、重试历史、撤权隐藏通过')
    await page.close()
  }
}finally{await browser.close()}
