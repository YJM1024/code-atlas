// Isolated, ephemeral workspace only. Never attach to a running service or read its credentials.
import {createHash} from 'node:crypto'
import {chromium} from 'playwright-core'
import {spawn,execFileSync} from 'node:child_process'
import assert from 'node:assert/strict'
import {createInterface} from 'node:readline'
import {copyFile,mkdir,rename, mkdtemp, readFile,rm} from 'node:fs/promises'
import {join,resolve} from 'node:path'
import {tmpdir} from 'node:os'
import {once} from 'node:events'
const {ATLAS_BIN,ATLAS_ARTIFACTS}=process.env
const injected=process.env.ATLAS_TEST_ANALYZER==='fixture'
const mock=process.env.ATLAS_TEST_ANALYZER==='mock-worker'
const mode=mock?'mock-worker':injected?'injected':'static'
console.log('test mode',mode)
assert(ATLAS_BIN,'请提供 ATLAS_BIN 以便本地离线验证')
if(ATLAS_ARTIFACTS)await mkdir(ATLAS_ARTIFACTS,{recursive:true})
const dir=await mkdtemp(join(tmpdir(),'atlas-ui-'))
const token=crypto.randomUUID()
const repos=mock?['edge']:['edge','core']
const fixtures=join(dir,'fixtures')
const question='inspect_sample 的分支、异常和返回是什么？'
const hints='inspect_sample'
for(const name of repos){
  const root=join(fixtures,'github.com','local',name)
  await mkdir(root,{recursive:true})
  const git=(...args)=>execFileSync('git',['-C',root,'-c','user.name=Test','-c','user.email=test@example.invalid','-c','commit.gpgSign=false','-c','core.hooksPath=/dev/null',...args])
  git('init','-q','-b','main')
  await copyFile(resolve('../internal/analysis/testdata/routes.py'),join(root,'routes.py'))
  git('remote','add','origin','https://github.com/local/'+name+'.git')
  git('add','routes.py')
  git('commit','-qm','isolated test fixture')
  if(process.env.ATLAS_TEST_BARE==='1'){
    const temp=join(dir,'work-'+name)
    await rename(root,temp)
    await rename(join(temp,'.git'),root)
    git('config','core.bare','true')
    console.log('fixture mirror: bare')
  }
}
const binary=join(dir,process.platform==='win32'?'atlas.exe':'atlas')
await copyFile(resolve(ATLAS_BIN),binary)
console.log('atlas sha256',createHash('sha256').update(await readFile(binary)).digest('hex'))
const sdkArgs=[]
if(mock){
  const worker=join(dir,'mock_worker.py')
  await copyFile(resolve('tests/testdata/mock_worker.py'),worker)
  await copyFile(resolve('../scripts/sdk/syntax.py'),join(dir,'syntax.py'))
  sdkArgs.push('-sdk','-sdk-python',resolve(process.env.ATLAS_TEST_PYTHON),'-sdk-worker',worker,
    '-sdk-tools','32','-sdk-task-usd','0.2','-sdk-run-usd','0.4')
}
const proc=spawn(binary,['serve','-addr','127.0.0.1:0','-data',dir,'-web',resolve(process.env.ATLAS_WEB_DIST||'dist'),...sdkArgs],{env:{...(mock?{OPENAI_API_KEY:'ui-test-fake'}:{}),PATH:process.env.PATH,HOME:dir,TMPDIR:tmpdir(),ATLAS_MIRRORS:fixtures,ATLAS_TOKEN:token,ATLAS_INPUTS:''}})
const done=once(proc,'exit')
let browser
try{
  const logs=createInterface({input:proc.stderr})
  const [message]=await Promise.race([once(logs,'line'),done])
  const url=message?.match(/http:\/\/127\.0\.0\.1:\d+/)?.[0]
  assert(url,'服务启动失败 '+message)
  const owner=injected||mock?'':(await readFile(join(dir,'owner.key'),'utf8')).trim()
  browser=await chromium.launch({channel:process.env.ATLAS_BROWSER||'chrome'})
  console.log(process.env.ATLAS_BROWSER||'chrome',browser.version())
  const errors=[]
  for(const [size,width,height] of [['desktop',1440,960],['mobile',390,844]]){
    if((injected||mock)&&size==='mobile')break
    const p=await browser.newPage({viewport:{width,height}})
    p.on('pageerror',e=>errors.push(e.message))
    p.setDefaultTimeout(15000)
    const button=name=>p.getByRole('button',{name,exact:true})
    const click=name=>button(name).click()
    const last=()=>p.locator('.pane:last-child')
    const capture=async name=>{
      assert.equal(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true,'页面溢出 '+name)
      const separate=await p.locator('.crumbs a:not([aria-label])').evaluateAll(nodes=>nodes.every((el,i)=>!i||el.getBoundingClientRect().left>=nodes[i-1].getBoundingClientRect().right))
      assert.ok(separate,'面包屑重叠 '+name)
      if(ATLAS_ARTIFACTS)await p.screenshot({path:join(ATLAS_ARTIFACTS,size+'-'+name+'.png'),fullPage:true})
    }
    try{
      await p.goto(url)
      const login=async()=>{
        await p.getByLabel('工作区访问令牌').fill(token)
        await click('连接工作区')
      }
      await login()
      await click('运行状态')
      await p.getByText('服务正常').waitFor()
      await click('关闭')
      if(size==='desktop'){
        await button('配置首个环境').waitFor()
        assert.deepEqual(await p.locator('.illustration b').allTextContents(),['需求','结论','证据','来源'])
        assert.equal(await p.locator('.illustration svg').count(),3)
        await capture('empty')
        await click('配置首个环境')
        await p.getByLabel('环境 ID').fill('sandbox')
        await p.getByLabel('名称',{exact:true}).fill('HTTP Services')
        for(const [i,name] of repos.entries()){
          if(i)await click('添加仓库')
          await p.getByLabel('仓库 ID',{exact:true}).nth(i).fill('local/'+name)
          await p.getByLabel('仓库 HTTPS 地址').nth(i).fill('https://github.com/local/'+name)
        }
        await capture('environments')
        await click('保存环境')
      }
      await button('新建场景').waitFor()
      await capture('overview')
      await button('新建场景').focus()
      await p.keyboard.press('Enter')
      await p.getByLabel('场景名称').fill('HTTP 接口 · '+size)
      await p.getByLabel('需求分组').fill('系统/接口')
      await p.getByLabel('业务问题').fill(question)
      await p.getByLabel('检索线索').fill(hints)
      await p.getByLabel('配置前提').fill('mode=default')
      if(!mock){
        await click('追加问题')
        await p.getByLabel('业务问题').last().fill(question+' in core')
        await p.getByLabel('检索线索').last().fill(hints)
        await p.getByLabel('起始仓库').last().selectOption('local/core')
      }
      await capture('create')
      await click('创建并进入工作台')
      await click('确认需求，进入试点')
      if(injected||mock){
        await p.getByText('当前服务 · Agents SDK').waitFor()
        await click('采纳当前设计')
        await click('确认设计，创建工作流')
        await click('开始事实生产')
        await p.locator('.task summary').first().click()
        await p.locator('.tool-list code').filter({hasText:/· read$/}).first().waitFor()
        await p.getByText('运行预算上限 $0.40',{exact:true}).waitFor()
        await capture('sdk-running')
        if(injected){
          await click('取消本次执行')
          await click('确认取消本次执行')
          await click('继续执行')
          await button('重试运行').waitFor({timeout:30000})
          await click('需介入 1')
          await p.locator('.task-error').first().waitFor()
          await capture('sdk-failure')
          await click('重试运行')
        }
        await button('前往人工审阅').waitFor({timeout:30000})
        await p.getByText(injected?'结构检查未通过':'结构检查通过',{exact:true}).waitFor()
        if(injected)await p.getByText(/存在未解决的分析缺口/).first().waitFor()
        if(mock){
          await p.getByText('Token 330',{exact:true}).waitFor()
          await p.getByText('估算费用 $0.0017',{exact:true}).waitFor()
        }
        const checks=p.locator('.review-item input[type=checkbox]')
        assert.ok(await checks.count()>=4)
        assert.equal(await p.locator('.review-item input:checked').count(),0)
        assert.ok(await button('审批并发布').isDisabled())
        if(injected)await p.getByText('此前尝试 · 2').click()
        await capture('sdk-candidate')
        await p.setViewportSize({width:390,height:844})
        await click('前往人工审阅')
        await capture('sdk-narrow')
        assert.deepEqual(errors,[])
        if(mock){
          const download=p.waitForEvent('download')
          await click('导出事实 JSON')
          const f=JSON.parse(await readFile(await (await download).path(),'utf8'))
          assert.equal(f.run.taskReports[0].calls,1)
          assert.equal(f.run.taskReports[0].tokens,330)
          assert.ok(f.run.taskReports[0].operations.includes('read'))
          const step=f.result.sources[0].steps[0]
          assert.equal(step.readId,'r1')
          assert.equal(step.file,'routes.py')
          assert.match(step.digest,/^(sha256:)?[0-9a-f]{64}$/)
          assert.ok(f.result.reviewRequired)
          console.log('真实 CLI/SDK Client + 离线伪 Python Worker，读取回执与候选导出通过。模拟用量 330 Token、估价 0.0017 美元，无模型请求，无人工勾选。')
        }else console.log('内置测试 Analyzer · Go Store + 调度 + 浏览器：读取进度、取消、继续、失败、重试、候选证据和未勾选审批拦截；未运行模型或 Python Worker。')
        continue
      }
      await click('生成预览')
      await button('采纳草案 1').waitFor()
      const options=p.locator('fieldset').filter({has:p.locator('legend',{hasText:'主问题输出列'})})
      await options.getByRole('checkbox').first().check()
      await p.getByLabel('配置前提').fill('mode=alternate')
      await click('生成预览')
      await button('采纳草案 2').waitFor()
      await click('采纳草案 1')
      await button('确认设计，创建工作流').waitFor()
      assert.equal(await p.getByLabel('配置前提').inputValue(),'mode=default')
      await click('确认设计，创建工作流')
      await click('开始事实生产')
      await button('审批并发布').waitFor({timeout:90000})
      await p.getByText('结构检查通过',{exact:true}).waitFor()
      assert.equal(await p.locator('.review-item').count(),0,'静态样本不应进入模型逐项核对')
      await capture('review')
      assert.equal(await button('审批并发布').isEnabled(),true)
      const downloading=p.waitForEvent('download')
      await click('导出事实 JSON')
      const file=await downloading
      const fact=JSON.parse(await readFile(await file.path(),'utf8'))
      assert.equal(fact.conclusions.length,2)
      assert.equal(fact.env.repos.length,2)
      assert.ok(fact.conclusions.every(c=>c.result.columns.some(col=>col.id==='flow')))
      assert.ok(fact.conclusions.every(c=>c.result.sources.some(src=>src.entry.includes(hints)&&src.steps.some(step=>step.kind==='raise'))))
      await click('审批并发布')
      await p.getByLabel('负责人密钥').fill('invalid-test-key')
      await click('批准并发布')
      await p.getByRole('dialog').getByRole('alert').waitFor()
      await p.getByLabel('负责人密钥').fill(owner)
      await click('批准并发布')
      await button('发起需求变更').waitFor()
      console.log(size,'新建、试点比较、结构检查、无权限拒绝和临时工作区审批通过')
      await p.getByText('正式事实',{exact:false}).first().click()
      await last().locator('.entity').first().click()
      for(let depth=0;depth<8;depth++){
        await last().locator('a.primary').waitFor()
        const label=await last().locator('a.primary').innerText()
        await last().locator('a.primary').click()
        if(label.includes('查看结论')){
          await last().locator('.entity').first().waitFor()
          assert.equal(await last().locator('.entity').count(),1)
          await last().locator('.entity').filter({hasText:'C-q2'}).click()
          break
        }
        const items=last().locator('.entity')
        await items.first().waitFor()
        if(await items.count()===2)await items.filter({hasText:'R-q2'}).click()
        else await items.first().click()
      }
      const extra=fact.conclusions.find(c=>c.id==='C-q2')
      await last().getByText('摘要依据 · '+extra.result.summaryEvidence).click()
      await last().locator('.entity').filter({hasText:extra.result.summaryEvidence}).first().waitFor()
      await p.getByLabel('返回上一栏').click()
      const cell=()=>last().locator('tbody td button:has(small)').first()
      await cell().click()
      await last().locator('.entity').first().waitFor()
      await capture('evidence')
      await last().locator('.entity').first().click()
      await last().getByText(/查看来源/).click()
      await last().locator('.entity').first().click()
      await last().locator('.step').first().waitFor()
      assert.match(await last().locator('.step a[target="_blank"]').first().getAttribute('href'),/\/blob\/[a-f0-9]{40}\//)
      await capture('source')
      await p.reload()
      await login()
      await last().locator('.step').first().waitFor()
      await p.locator('.crumbs a').filter({hasText:'C-q2'}).first().click()
      assert.equal(await cell().getAttribute('aria-pressed'),'true')
      const history=last().locator('details').filter({hasText:'双向引用与版本历史'})
      await history.locator('summary').first().click()
      await history.getByText('引用此版本',{exact:true}).waitFor()
      await history.locator('a.ref').first().waitFor()
      await history.getByText('版本演变 · 1 版',{exact:true}).waitFor()
      assert.equal(await history.locator('.versions a').first().innerText(),'v1.0')
      await history.getByText('引用版本树').click()
      await history.locator('.lineage ul a').first().waitFor()
      await capture('versions')
      await history.locator('summary').first().click()
      await last().locator('summary').filter({hasText:'评论'}).click()
      await last().locator('textarea').fill('核对异常分支')
      await click('添加评论')
      await last().getByText('核对异常分支',{exact:true}).waitFor()
      await click('解决')
      await last().getByText(/已解决/).waitFor()
      for(const verb of ['撤销','恢复']){
        await click('代码环境')
        await button(verb+'权限').first().click()
        await p.getByLabel('负责人密钥').fill(owner)
        await click('确认'+verb+'权限')
        await button('保存环境').waitFor()
        await click('关闭')
        if(verb==='撤销'){
          await last().getByText(/访问权限已变化/).waitFor()
          assert.equal(await button('导出事实 JSON').count(),0)
          await capture('denied')
        }else await cell().waitFor()
      }
      console.log(size,'嵌套需求、追加结论、动态单元格、引用、源码、深链与选区评论通过')
      await p.getByRole('link',{name:'场景工作台'}).click()
      await click('立即检查')
      await p.getByRole('link',{name:'监控中心'}).click()
      // Desktop history remains visible during the subsequent narrow-screen run.
      const currentCheck=p.locator('section.box').filter({has:p.getByText('HTTP 接口 · '+size,{exact:true})})
      await currentCheck.getByText('无变化',{exact:true}).first().waitFor({timeout:60000})
      await capture('monitor')
      await p.getByRole('link',{name:'场景工作台'}).click()
      await click('发起需求变更')
      await p.getByLabel('原因').fill('补充条件')
      await click('确认发起需求变更')
      await click('确认需求，进入试点')
      await click('退回阶段')
      await p.getByLabel('原因').fill('核对问题')
      await click('确认退回阶段')
      await p.getByRole('link',{name:'N03'}).click()
      await p.getByText('历史节点 · 只读').waitFor()
      assert.equal(await button('退回阶段').count(),0)
      await capture('history')
      await p.getByRole('link',{name:'场景总览'}).click()
      await p.getByLabel('版本状态').selectOption('abandoned')
      assert.equal(await p.locator('a.version .badge.active').count(),0)
      await p.locator('a.version .badge.abandoned').first().waitFor()
      console.log(size,'监控、需求变更、退回、只读回看与废弃版本筛选通过')
      await p.getByRole('link',{name:'场景工作台'}).click()
      await p.getByLabel('配置前提').fill('mode=changed')
      await click('确认需求，进入试点')
      await click('采纳当前设计')
      await click('确认设计，创建工作流')
      await click('开始事实生产')
      await button('审批并发布').waitFor({timeout:90000})
      await p.getByText('候选事实',{exact:false}).first().click()
      await p.getByRole('link',{name:'结论',exact:true}).click()
      await click('候选')
      await last().locator('.entity').filter({hasText:'C-q2'}).filter({hasText:size}).click()
      await history.locator('summary').first().click()
      await history.getByText('版本演变 · 2 版',{exact:true}).waitFor()
      await history.locator('del').filter({hasText:'mode=default'}).waitFor()
      await history.locator('ins').filter({hasText:'mode=changed'}).waitFor()
      await history.locator('ins').filter({hasText:'mode=changed'}).scrollIntoViewIfNeeded()
      await capture('diff')
      console.log(size,'二次生产、版本比较通过')
      assert.deepEqual(errors,[])
    }catch(e){
      console.error(errors,(await p.locator('body').innerText()).slice(-800))
      if(ATLAS_ARTIFACTS)await p.screenshot({path:join(ATLAS_ARTIFACTS,size+'-failure.png')})
      throw e
    }finally{await p.close()}
  }
}finally{
  await browser?.close()
  proc.kill('SIGTERM')
  await done
  await rm(dir,{recursive:true,force:true})
}
