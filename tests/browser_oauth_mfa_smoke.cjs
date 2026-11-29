// Browser test of the post-provider MFA transition using a synthetic OAuth state.
const assert=require('node:assert/strict');
const crypto=require('node:crypto');
const fs=require('node:fs');
const {chromium}=require(process.env.REFERBRIDGE_PLAYWRIGHT_CORE);
const base=process.env.REFERBRIDGE_BROWSER_URL,stop=process.env.REFERBRIDGE_BROWSER_STOP_FILE;
if(!/^http:\/\/127\.0\.0\.1:\d+$/.test(base||''))throw new Error('Synthetic loopback browser URL required');
if(!/^D:\\Download\\ReferBridge_Upgrade_20261127_083839\\tools\\browser-test\\stop-[a-z0-9-]+$/i.test(stop||''))throw new Error('Synthetic stop file required');
function codeAt(counter){const input=Buffer.alloc(8);input.writeBigUInt64BE(BigInt(counter));const digest=crypto.createHmac('sha1',Buffer.from('48656c6c6f21deadbeef','hex')).update(input).digest();const i=digest[19]&15;return String((digest.readUInt32BE(i)&0x7fffffff)%1000000).padStart(6,'0')}

(async()=>{
 let browser;
 try{
  browser=await chromium.launch({headless:true,executablePath:'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',args:['--disable-breakpad','--disable-crash-reporter']});
  const context=await browser.newContext();const page=await context.newPage();
  await page.goto(base+'/?oauth_state='+'a'.repeat(64),{waitUntil:'domcontentloaded'});
  const dialog=page.getByRole('dialog',{name:'Welcome back'});
  const input=dialog.getByLabel('Authenticator or recovery code');await input.waitFor({timeout:15000});
  assert.equal(await page.getByRole('button',{name:'Sign out',exact:true}).count(),0,'session issued before MFA');
  const now=Math.floor(Date.now()/30000),valid=new Set([codeAt(now-1),codeAt(now),codeAt(now+1)]);
  let invalid='000000';while(valid.has(invalid))invalid=String(Number(invalid)+1).padStart(6,'0');
  await input.fill(invalid);await dialog.getByRole('button',{name:'Verify and sign in',exact:true}).click();
  await dialog.getByRole('alert').filter({hasText:'Invalid authenticator code'}).waitFor({timeout:10000});
  assert.equal(await page.getByRole('button',{name:'Sign out',exact:true}).count(),0,'invalid code issued a session');
  await input.fill(codeAt(Math.floor(Date.now()/30000)));await dialog.getByRole('button',{name:'Verify and sign in',exact:true}).click();
  await page.getByRole('button',{name:'Sign out',exact:true}).waitFor({timeout:10000});
  const replay=await browser.newContext();const replayPage=await replay.newPage();
  await replayPage.goto(base+'/?oauth_state='+'a'.repeat(64),{waitUntil:'domcontentloaded'});
  await replayPage.getByRole('alert').filter({hasText:'Google sign-in expired'}).waitFor({timeout:10000});
  assert.equal(await replayPage.getByRole('button',{name:'Sign out',exact:true}).count(),0,'replayed state issued a session');
  console.log('PASS: synthetic OAuth-to-MFA browser flow rejected an invalid code, accepted a valid code and rejected state replay');
 }finally{if(browser)await browser.close();fs.writeFileSync(stop,'stop','utf8')}
})().catch(error=>{console.error(error.message);process.exitCode=1});
