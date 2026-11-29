// Opt-in browser smoke test against TestBrowserLiveFixture's synthetic server.
// Uses an existing Chrome executable and a separately installed playwright-core.
const assert=require('node:assert/strict');
const fs=require('node:fs');
const {chromium}=require(process.env.REFERBRIDGE_PLAYWRIGHT_CORE);
const base=process.env.REFERBRIDGE_BROWSER_URL;
const secondBase=process.env.REFERBRIDGE_BROWSER_SECOND_URL||base;
const stop=process.env.REFERBRIDGE_BROWSER_STOP_FILE;
const secondStop=process.env.REFERBRIDGE_BROWSER_SECOND_STOP_FILE;
const realtime=process.env.REFERBRIDGE_BROWSER_REALTIME!=='false';
if(!/^http:\/\/127\.0\.0\.1:\d+$/.test(base||''))throw new Error('Synthetic loopback browser URL required');
if(!/^http:\/\/127\.0\.0\.1:\d+$/.test(secondBase||''))throw new Error('Synthetic second loopback browser URL required');
if(!/^D:\\Download\\ReferBridge_Upgrade_20261127_083839\\tools\\browser-test\\stop-[a-z0-9-]+$/i.test(stop||''))throw new Error('Synthetic stop file required');
if(secondStop&&!/^D:\\Download\\ReferBridge_Upgrade_20261127_083839\\tools\\browser-test\\stop-[a-z0-9-]+$/i.test(secondStop))throw new Error('Synthetic second stop file required');

(async()=>{
 let browser;
 try{
  browser=await chromium.launch({headless:true,executablePath:'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',args:['--disable-breakpad','--disable-crash-reporter']});
  const owner=await browser.newContext(), requester=await browser.newContext();
  async function signIn(context,email,openConversation,url){
   const page=await context.newPage();await page.goto(url,{waitUntil:'domcontentloaded'});
   await page.getByRole('button',{name:'Sign in',exact:true}).first().click();
   const dialog=page.getByRole('dialog',{name:'Welcome back'});
   await dialog.getByLabel('Email address').fill(email);
   await dialog.getByLabel('Password',{exact:true}).fill('Browser-Test-123!');
   const capability=page.waitForResponse(r=>r.url().endsWith('/api/live-updates/capability')&&r.status()===200,{timeout:15000});
   const stream=realtime?page.waitForResponse(r=>r.url().endsWith('/api/live-updates')&&r.status()===200,{timeout:15000}):null;
   await dialog.getByRole('button',{name:'Sign in',exact:true}).click();
   await page.getByRole('button',{name:'Sign out',exact:true}).waitFor({timeout:15000});assert.equal((await (await capability).json()).enabled,realtime);if(stream)await stream;
   await page.getByRole('button',{name:'Referrals',exact:true}).click();
   await page.getByRole('button',{name:'Conversation',exact:true}).waitFor({timeout:15000});
   if(openConversation){await page.getByRole('button',{name:'Conversation',exact:true}).click();await page.getByText('Messages update while this conversation is open.',{exact:false}).waitFor()}
   return page;
  }
  const a=await signIn(owner,'browser-owner@example.invalid',true,base);
  const b=await signIn(requester,'browser-requester@example.invalid',false,secondBase);
  await new Promise(resolve=>setTimeout(resolve,500));
  const content='Synthetic live browser message';
  await a.getByLabel('Message',{exact:true}).fill(content);
  const started=Date.now();
  await a.getByRole('button',{name:'Send',exact:true}).click();
  const unread=b.getByRole('button',{name:'Conversation (1 unread)',exact:true});
  await unread.waitFor({timeout:realtime?8000:22000});
  const elapsed=Date.now()-started;
  if(realtime)assert.ok(elapsed<8000,'unread indicator did not arrive within the live-update window');
  await unread.click();await b.getByText(content,{exact:false}).waitFor({timeout:8000});
  await a.locator('p').filter({hasText:content}).getByText('Read',{exact:false}).waitFor({timeout:realtime?8000:22000});
  console.log(`PASS: synthetic ${realtime?'live':'polling fallback'} unread indicator, message and read receipt (indicator ${elapsed} ms)`);
 }finally{
  if(browser)await browser.close();
  fs.writeFileSync(stop,'stop','utf8');
  if(secondStop)fs.writeFileSync(secondStop,'stop','utf8');
 }
})().catch(error=>{console.error(error.message);process.exitCode=1});
