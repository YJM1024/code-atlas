const {chromium}=(()=>{try{return require('playwright-core')}catch{return require('../../web/node_modules/playwright-core')}})()
const fs = require('node:fs'), path = require('node:path'), assert = require('node:assert/strict')
const file=path.join(__dirname,'report.html'), url=require('node:url').pathToFileURL(file).href
const sha=()=>require('node:crypto').createHash('sha256').update(fs.readFileSync(file)).digest('hex')
;(async()=>{
 const browser=await chromium.launch({channel:'chrome',headless:true})
 const report={sha256:sha(),browser:browser.version(),views:[],requests:[],errors:[]}
 try{
  for(const width of [1440,390,320]){
   const p=await browser.newPage({viewport:{width,height:width===1440?960:844},offline:true})
   p.setDefaultTimeout(8000)
   p.on('pageerror',e=>{report.errors.push(e.message);console.error(e.message)})
   p.on('request',r=>{if(/^https?:/.test(r.url()))report.requests.push(r.url())})
   await p.goto(url)
   const capture=async label=>{if(process.env.EVAL_PROOF)await p.screenshot({path:path.join(process.env.EVAL_PROOF,'ca-eval-'+width+'-'+label+'.png')})}
   const menu=async()=>{if(width<931)await p.click('#menu')}
   const page=async id=>{await p.waitForSelector('#paper-'+id+':visible');assert.equal(await p.locator('nav a[aria-current]').getAttribute('href'),'#paper-'+id)}
   await page('README');await capture('start')
   const counts=await p.evaluate(()=>({
     articles:document.querySelectorAll('section').length, nav:document.querySelectorAll('nav a').length,
     links:[...document.querySelectorAll('a[href^="#"]')].filter(a=>!document.getElementById(a.hash.slice(1))).map(a=>a.hash),
     external:document.querySelectorAll('a[href^="https:"]').length, tables:document.querySelectorAll('table').length,
     blank:[...document.querySelectorAll('article')].filter(a=>!a.querySelector('h1')||a.textContent.trim().length<16).length
   }))
   assert.equal(counts.articles,counts.nav);assert.equal(counts.blank,0);assert.deepEqual(counts.links,[])
   await menu();await p.click('nav a[href="#paper-metrics-agents"]');await page('metrics-agents')
   const section=p.locator('#paper-metrics-agents')
   await section.locator('.tools input').fill('A45')
   const n=await section.locator('tbody tr:visible').count();assert.equal(n,1)
   await section.locator('.tools button').click();assert.equal(await section.locator('tbody tr:visible').count(),54)
   await p.fill('#q','对端启动');await p.press('#q','Enter');assert.ok((await p.locator('mark').count())>2);assert.ok(await p.locator('mark.focus').isVisible())
   await p.click('#next');assert.match(await p.innerText('#matches'),/^2\//)
   await p.click('#prev');assert.match(await p.innerText('#matches'),/^1\//)
   await p.fill('#q','XYZ-ABSENT-52327');await p.press('#q','Enter');assert.equal(await p.innerText('#matches'),'0')
   await p.fill('#q','');await p.press('#q','Enter');assert.equal(await p.locator('mark').count(),0)
   await menu();await p.click('nav a[href="#paper-atlas-history"]');await page('atlas-history')
   for (const [i,answer] of ['32 / 40','31 / 36','1 / 4'].entries()){
     await p.locator('#cross button').nth(i).click();assert.ok((await p.innerText('#cross output')).includes(answer))
   }
   await capture('matrix')
   await p.click('#forward');await page('atlas-roadmap');await p.click('#back');await page('atlas-history')
   await menu();await p.click('nav a[href="#paper-README"]');await page('README')
   await p.click('article a[href="#paper-atlas-replay"]:visible');await page('atlas-replay')
   await p.goBack();await page('README')
   const layout=await p.evaluate(async()=>{
    const links=[...document.querySelectorAll('nav a')],bad=[],broken=[],narrow=[]
    for(const a of links){
     history.replaceState(null,'',a.hash);window.dispatchEvent(new HashChangeEvent('hashchange'))
     const s=document.querySelector(a.hash)
     if(!s||s.hidden||s.getBoundingClientRect().width===0||a.getAttribute('aria-current')!=='page')broken.push(a.hash)
     if(document.documentElement.scrollWidth>innerWidth+1||s.getBoundingClientRect().right>innerWidth+1||s.scrollWidth>s.clientWidth+1)bad.push([a.hash,document.documentElement.scrollWidth,s.scrollWidth,s.clientWidth])
     for(const w of s.querySelectorAll('.scroll'))if(w.scrollWidth>w.clientWidth+1){w.scrollLeft=65;if(!w.scrollLeft)narrow.push(a.hash);w.scrollLeft=0}
    }return {bad,broken,narrow,visited:links.length}
   })
   console.log(width,counts,layout);assert.deepEqual(layout.bad,[]);assert.deepEqual(layout.broken,[]);assert.deepEqual(layout.narrow,[])
   report.views.push({width,...counts,...layout,filter:'1/54 → 54/54',search:true,history:true,conditionalRates:true})
   await p.close()
  }
  assert.deepEqual(report.requests,[]);assert.deepEqual(report.errors,[]);assert.equal(sha(),report.sha256)
  fs.writeFileSync(path.join(__dirname,'quality/browser.json'),JSON.stringify(report,null,2)+'\n')
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1})
