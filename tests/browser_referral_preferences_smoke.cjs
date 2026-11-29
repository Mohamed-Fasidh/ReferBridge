// Test only synthetic accounts and a loopback fixture.
const assert=require('node:assert/strict');
const fs=require('node:fs');
const {chromium}=require(process.env.REFERBRIDGE_PLAYWRIGHT_CORE);
const base=process.env.REFERBRIDGE_BROWSER_URL,stop=process.env.REFERBRIDGE_BROWSER_STOP_FILE;
if(!/^http:\/\/127\.0\.0\.1:\d+$/.test(base||''))throw new Error('Synthetic loopback browser URL required');
if(!/^D:\\Download\\ReferBridge_Upgrade_20261127_083839\\tools\\browser-test\\stop-[a-z0-9-]+$/i.test(stop||''))throw new Error('Synthetic stop file required');
(async()=>{
 let browser;
 try{
  browser=await chromium.launch({headless:true,executablePath:'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',args:['--disable-breakpad','--disable-crash-reporter']});
  const page=await browser.newPage();
  await page.goto(base,{waitUntil:'domcontentloaded'});
  await page.getByRole('button',{name:'Sign in',exact:true}).first().click();
  const dialog=page.getByRole('dialog',{name:'Welcome back'});
  await dialog.getByLabel('Email address').fill('browser-owner@example.invalid');
  await dialog.getByLabel('Password',{exact:true}).fill('Browser-Test-123!');
  await dialog.getByRole('button',{name:'Sign in',exact:true}).click();
  await page.getByRole('button',{name:'Sign out',exact:true}).waitFor({timeout:15000});
  await page.getByRole('button',{name:/^Notifications/}).click();
  console.log('Opened notifications');
  await page.getByText('Notification preferences',{exact:true}).click();
  const referral=page.getByLabel('Referral updates by email');
  const message=page.getByLabel('Referral messages by email');
  await referral.waitFor({timeout:15000});
  assert.equal(await referral.isChecked(),false);assert.equal(await message.isChecked(),false);
  await referral.check();await message.check();
  const saved=page.waitForResponse(r=>r.url().endsWith('/api/notification-preferences')&&r.request().method()==='PATCH');
  await page.getByRole('button',{name:'Save preferences'}).click();
  assert.equal((await saved).status(),200);
  console.log('Saved preferences');
  await page.reload();
  await page.getByRole('button',{name:'Sign in',exact:true}).first().click();
  const again=page.getByRole('dialog',{name:'Welcome back'});
  await again.getByLabel('Email address').fill('browser-owner@example.invalid');
  await again.getByLabel('Password',{exact:true}).fill('Browser-Test-123!');
  await again.getByRole('button',{name:'Sign in',exact:true}).click();
  await page.getByRole('button',{name:'Sign out',exact:true}).waitFor({timeout:15000});
  await page.getByRole('button',{name:/^Notifications/}).click();
  console.log('Reopened notifications');
  await page.getByText('Notification preferences',{exact:true}).click();
  await page.getByLabel('Referral updates by email').waitFor({timeout:15000});
  assert.equal(await page.getByLabel('Referral updates by email').isChecked(),true);
  assert.equal(await page.getByLabel('Referral messages by email').isChecked(),true);
  console.log('PASS: referral email preferences persisted in synthetic browser session');
 }finally{if(browser)await browser.close();fs.writeFileSync(stop,'stop','utf8')}
})().catch(error=>{console.error(error.message);process.exitCode=1});
