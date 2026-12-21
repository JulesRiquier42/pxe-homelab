'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const web = name => fs.readFileSync(__dirname + '/../internal/server/web/' + name, 'utf8');

function preferences(dark, saved) {
  const root = {dataset:{}};
  const context = vm.createContext({
    document:{documentElement:root},
    window:{matchMedia:()=>({matches:dark})},
    localStorage:saved
  });
  vm.runInContext(web('i18n.js'), context);
  return {root, run:code=>vm.runInContext(code,context)};
}

test('system theme, manual preference and reload', () => {
  const prefs = new Map();
  const storage = {getItem:k=>prefs.get(k), setItem:(k,v)=>prefs.set(k,v)};
  const first = preferences(true, storage);
  assert.equal(first.root.dataset.theme,'dark');
  assert.equal(first.root.lang,'fr');
  first.run("savePreference('theme','light'); savePreference('language','en')");
  const second = preferences(true, storage);
  assert.equal(second.root.dataset.theme,'light');
  assert.equal(second.root.lang,'en');
  assert.equal(second.run("t('login')"),'Sign in');
});

test('blocked storage still allows an in-session language and theme choice', () => {
  const {root,run} = preferences(false, undefined);
  assert.equal(root.dataset.theme,'light');
  run("language='en'; theme='dark'; savePreference('language',language); applyPreferences()");
  assert.equal(root.lang,'en');
  assert.equal(root.dataset.theme,'dark');
});

test('all static UI labels have French and English copy', () => {
  const strings = preferences(false).run('uiText');
  const source = web('index.html') + web('app.js');
  const keys = [...source.matchAll(/(?:data-(?:label|text|page)="|\bt\(')([A-Za-z]+)['"]/g)];
  assert.ok(keys.length > 50);
  for (const [,key] of keys) assert.ok(Object.hasOwn(strings,key),key);
  for (const [key,pair] of Object.entries(strings)) {
    assert.equal(pair.length,2,key);
    assert.ok(pair.every(label=>typeof label === 'string' && label.trim()),key);
  }
});

// Exercise the shipped functions without starting a browser or sending requests.
function consoleUI() {
  const element = {
    classList:{toggle(){}}, addEventListener(){},
    querySelector:()=>({textContent:''})
  };
  const ctx = vm.createContext({
    document:{documentElement:{dataset:{}},querySelector:()=>element,
      querySelectorAll:()=>[],addEventListener(){}},
    window:{matchMedia:()=>({matches:true,addEventListener(){}}),addEventListener(){}},
    location:{hash:''},fetch:()=>new Promise(()=>{}),clearTimeout(){}
  });
  vm.runInContext(web('i18n.js'),ctx);
  vm.runInContext(web('app.js'),ctx);
  return code=>vm.runInContext(code,ctx);
}

test('monitoring puts failures first, counts active jobs and does not infer a successful boot', () => {
  const run = consoleUI();
  run(`state.jobs = ['ready','started','finished','failed','preparing'].map((status,i) =>
    ({status,id:String(i),host:'node'+i,release:'arch'}))`);
  assert.equal(run("orderedJobs(state.jobs.filter(needsAttention)).map(j=>j.status).join()"),'failed,started,preparing');
  assert.equal(run("state.jobs.filter(activeJob).length"),2);
  assert.match(run('jobList(state.jobs)'),/démarrage à vérifier/);
  assert.equal(run('state.jobs[0].status'),'ready');
});

test('release actions depend on media availability and escape text from the server', () => {
  const run = consoleUI();
  run(`const r={name:'<img>',id:'"bad',version:'1',arch:'amd64',url:'https://example.org'}`);
  assert.match(run("releaseRow(r)"),/data-action="fetch"/);
  assert.match(run("releaseRow({...r,busy:true})"),/data-action="logs"/);
  assert.match(run("releaseRow({...r,url:''})"),/data-action="import"/);
  const local = run("releaseRow({...r,local:true})");
  assert.match(local,/data-action="plan"/);
  assert.match(local,/&lt;img&gt;/);
  assert.doesNotMatch(local,/<img>|data-id=""bad/);
});

test('log filters use the displayed language and distinguish severity from job state', () => {
  const run = consoleUI();
  run(`const entry={level:'info',message:'Échec sur node',messageEn:'Failed on node'};
       errorsOnly=true`);
  assert.equal(run('matchesLog(entry)'),false);
  assert.equal(run("matchesLog({...entry,level:'error'})"),true);
  run("page='logs'; logQuery='  ÉCHEC  '");
  assert.equal(run('matchesLog(entry)'),true);
  assert.equal(run("language='en'; matchesLog(entry)"),false);
  assert.equal(run("logQuery='failed'; matchesLog(entry)"),true);
  assert.equal(run("logLevel='warning'; matchesLog(entry)"),false);
});
