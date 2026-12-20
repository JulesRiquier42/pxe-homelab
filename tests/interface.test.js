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
