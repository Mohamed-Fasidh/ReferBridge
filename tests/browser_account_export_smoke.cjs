// Browser download check against TestBrowserLiveFixture's synthetic server.
const assert=require('node:assert/strict');
const fs=require('node:fs');
const {chromium}=require(process.env.REFERBRIDGE_PLAYWRIGHT_CORE);
const base=process.env.REFERBRIDGE_BROWSER_URL,stop=process.env.REFERBRIDGE_BROWSER_STOP_FILE;
const output=process.env.REFERBRIDGE_BROWSER_EXPORT_FILE;
if(!/^http:\/\/127\.0\.0\.1:\d+$/.test(base||''))throw new Error('Synthetic loopback browser URL required');
if(!/^D:\\Download\\ReferBridge_Upgrade_20261127_083839\\tools\\browser-test\\stop-[a-z0-9-]+$/i.test(stop||''))throw new Error('Synthetic stop file required');
if(!/^D:\\Download\\ReferBridge_Upgrade_20261127_083839\\tools\\browser-test\\export-[a-z0-9-]+\.json$/i.test(output||''))throw new Error('Synthetic export file required');
if(fs.existsSync(output))throw new Error('Synthetic export file already exists');

(async()=>{
 let browser;
 try{
  browser=await chromium.launch({headless:true,executablePath:'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',args:['--disable-breakpad','--disable-crash-reporter']});
  const context=await browser.newContext({acceptDownloads:true});const page=await context.newPage();
  await page.goto(base,{waitUntil:'domcontentloaded'});await page.getByRole('button',{name:'Sign in',exact:true}).first().click();
  const dialog=page.getByRole('dialog',{name:'Welcome back'});
  await dialog.getByLabel('Email address').fill('browser-owner@example.invalid');
  await dialog.getByLabel('Password',{exact:true}).fill('Browser-Test-123!');
  await dialog.getByRole('button',{name:'Sign in',exact:true}).click();
  await page.getByRole('button',{name:'Sign out',exact:true}).waitFor({timeout:15000});
  await page.getByRole('button',{name:'Security',exact:true}).click();
  const [download]=await Promise.all([page.waitForEvent('download',{timeout:15000}),page.getByRole('button',{name:'Download account data',exact:true}).click()]);
  assert.equal(download.suggestedFilename(),'referbridge-account-data.json');
  await download.saveAs(output);
  const raw=fs.readFileSync(output,'utf8'),data=JSON.parse(raw);
  assert.equal(data.profile[0].email,'browser-owner@example.invalid');
  assert.equal(data.posted_jobs[0].title,'Synthetic browser job');
  assert.equal(data.applications[0].title_snapshot,'Export browser application');
  assert.equal(data.application_status_history[0].application_id,data.applications[0].id);
  assert.equal(data.application_status_history[0].status,'applied');
  assert.equal(data.notification_preferences[0].message_in_app,false);
  assert.equal(data.submitted_reports[0].reason,'Owner export report');
  assert.equal(data.submitted_verification_requests[0].evidence,'Owner export evidence');
  assert.equal(data.outgoing_referral_history[0].referral_id,data.outgoing_referrals[0].id);
  assert.ok(!raw.includes('Peer private report')&&!raw.includes('Peer private evidence')&&!raw.includes('Private review note'));
  assert.equal(data.notifications.filter(n=>n.title==='Browser export sample').length,1001);
  assert.ok(!raw.includes('browser-requester@example.invalid'));
  assert.ok(!raw.includes('synthetic-browser-salt')&&!raw.includes('Browser-Test-123!'));
  console.log('PASS: synthetic account export downloaded with owner data and without password or another account email');
 }finally{if(browser)await browser.close();fs.writeFileSync(stop,'stop','utf8')}
})().catch(error=>{console.error(error.message);process.exitCode=1});
