'use strict';
// Optional visual regression run. This always builds its own disposable server.
const { chromium } = require('playwright');
const assert = require('node:assert/strict');
const { spawn, execFileSync } = require('node:child_process');
const { once } = require('node:events');
const { mkdtempSync, readFileSync, mkdirSync, rmSync } = require('node:fs');
const { join, resolve } = require('node:path');
const { tmpdir } = require('node:os');
const { createServer } = require('node:net');
const { setTimeout: delay } = require('node:timers/promises');

async function run() {
  const output = process.argv[2] && resolve(process.argv[2]);
  if (output) mkdirSync(output, {recursive:true});
  const dir = mkdtempSync(join(tmpdir(),'pxe-console-'));
  const binary = join(dir,'pxe-homelab');
  let server, browser;
  try {
    execFileSync('go',['build','-o',binary,'./cmd/pxe-homelab'],{cwd:resolve(__dirname,'..')});
    const probe = createServer().listen(0,'127.0.0.1');
    await once(probe,'listening');
    const address = '127.0.0.1:'+probe.address().port;
    await new Promise(resolve=>probe.close(resolve));
    const url = 'http://'+address;
    server = spawn(binary,['-listen',address,'-base-url',url,'-data',dir],{stdio:'ignore'});
    for (let attempt=0;attempt<100;attempt++) {
      if (server.exitCode !== null) throw Error('Test server stopped');
      if (await fetch(url).then(r=>r.ok,()=>false)) break;
      await delay(100);
    }
    const password = readFileSync(join(dir,'bootstrap-password'),'utf8').trim();
    browser = await chromium.launch();
    const page = await browser.newPage({colorScheme:'dark',reducedMotion:'reduce'});
    const errors = [];
    page.on('pageerror',e=>errors.push(e.message));
    const sizes = [[1440,960],[1024,768],[800,900],[390,844],[320,640]];
    const click = selector=>page.locator(selector).click();
    async function record(name) {
      const width = page.viewportSize().width;
      const theme = await page.locator('html').getAttribute('data-theme');
      const key = [name,width,theme].join('-');
      assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth <= innerWidth &&
        [...document.querySelectorAll('dialog[open],nav,.sidebar')].every(e=>e.scrollWidth<=e.clientWidth+1)),key);
      if (output) await page.screenshot({path:join(output,key+'.png'),fullPage:true,animations:'disabled'});
    }
    await page.goto(url);
    await page.locator('#login-form').waitFor();
    for (const [width,height] of sizes) {
      await page.setViewportSize({width,height});
      for (let i=0;i<2;i++) {
        await record('login');
        await click('#login [data-action="theme"]');
      }
    }
    await page.fill('#login-form input',password);
    await click('#login-form button');
    await page.locator('#watch-list').waitFor();
    for (const [width,height] of sizes) {
      await page.setViewportSize({width,height});
      for (let i=0;i<2;i++) {
        for (const section of ['overview','images','jobs','logs','settings']) {
          await click('[data-page="'+section+'"]');
          await page.locator('#content h1').waitFor();
          assert.equal(await page.locator('#nav [aria-current]').getAttribute('data-page'),section);
          await record(section);
          if (section==='images' || section==='settings') {
            const action = section==='images' ? 'import' : 'keyboard';
            await click('#content :is(.page-head,.settings-panel) [data-action="'+action+'"]');
            await page.locator('dialog[open]').waitFor();
            await record(action);
            await page.keyboard.press('Escape');
            await page.locator('dialog').waitFor({state:'hidden'});
          }
        }
        await click('#app [data-action="theme"]');
      }
    }
    await page.fill('#password-form [name=current]','unsent-test-input');
    await click('#app [data-lang=en]');
    assert.equal(await page.inputValue('#password-form [name=current]'),'unsent-test-input');
    await page.keyboard.press('/');
    assert.ok(await page.locator('#search').evaluate(e=>e===document.activeElement));
    await page.keyboard.press('Escape');
    await page.keyboard.press('?');
    await page.locator('#keys').uncheck();
    await page.keyboard.press('Escape');
    await page.keyboard.press('1');
    assert.equal(new URL(page.url()).hash,'#images');
    await click('[data-page=settings]');
    await click('[data-action=logout]');
    await page.locator('#login-form').waitFor();
    assert.deepEqual(errors,[]);
  } finally {
    if (browser) await browser.close();
    if (server && server.exitCode===null) {
      const stopped = once(server,'exit');
      server.kill();
      await stopped;
    }
    rmSync(dir,{recursive:true,force:true});
  }
}
run().catch(error=>{console.error(error);process.exitCode=1;});
