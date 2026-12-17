const {chromium}=(()=>{try{return require("playwright-core")}catch{return require("../../web/node_modules/playwright-core")}})();
const assert=require("node:assert/strict"),fs=require('node:fs'),path=require("node:path"),crypto=require('node:crypto');
const uri=path.join(__dirname,'report.html'),url=require("node:url").pathToFileURL(uri).href;
(async()=>{
 const browser=await chromium.launch({channel:'chrome',headless:true});
 const errors=[],http=[],views=[];
 try{
  for(const [name,width,height] of [['desktop',1440,960],['mobile',390,844]]){
   const page=await browser.newPage({offline:true,viewport:{width,height}});page.setDefaultTimeout(15000);
   page.on('pageerror',e=>errors.push(e.message));page.on('request',r=>{if(/^https?:/.test(r.url()))http.push(r.url())});
   await page.goto(url);
   const shot=async key=>{if(process.env.ATLAS_PROOF)await page.screenshot({path:path.join(process.env.ATLAS_PROOF,name+key+'.png')})};
   const stats=await page.evaluate(()=>({w:document.documentElement.scrollWidth,sections:document.querySelectorAll('article section').length,nav:document.querySelectorAll('nav a').length,
    absent:[...document.querySelectorAll('nav a')].filter(a=>!document.getElementById(a.hash.slice(1))).length,wide:[...document.querySelectorAll('article section')].filter(s=>s.getBoundingClientRect().right>innerWidth+1).length,diagrams:document.querySelectorAll('article .flow').length,tableCount:document.querySelectorAll('article table').length}));
   console.log(name,stats);assert.equal(stats.sections,195);assert.equal(stats.nav,195);assert.equal(stats.absent,0);assert.equal(stats.wide,0);assert(stats.w<=width);
   await shot('-start');
   const menu=async()=>{if(width<881&&!await page.locator('body.open').count())await page.click('#menu')};
   const see=async id=>{await page.waitForFunction(k=>document.querySelector('nav [aria-current]')?.hash==='#'+k,id);let pos=await page.locator('#'+id).boundingBox();assert(pos.y>=50&&pos.y<=112,id+JSON.stringify(pos))};
   await menu();await page.click('#quick');await see('projects-00');await menu();
   await page.selectOption('#domain','11');await page.selectOption('#level','S');await page.selectOption('#type','开发工具');await page.fill('#project','GitNexus');
   assert.equal(await page.textContent('#total'),'1 项');assert.equal(await page.locator('#projects-00 tbody tr:visible').count(),1);await shot('-filter');await page.click('nav a[href="#P001"]');await see('P001');await shot('-project');
   await menu();console.log('before reset',await page.locator('#P001').boundingBox());await see('P001');await page.click('#reset');assert.equal(await page.textContent('#total'),'145 项');assert.equal(await page.locator('#projects-00 tbody tr:visible').count(),145);
   console.log('after reset',await page.evaluate(()=>[location.hash,document.querySelector('nav [aria-current]')?.hash,document.querySelector('#P001').getBoundingClientRect().top,scrollY]));
   await see('P001');
   await page.click('.quick a[href="#atlas-02"]');await see('atlas-02');
   await page.click('#atlas-02 th:first-child');assert.equal(await page.getAttribute('#atlas-02 th:first-child','aria-sort'),'ascending');
   await page.click('#atlas-02 th:first-child');assert.equal(await page.getAttribute('#atlas-02 th:first-child','aria-sort'),'descending');
   assert.equal(await page.locator('#atlas-02 tbody tr').count(),17);
   await shot('-decision');
   await page.fill('#q','授权记录');await page.press('#q','Enter');assert.equal(await page.textContent('article mark'),'授权记录');
   await page.click('#next');assert.match(await page.textContent('#matches'),/^2\//);
   await page.click('#prev');assert.match(await page.textContent('#matches'),/^1\//);
   await page.fill('#q','');await page.press('#q','Enter');assert.equal(await page.locator('article mark').count(),0);
   await menu();await page.click('nav a[href="#industry-01"]');await see('industry-01');
   const diagram=page.locator('#industry-01 .flow');
   await diagram.scrollIntoViewIfNeeded();
   console.log('diagram',await diagram.boundingBox(),'visible',await diagram.isVisible(),'errors',errors);
   await diagram.click();assert(await page.locator('dialog').isVisible());await shot('-diagram');await page.click('#close');
   await menu();await page.click('.quick a[href="#acceptance"]');await see('acceptance');
   const ok=await page.evaluate(async()=>{let count=0;for(let a of document.querySelectorAll('nav a')){let node=document.getElementById(a.hash.slice(1));node.scrollIntoView();let top=node.getBoundingClientRect().top;if(top>=50&&top<=113)count++}return count});
   assert.equal(ok,195);await page.emulateMedia({media:'print'});assert.equal(await page.locator('article section:visible').count(),195);assert(!(await page.locator('aside').isVisible()));
   views.push({name,width,height,...stats,jump:ok,filters:true,resetKeepsArticle:true,search:true,sorting:true,zoom:true,printCSS:true});await page.close()
  }
  assert.deepEqual(http,[]);assert.deepEqual(errors,[]);
  const result={sha256:crypto.createHash('sha256').update(fs.readFileSync(uri)).digest('hex'),views,errors,http,chrome:browser.version()};
  fs.writeFileSync(path.join(__dirname,'browser.json'),JSON.stringify(result,null,2)+'\n');
  console.log('passed',result.sha256)
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1});
