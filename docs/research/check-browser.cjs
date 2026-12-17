const {chromium}=require('../../web/node_modules/playwright-core');
const assert=require('node:assert/strict');
const {pathToFileURL}=require('node:url');
const path=require('node:path');
(async()=>{
 const browser=await chromium.launch({channel:'chrome',headless:true});
 try{
  const context=await browser.newContext({offline:true,viewport:{width:1440,height:950}});
  const page=await context.newPage(),errors=[],network=[];
  page.on('pageerror',e=>errors.push(e.message));
  page.on('request',req=>{if(/^https?:/.test(req.url()))network.push(req.url())});
  await page.goto(pathToFileURL(path.join(__dirname,'report.html')).href);
  const view=async()=>page.evaluate(()=>({current:document.querySelector('nav [aria-current]')?.hash,
   article:document.querySelectorAll('article section').length,scroll:document.documentElement.scrollWidth,
   width:innerWidth,tables:document.querySelectorAll('article table').length,
   offscreen:[...document.querySelectorAll('section')].filter(u=>u.getBoundingClientRect().right>innerWidth+1).length}));
  let v=await view();console.log('desktop',v);
  assert.equal(v.article,20);assert.equal(v.current,'#ch-00');assert(v.scroll<=v.width);
  if(process.env.ATLAS_PROOF)await page.screenshot({path:path.join(process.env.ATLAS_PROOF,'desktop.png')});
  async function jump(k){
    await page.locator('nav a[href="#ch-'+k+'"]').click();
    await page.waitForFunction(id=>document.querySelector('nav [aria-current]')?.hash===id,'#ch-'+k,{timeout:3500});
    let pos=await page.locator('#ch-'+k).boundingBox();assert(pos.y>=49&&pos.y<140,JSON.stringify(pos));
  }
  for(const k of ['05','A','D','G','H','08'])await jump(k);
  await page.locator('[data-k="2"]').click();
  if(process.env.ATLAS_PROOF)await page.screenshot({path:path.join(process.env.ATLAS_PROOF,'chart.png')});
  assert.deepEqual(await page.locator('.bar b').allTextContents(),['40','41','52']);
  await page.locator('[data-k="0"]').click();
  assert.deepEqual(await page.locator('.bar b').allTextContents(),['6','8','8']);
  await jump('C');
  await page.locator('#ch-C .subnav a').nth(4).click();
  assert(await page.evaluate(()=>location.hash.startsWith('#ch-C-')));
  await page.locator('#search').fill('GitNexus');
  await page.locator('mark.here').waitFor({timeout:3000});
  let count=await page.locator('mark').count();assert(count>=3);
  await page.locator('#next').click();assert.equal(await page.locator('#matches').textContent(),'2/'+count);
  await page.locator('#prev').click();assert.equal(await page.locator('#matches').textContent(),'1/'+count);
  await page.locator('#search').fill('');await page.locator('mark').first().waitFor({state:'detached'});
  await jump('09');await page.locator('#ch-09 .source').first().click();
  assert(await page.locator('dialog').isVisible());await page.locator('dialog button').click();
  await page.locator('#font').click();
  assert.equal(await page.locator('article').evaluate(n=>getComputedStyle(n).fontSize),'18px');
  const got=page.waitForEvent('download',{timeout:3000});
  await page.locator('#downloads + div a').first().click();const asset=await got;assert.equal(await asset.failure(),null);
  console.log('search',count,'download',asset.suggestedFilename());
  await page.reload();await page.setViewportSize({width:390,height:844});
  await page.locator('#open').click();await jump('00');
  assert.equal(await page.locator('#open').getAttribute('aria-expanded'),'false');
  v=await view();console.log('mobile',v);assert(v.scroll<=v.width&&v.offscreen===0);
  if(process.env.ATLAS_PROOF)await page.screenshot({path:path.join(process.env.ATLAS_PROOF,'mobile.png')});
  await page.locator('#open').click();await jump('G');
  await page.locator('#search').fill('存根未注册');
  await page.locator('mark.here').waitFor({timeout:3000});
  await page.locator('#search').fill('');
  await page.locator('mark').first().waitFor({state:'detached'});
  await page.emulateMedia({media:'print'});
  assert.equal(await page.locator('aside').isVisible(),false);
  assert.deepEqual(errors,[]);assert.deepEqual(network,[]);
  console.log('PASS offline, anchors, query, chart, mobile, print layout, no runtime errors');
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1});
