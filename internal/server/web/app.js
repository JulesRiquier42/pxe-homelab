"use strict";
const $ = s => document.querySelector(s);
const icons = {
 sun:'<circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M5 19l1.5-1.5m11-11L19 5"/>',
 moon:'<path d="M20.8 13A9 9 0 0 1 11 3.2 9 9 0 1 0 20.8 13Z"/>',
 keyboard:'<rect x="2" y="5" width="20" height="14" rx="3"/><path d="M6 9h.1M10 9h.1M14 9h.1M18 9h.1M6 12h.1M10 12h.1M14 12h.1M18 12h.1M8 15h8"/>',
 grid:'<rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/>',
 layers:'<path d="m12 3 9 5-9 5-9-5 9-5Z"/><path d="m3 12 9 5 9-5M3 16l9 5 9-5"/>',
 play:'<path d="M4 3h16v13H4z M8 21h8 M12 16v5 M8 10h3l2-3 2 5 1-2h1"/>',
 mark:'<path fill="currentColor" stroke="none" d="M1 6 12 1l11 5-11 5z M1 10l11 5 11-5v4l-11 5L1 14z M1 18l11 5v3L1 21z"/>',
 search:'<circle cx="10" cy="10" r="7"/><path d="m15 15 6 6"/>',
 key:'<path d="M21 7a5 5 0 0 1-6.7 4.7L10 16H7v3H4v2H2v-5l9-9A5 5 0 0 1 21 7z M16 6h.3"/>',
 right:'<path d="M5 12h14 M13 6l6 6-6 6"/>',
 warn:'<path d="M10.5 4a1.7 1.7 0 0 1 3 0L22 19q.5 2-1.5 2h-17Q1 21 2 19z M12 9v5 M12 17.5v.1"/>',
 info:'<circle cx="12" cy="12" r="9"/><path d="M12 11v5 M12 7.5v.1"/>',
 error:'<circle cx="12" cy="12" r="9"/><path d="M12 7v6 M12 16v.1"/>',
 terminal:'<rect x="3" y="4" width="18" height="16" rx="3"/><path d="m7 9 3 3-3 3m6 0h4"/>',
 settings:'<circle cx="12" cy="12" r="3"/><path d="m9 3 1 2h4l1-2 3 2-1 2 2 3 2 1v3l-2 1-2 3 1 2-3 2-1-2h-4l-1 2-3-2 1-2-2-3-2-1v-3l2-1 2-3-1-2Z"/>',
 server:'<rect x="3" y="3" width="18" height="8" rx="2"/><rect x="3" y="13" width="18" height="8" rx="2"/><path d="M7 7h.1M7 17h.1M12 7h5m-5 10h5"/>',
 download:'<path d="M12 3v12m-5-5 5 5 5-5M4 17v4h16v-4"/>',
 plus:'<path d="M12 4v16M4 12h16"/>', refresh:'<path d="M20 7v5h-5M4 17v-5h5"/><path d="M5 10a7 7 0 0 1 12-5l3 3M4 16l3 3a7 7 0 0 0 12-5"/>',
 activity:'<path d="M2 12h5l3-8 4 16 3-8h5"/>', check:'<path d="m4 12 5 5L20 6"/>',
 upload:'<path d="M12 16V4m-5 5 5-5 5 5M4 17v4h16v-4"/>'
};
function icon(n){return '<svg class="icon" viewBox="0 0 24 24" aria-hidden="true">'+(icons[n]||'')+'</svg>'}
const $$ = selector => [...document.querySelectorAll(selector)];
const esc = value => String(value ?? '').replace(/[&<>"']/g, ch =>
  ({'&':'&amp;', '<':'&lt;', '>':'&gt;', '"':'&quot;', "'":'&#39;'}[ch]));
const app = $('#app'), login = $('#login'), content = $('#content'), dialog = $('#modal');
const pages = $$('#nav button').map(b => b.dataset.page);
const currentPage = () => pages.includes(location.hash.slice(1)) ? location.hash.slice(1) : 'overview';
let page = currentPage(), state = {releases:[],jobs:[],events:[]};
let filter = '', archFilter = 'all', stream, refreshTimer, toastTimer, loginError, opener;
let loadSequence = 0, nextLoad = 0, streamLost = false, stale = false;
let logQuery = '', logLevel = '', errorsOnly = false;
let keysEnabled = readPreference('keys') !== 'off';
const nameOf = r => r.os === 'ubuntu-pi' ? t('ubuntuPi') : r.name;
const sortedReleases = () => [...state.releases].sort((a,b) =>
  nameOf(a).localeCompare(nameOf(b), language) || a.arch.localeCompare(b.arch));
const localized = (data, field) => (language === 'en' && data[field+'En']) || data[field];
const prefs = `<div class="languages" role="group" data-label="language">
  <button type="button" lang="fr" aria-label="Français" title="Français" data-lang="fr">FR</button>
  <button type="button" lang="en" aria-label="English" title="English" data-lang="en">EN</button>
</div><button type="button" class="tool" data-action="theme"></button>`;
$$('.preferences').forEach(el => el.innerHTML = prefs);
$$('#nav button').forEach((b,index) => {
  const key = String(index+1);
  b.setAttribute('aria-keyshortcuts',key);
  const hint = document.createElement('span');
  hint.className = 'nav-key';
  hint.setAttribute('aria-hidden','true');
  hint.textContent = key;
  b.appendChild(hint);
});
$$('[data-icon]').forEach(el => el.innerHTML = icon(el.dataset.icon));

function applyKeys() {
  app.classList.toggle('no-keys',!keysEnabled);
  $$('#nav button, .quick, .help').forEach(b => {
    const key = b.querySelector('kbd,.nav-key').textContent;
    if (keysEnabled) b.setAttribute('aria-keyshortcuts',key);
    else b.removeAttribute('aria-keyshortcuts');
  });
}
function translateShell() {
  applyKeys();
  connection();
  applyPreferences();
  const dark = document.documentElement.dataset.theme === 'dark';
  $$('[data-action="theme"]').forEach(b => {
    b.dataset.label = dark ? 'light' : 'dark';
    b.innerHTML = icon(dark ? 'sun' : 'moon');
  });
  $$('[data-lang]').forEach(b => b.setAttribute('aria-pressed', b.dataset.lang === language));
  $$('[data-text]').forEach(el => el.textContent = t(el.dataset.text));
  $$('[data-label]').forEach(el => {
    const label = t(el.dataset.label);
    el.setAttribute('aria-label', label);
    if (el.matches('button')) el.title = label;
  });
  if (loginError) $('#login-error').textContent = errorText(loginError);
}
systemDark.addEventListener('change', translateShell);

function toast(message) {
  const box = $('#toast');
  box.textContent = message;
  box.classList.remove('hidden');
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => box.classList.add('hidden'), 4000);
}
function errorText(err) {
  return localized(err, 'error') || t(err.key || 'disconnected');
}
async function api(path, body) {
  const opts = body === undefined ? {} : {
    method:'POST', headers:{'Content-Type':'application/json','X-PXE-Request':'1'}, body:JSON.stringify(body)
  };
  const res = await fetch('/api/'+path, opts);
  const data = await res.json().catch(() => { throw {key:'invalid'}; });
  if (res.status === 401 && path !== 'login') showLogin();
  if (!res.ok) throw data;
  return data;
}
function showLogin() {
  ++loadSequence;
  clearTimeout(refreshTimer);
  refreshTimer = null;
  stream?.close();
  stream = null;
  stale = streamLost = false;
  $('#startup').hidden = true;
  state = {releases:[],jobs:[],events:[]};
  filter = logQuery = logLevel = '';
  archFilter = 'all';
  errorsOnly = false;
  if (dialog.open) dialog.close();
  content.replaceChildren();
  document.title = 'PXE Homelab';
  app.classList.add('hidden');
  login.classList.remove('hidden');
  $('#login-form input').focus();
}
function connection() {
  const box = $('#connection');
  const message = stale ? 'stale' : streamLost ? 'liveLost' : null;
  box.hidden = !message;
  box.querySelector('span').textContent = message ? t(message) : '';
}
function scheduleLoad(delay) {
  const due = Date.now()+delay;
  if (refreshTimer && nextLoad <= due) return;
  clearTimeout(refreshTimer);
  nextLoad = due;
  refreshTimer = setTimeout(load,delay);
}
function subscribe() {
  const source = stream = new EventSource('/api/events');
  source.onopen = () => {
    if (source !== stream) return;
    streamLost = false;
    connection();
    // Recover events between the snapshot and opening (or reopening) the stream.
    scheduleLoad(250);
  };
  source.onerror = () => {
    if (source !== stream) return;
    streamLost = true;
    connection();
    scheduleLoad(3000);
  };
  source.onmessage = e => {
    if (source !== stream) return;
    const event = JSON.parse(e.data);
    state.events.push(event);
    const removed = state.events.length > 500 && state.events.shift();
    const box = $('#log-list');
    if (box && removed && matchesLog(removed)) {
      if (page==='logs') box.lastElementChild?.remove();
      else if (errorsOnly) {
        // Only five rows are shown. Re-evaluate the oldest match at the boundary.
        renderLogs();
        scheduleLoad(900);
        return;
      }
    }
    if (box && matchesLog(event)) {
      box.querySelector('.empty')?.remove();
      box.insertAdjacentHTML('afterbegin',logRow(event));
      if (box.childElementCount > (page==='overview'?5:500)) box.lastElementChild.remove();
    }
    if (box && !box.childElementCount) renderLogs();
    scheduleLoad(900);
  };
}
async function load() {
  clearTimeout(refreshTimer);
  refreshTimer = null;
  const seq = ++loadSequence;
  let data;
  try { data = await api('state'); }
  catch (err) {
    if (seq !== loadSequence) return;
    if (app.classList.contains('hidden')) {
      showLogin();
      loginError = err;
      $('#login-error').textContent = errorText(err);
    } else {
      stale = true;
      connection();
      scheduleLoad(5000);
    }
    return;
  }
  if (seq !== loadSequence) return;
  const previous = state;
  state = data;
  for (const key of ['events','releases','jobs']) state[key] ??= [];
  const first = app.classList.contains('hidden');
  $('#startup').hidden = true;
  login.classList.add('hidden');
  app.classList.remove('hidden');
  $('#node-address').textContent = new URL(state.base).host;
  stale = false;
  if (!stream || stream.readyState === EventSource.CLOSED) subscribe();
  connection();
  const changed = page!=='logs' || JSON.stringify(previous.events)!==JSON.stringify(state.events);
  if (first || changed) render();
  if (first) $('#nav [aria-current]').focus({preventScroll:true});
  // Expiry and release availability can change without a new log entry.
  scheduleLoad(streamLost || state.refreshing ? 3000 : 30000);
}
$('#login-form').onsubmit = async e => {
  e.preventDefault();
  const form = e.currentTarget;
  form.querySelector('button').disabled = true;
  try {
    await api('login', {password:form.elements.password.value});
    form.reset();
    loginError = null;
    $('#login-error').textContent = '';
    await load();
  } catch (err) {
    loginError = err;
    $('#login-error').textContent = errorText(err);
    form.elements.password.select();
  } finally { form.querySelector('button').disabled = false; }
};

function go(next) {
  if (!pages.includes(next)) return;
  page = next;
  if (location.hash !== '#'+next) location.hash = next;
  render();
  window.scrollTo(0,0);
}
window.addEventListener('hashchange', () => {
  if (currentPage() === page) return;
  if (dialog.open) dialog.close();
  page = currentPage();
  render();
});
$('#account').onclick = () => go('settings');
$('#nav').onclick = e => {
  const b = e.target.closest('[data-page]');
  if (b) go(b.dataset.page);
};
$('.skip').onclick = e => {
  e.preventDefault();
  content.focus();
};

function button(text, action, cls='secondary', id='') {
  return `<button type="button" class="${cls}" data-action="${action}" data-id="${esc(id)}">${text}</button>`;
}
const activeJob = j => j.status === 'preparing' || j.status === 'started';
const needsAttention = j => activeJob(j) || j.status === 'failed';
const jobPriority = {failed:0, started:1, preparing:2, ready:3, finished:4};
function orderedJobs(list) {
  return [...list].sort((a,b) => (jobPriority[a.status] ?? 5) - (jobPriority[b.status] ?? 5)
    || a.host.localeCompare(b.host,language,{numeric:true}) || a.id.localeCompare(b.id));
}
function jobList(list, watching=false) {
  if (!list.length) return '<div class="empty">'+icon('play')+
    '<div><strong>'+t(watching?'quiet':'noRecords')+'</strong><p>'+t('quietHint')+'</p></div></div>';
  const images = new Map(state.releases.map(r => [r.id, r]));
  return `<table><thead><tr><th>${t('machine')}</th><th>${t('image')}</th><th>${t('status')}</th></tr></thead>
    <tbody>${orderedJobs(list).map(j => {
      const r = images.get(j.release);
      const image = r ? [nameOf(r),r.version,r.arch].join(' · ') : j.release;
      const symbol = {started:'activity',preparing:'refresh',failed:'warn',finished:'info',ready:'check'}[j.status];
      return `<tr><th scope="row">${esc(j.host)}</th><td>${esc(image)}</td>
        <td><span class="status ${esc(j.status)}">${icon(symbol)}${esc(t(j.status==='finished'?'checkBoot':j.status))}</span>
        ${j.error ? '<p class="error">'+esc(localized(j,'error'))+'</p>' : ''}</td></tr>`;
    }).join('')}</tbody></table>`;
}
function sourceNotice() {
  const count = state.warnings?.length;
  if (!count) return '';
  return `<div class="notice sources">${icon('warn')}<strong>${count} ${t(count===1?'source':'sources')}</strong>
    ${state.releases.length ? '<span>'+t('sourceHint')+'</span>' : ''}
    ${linkButton('sourceLink','sources')}</div>`;
}
function linkButton(label,action) {
  return button('<span>'+t(label)+'</span>'+icon('right'),action,'ghost');
}
function heading(title, hint, actions='', section=false) {
  const tag = section ? 'h2' : 'h1';
  return `<div class="${section?'section':'page'}-head">
    <div><${tag}>${t(title)}</${tag}>${hint?'<p>'+t(hint)+'</p>':''}</div>
    ${actions?'<div class="actions">'+actions+'</div>':''}</div>`;
}
function jobButtons() {
  return button(icon('key')+t('clientCode'),'code')+button(icon('plus')+t('newJob'),'new','primary');
}
function jobStats() {
  const metrics = [
    ['play',state.jobs.filter(activeJob).length,'running'],
    ['warn',state.jobs.filter(j=>j.status==='failed').length,'failures'],
    ['layers',state.releases.filter(r=>r.local).length,'cachedCount'],
    ['server',state.releases.length,'known']
  ];
  return metrics.map(([glyph,value,label])=>`<div class="${label==='failures' && value?'error':''}">
    <dt>${icon(glyph)}${t(label)}</dt><dd>${value}</dd></div>`).join('');
}
function overview() {
  if (!$('#watch-list')) {
    content.innerHTML = heading('supervision',null,jobButtons())+`
      <div class="watch-area"><dl class="metrics"></dl><div id="source-warning"></div>
      <section class="section watch">${heading('monitoring',null,linkButton('seeJobs','jobs'),true)}
        <div class="lined" id="watch-list"></div></section></div>
      <section class="section">${heading('recent',null,
        button(t('errorsOnly'),'errors','secondary compact')+linkButton('logs','logs'),true)}
        <div class="lined" id="log-list"></div></section>
      <div class="catalog-link">${icon('layers')}<strong>${t('catalog')}</strong><span id="known"></span>
        ${linkButton('browse','images')}</div>`;
  }
  $('.metrics').innerHTML = jobStats();
  $('#source-warning').innerHTML = sourceNotice();
  const watching = state.jobs.filter(needsAttention);
  $('.watch-area').classList.toggle('has-jobs',watching.length > 0);
  $('#watch-list').innerHTML = jobList(watching,true);
  const count = state.releases.length;
  $('#known').textContent = count+' '+t(count===1?'knownOne':'knownMany');
  renderLogs();
}
function jobs() {
  if (!$('#jobs-list')) {
    content.innerHTML = heading('jobs','jobsHint',jobButtons())+'<div class="lined" id="jobs-list"></div>';
  }
  $('#jobs-list').innerHTML = jobList(state.jobs);
}
function logRow(event) {
  const when = new Date(event.time);
  const glyph = {info:'info',warning:'warn',error:'error'}[event.level] || 'info';
  return `<div class="log-row"><time datetime="${esc(event.time)}" title="${esc(when.toLocaleString(language))}">${esc(when.toLocaleTimeString(language,{hour12:false}))}</time>
    <span class="status ${esc(event.level)}">${icon(glyph)}${esc(t(event.level))}</span>
    <span class="log-message">${esc(localized(event,'message'))}</span></div>`;
}
function matchesLog(event) {
  if (page==='overview') return !errorsOnly || event.level==='error';
  return (!logLevel || event.level===logLevel) &&
    String(localized(event,'message')).toLocaleLowerCase(language).includes(logQuery.trim().toLocaleLowerCase(language));
}
function renderLogs() {
  const box = $('#log-list');
  if (!box) return;
  const overviewMode = page==='overview';
  const empty = overviewMode && errorsOnly ? 'noErrors' : state.events.length ? 'noLogMatch' : 'noEvents';
  const events = state.events.filter(matchesLog).slice(overviewMode ? -5 : -500).reverse();
  if (overviewMode) $('[data-action="errors"]').setAttribute('aria-pressed',String(errorsOnly));
  box.innerHTML = events.map(logRow).join('') || `<p class="empty">${t(empty)}</p>`;
}
function logs() {
  if (!$('#log-query')) {
    content.innerHTML = heading('logs','logsHint')+`
      <div class="toolbar"><div class="search-wrap">${icon('search')}
        <input type="search" id="log-query" placeholder="${t('logSearch')}" aria-label="${t('logSearch')}"></div>
        <select id="log-level" aria-label="${t('levels')}">
          ${['','info','warning','error'].map(v=>`<option value="${v}">${t(v||'levels')}</option>`).join('')}
        </select></div><div class="lined" id="log-list"></div>`;
    $('#log-query').value = logQuery;
    $('#log-level').value = logLevel;
    $('#log-query').oninput = e => { logQuery = e.target.value; renderLogs(); };
    $('#log-level').onchange = e => { logLevel = e.target.value; renderLogs(); };
  }
  renderLogs();
}
function releaseRow(r) {
  const label = r.local ? (r.url?'cached':'imported') : r.busy?'preparing':r.url?'remote':'missing';
  const action = r.local ? button(t('configure'),'plan','primary',r.id)
    : r.busy ? button(t('showLog'),'logs')
    : r.url ? button(icon('download')+'<span>'+t('download')+'</span>','fetch','secondary',r.id)
    : button(t('importISO'),'import');
  return `<article class="release" data-release="${esc(r.id)}">
    <h2>${esc(nameOf(r))}</h2><span class="version mono">${esc(r.version)}</span>
    <span class="arch mono">${esc(r.arch)}</span>
    <span class="status ${label}">${r.local?icon('check'):''}${t(label)}</span>${action}</article>`;
}
function renderReleases() {
  const list = sortedReleases().filter(r => (archFilter === 'all' || r.arch === archFilter)
    && (nameOf(r)+' '+r.version+' '+r.arch).toLowerCase().includes(filter.trim().toLowerCase()));
  const empty = state.refreshing ? 'refreshing' : 'emptyCatalog';
  $('#image-rows').innerHTML = list.map(releaseRow).join('') ||
    `<div class="empty">${state.releases.length ? t('noMatches')+button(t('reset'),'reset','ghost') : t(empty)}</div>`;
  $$('.release').forEach(row => {
    const b = row.querySelector('button');
    b.setAttribute('aria-label',[b.textContent,...[...row.children].slice(0,-1).map(e=>e.textContent)].join(' · '));
  });
}
function images() {
  if (!$('#search')) {
    content.innerHTML = heading('images','refreshHint',button(icon('upload')+t('importISO'),'import')
      +button(icon('refresh')+t('refresh'),'refresh','primary')) + `
    <div class="toolbar"><div class="search-wrap">${icon('search')}<input type="search" id="search" placeholder="${t('search')}"
      aria-label="${t('search')}" value="${esc(filter)}"><kbd aria-hidden="true">/</kbd></div>
    <select id="arch-filter" aria-label="${t('architecture')}"><option value="all">${t('architectures')}</option>
      <option value="amd64">amd64</option><option value="arm64">arm64</option></select></div>
    <div id="source-warning"></div><div id="image-rows" class="lined"></div>`;
    $('#arch-filter').value = archFilter;
    $('#search').oninput = e => { filter = e.target.value; renderReleases(); };
    $('#arch-filter').onchange = e => { archFilter = e.target.value; renderReleases(); };
  }
  const refresh = $('[data-action="refresh"]');
  refresh.disabled = !!state.refreshing;
  refresh.innerHTML = icon('refresh')+t(state.refreshing?'refreshing':'refresh');
  $('#source-warning').innerHTML = sourceNotice();
  renderReleases();
}
function settings() {
  // Leave the form mounted during live updates and language changes.
  if (!$('#password-form')) {
    content.innerHTML = `<div class="page-head"><div><h1 data-text="settings"></h1><p data-text="settingsHint"></p></div></div>
      <div class="panel settings-panel"><h2 data-text="access"></h2><p class="muted" data-text="address"></p>
      <p class="mono" id="base-url"></p><hr><h2 data-text="adminPassword"></h2>
      <form id="password-form">
        <label><span data-text="current"></span><input name="current" type="password" autocomplete="current-password" required></label>
        <label><span data-text="newPassword"></span><input name="new" type="password" minlength="12" autocomplete="new-password" required><small data-text="passwordHelp"></small></label>
        <div class="error" role="alert"></div>
        <button class="primary" data-text="change"></button>
      </form><hr><button class="secondary" data-action="keyboard" data-text="keyboard"></button> <button class="secondary" data-action="logout" data-text="logout"></button></div>`;
    translateShell();
    $('#password-form').onsubmit = async e => {
      e.preventDefault();
      const form = e.currentTarget;
      const submit = form.querySelector('button');
      submit.disabled = true;
      try {
        await api('password',Object.fromEntries(new FormData(form)));
        showLogin();
        toast(t('changed'));
      } catch (err) { form.querySelector('.error').textContent = errorText(err); }
      finally { submit.disabled = false; }
    };
  }
  $('#base-url').textContent = state.base;
}
function focusTarget(el) {
  const release = el.closest('[data-release]')?.dataset.release;
  const action = el.dataset.action;
  return () => {
    if (el.isConnected) return el;
    if (release) return $$('.release').find(c=>c.dataset.release === release)?.querySelector('button');
    if (action) return $$('#content [data-action]').find(b=>b.dataset.action === action);
  };
}
function render() {
  if (app.classList.contains('hidden')) return;
  const restore = content.contains(document.activeElement) && focusTarget(document.activeElement);
  $('#crumb').textContent = t(page);
  document.title = t(page)+' · PXE Homelab';
  $$('#nav button').forEach(b => {
    const active = b.dataset.page === page;
    b.classList.toggle('active',active);
    if (active) b.setAttribute('aria-current','page');
    else b.removeAttribute('aria-current');
  });
  switch (page) {
    case 'overview': overview(); break;
    case 'images': images(); break;
    case 'jobs': jobs(); break;
    case 'logs': logs(); break;
    case 'settings': settings(); break;
  }
  if (restore && !dialog.open) {
    const target = restore() || content;
    if (document.activeElement !== target) target.focus({preventScroll:true});
  }
}
function modal(title, body, focus='select, input, .form-actions button') {
  if (!dialog.open) opener = focusTarget(document.activeElement);
  $('#modal-content').innerHTML = `<div class="modal-head"><h2 id="modal-heading">${t(title)}</h2>
    <button class="close" type="button" data-action="close" aria-label="${t('close')}">×</button></div>${body}`;
  if (!dialog.open) dialog.showModal();
  (dialog.querySelector(focus) || dialog.querySelector('.close')).focus();
  dialog.scrollTop = 0;
}
dialog.addEventListener('close', () => {
  if (dialog.open) return;
  $('#modal-content').replaceChildren();
  if (document.activeElement === document.body && !app.classList.contains('hidden')) {
    (opener?.() || content).focus({preventScroll:true});
  }
  opener = null;
});
function planModal(id) {
  const local = sortedReleases().filter(r=>r.local);
  if (!local.length || (id && !local.some(r=>r.id===id))) {
    modal('chooseImage', `<p>${t('noLocal')}</p><p class="muted">${t('getImage')}</p>
      <div class="form-actions">${button(t('clientCode'),'code')}${button(t('seeImages'),'images','primary')}</div>`);
    return;
  }
  const options = local.map(r=>`<option value="${esc(r.id)}" ${r.id===id?'selected':''}>${esc(nameOf(r)+' '+r.version+' · '+r.arch)}</option>`).join('');
  modal('prepare', `<p class="muted">${t('localHint')}</p>
    <form id="plan-form"><div class="form-grid">
    <label class="full">${t('image')}<select name="release" required>${options}</select></label>
    <label>${t('hostname')}<input name="host" value="node" required></label>
    <label>${t('domain')}<input name="domain" value="home.arpa" required></label>
    <label>${t('user')}<input name="user" value="admin" required></label>
    <label>${t('systemPassword')}<input name="password" type="password" minlength="12" autocomplete="new-password" required></label>
    <label class="full">${t('disk')}<input name="disk" placeholder="/dev/nvme0n1" required><small>${t('diskHint')}</small></label>
    <label>${t('cidr')}<input name="cidr" placeholder="${t('dhcp')}"></label>
    <label>${t('gateway')}<input name="gateway" placeholder="10.0.0.1"></label>
    <label>DNS<input name="dns" placeholder="10.0.0.1"></label>
    <label>${t('mac')}<input name="mac" placeholder="${t('optional')}"></label>
    <label class="full">${t('mail')}<input name="email" type="email" placeholder="admin@home.arpa"></label>
    <label class="full">${t('confirmation')}<input name="confirm" autocomplete="off" pattern="ERASE" required><small>${t('erase')}</small></label></div>
    <div class="notice">${t('planWarning')}</div><div class="error" role="alert"></div>
    <div class="form-actions">${button(t('cancel'),'close')}<button class="primary" type="submit">${t('createCode')}</button></div></form>`);
  const fields = $('#plan-form').elements;
  function networkHints() {
    const os = local.find(r=>r.id===fields.release.value)?.os;
    const proxmox = os==='pve' || os==='pbs';
    const fixed = proxmox || !!(fields.cidr.value || fields.gateway.value || fields.dns.value);
    fields.email.required = proxmox;
    fields.cidr.placeholder = proxmox ? '192.168.1.10/24' : t('dhcp');
    fields.cidr.required = fields.gateway.required = fields.dns.required = fixed;
    fields.mac.required = fixed && (os==='ubuntu' || os==='ubuntu-desktop');
    fields.mac.placeholder = fields.mac.required ? '' : t('optional');
  }
  $('#plan-form').oninput = networkHints;
  networkHints();
  $('#plan-form').onsubmit = async e => {
    e.preventDefault();
    const form = e.currentTarget, submit = form.querySelector('[type=submit]');
    submit.disabled = true;
    try {
      const result = await api('jobs',Object.fromEntries(new FormData(form)));
      if (form.isConnected && dialog.open) codeModal(result.code,true);
      await load();
    } catch (err) {
      form.querySelector('.error').textContent = errorText(err);
      submit.disabled = false;
    }
  };
}
function codeModal(code, prepared) {
  modal(prepared?'prepared':'clientTitle', `<p class="muted">${t(prepared?'useCode':'openCatalog')}</p>
    <div class="code-box"><strong>${esc(code)}</strong></div><p class="muted">${t('once')}</p>
    <div role="status" id="copy-status"></div><div class="form-actions">
    ${button(t('copy'),'copy','secondary',code)}${button(t('close'),'close','primary')}</div>`);
}
async function copyCode(code) {
  let copied = false;
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(code);
      copied = true;
    } else {
      const selection = window.getSelection();
      selection.selectAllChildren($('.code-box strong'));
      copied = document.execCommand('copy');
    }
  } catch { /* Leave a selectable fallback for plain HTTP. */ }
  if (!$('#copy-status')) return;
  if (!copied) window.getSelection().selectAllChildren($('.code-box strong'));
  $('#copy-status').textContent = t(copied?'copied':'selectCode');
}
function downloadModal(id) {
  const image = state.releases.find(r=>r.id===id);
  if (!image || image.local || !image.url) return;
  modal('confirmDownload', `<p><strong>${esc(nameOf(image)+' '+image.version+' · '+image.arch)}</strong></p>
    <p class="muted">${t('downloadHint')}</p><div class="error" id="download-error" role="alert"></div>
    <div class="form-actions">${button(t('cancel'),'close')}<button id="confirm-download" class="primary">${icon('download')}${t('download')}</button></div>`);
  $('#confirm-download').onclick = async e => {
    const confirm = e.currentTarget;
    confirm.disabled = true;
    try {
      await api('fetch',{id,sha256:image.sha256});
      if (confirm.isConnected) dialog.close();
      toast(t('downloadStarted'));
      await load();
    } catch (err) {
      if (confirm.isConnected) {
        $('#download-error').textContent = errorText(err);
        confirm.disabled = false;
      }
    }
  };
}
function importModal() {
  const options = Object.entries({debian:'Debian',ubuntu:'Ubuntu Server',arch:'Arch Linux',rocky:'Rocky Linux',pve:'Proxmox VE',pbs:'Proxmox Backup Server'})
    .map(([id,name])=>`<option value="${id}">${name}</option>`).join('');
  modal('importISO', `<form id="import-form"><div class="form-grid">
    <label>${t('distribution')}<select name="os">${options}</select></label>
    <label>${t('architecture')}<select name="arch"><option>amd64</option><option>arm64</option></select></label>
    <label class="full">${t('version')}<input name="version" placeholder="13.1" required maxlength="40"></label>
    <label class="full">${t('isoFile')}<input name="file" type="file" accept=".iso" required></label></div>
    <div class="error" role="alert"></div><div class="muted" role="status"></div>
    <div class="form-actions">${button(t('cancel'),'close')}<button type="submit" class="primary">${t('upload')}</button></div></form>`);
  $('#import-form').onsubmit = e => {
    e.preventDefault();
    const form = e.currentTarget, f = new FormData(form), submit = form.querySelector('[type=submit]');
    const q = new URLSearchParams({os:f.get('os'),arch:f.get('arch'),version:f.get('version')});
    const x = new XMLHttpRequest();
    x.open('POST','/api/import?'+q);
    x.setRequestHeader('X-PXE-Request','1');
    x.responseType = 'json';
    submit.disabled = true;
    const fail = msg => {form.querySelector('.error').textContent = msg; submit.disabled = false;};
    x.upload.onprogress = v => {
      if (v.lengthComputable) form.querySelector('.muted').textContent = t('uploading')+' '+Math.round(v.loaded/v.total*100)+' %';
    };
    x.onload = () => {
      if (x.status === 401) { showLogin(); return; }
      if (x.status === 200) {
        if (form.isConnected) dialog.close();
        toast(t('uploaded'));
        load();
      } else fail(localized(x.response || {},'error') || t('uploadFailed'));
    };
    x.onerror = () => fail(t('disconnected'));
    dialog.addEventListener('close', () => x.abort(), {once:true});
    x.send(f.get('file'));
  };
}
function keyboardHelp() {
  const rows = [
    ['Tab / '+t('shift')+' + Tab','next'], ['← ↑ ↓ →','arrows'], ['1 – 5','pageKeys'], [t('home')+' / '+t('end'),'firstLast'],
    [t('enter')+' / '+t('space'),'activate'], ['/','find'], ['M','navShortcut'], [t('escape'),'dismiss'], ['?','help']
  ];
  modal('keyboard', `<dl class="shortcuts">${rows.map(([keys,label])=>`<div><dt><kbd>${keys}</kbd></dt><dd>${t(label)}</dd></div>`).join('')}</dl>
    <label class="checkbox"><input type="checkbox" id="keys" ${keysEnabled?'checked':''}>${t('keysEnabled')}</label>
    <p class="muted">${t('shortcutHint')}</p><div class="form-actions">${button(t('close'),'close','primary')}</div>`);
  $('#keys').onchange = e => {
    keysEnabled = e.target.checked;
    savePreference('keys',keysEnabled?'on':'off');
    applyKeys();
  };
}
document.addEventListener('click', async e => {
  const b = e.target.closest('button');
  if (!b) return;
  if (b.dataset.lang && language !== b.dataset.lang) {
    language = b.dataset.lang;
    savePreference('language',language);
    translateShell();
    if (page !== 'settings') content.replaceChildren();
    render();
  }
  const id = b.dataset.id;
  const fromDialog = !!b.closest('dialog');
  const current = () => b.isConnected && dialog.open===fromDialog &&
    !app.classList.contains('hidden');
  try {
    switch (b.dataset.action) {
      case 'theme':
        theme = document.documentElement.dataset.theme === 'dark' ? 'light' : 'dark';
        savePreference('theme',theme);
        translateShell();
        break;
      case 'keyboard': keyboardHelp(); break;
      case 'close': dialog.close(); break;
      case 'errors':
        errorsOnly = !errorsOnly;
        renderLogs();
        break;
      case 'retry':
        await load();
        break;
      case 'sources':
        modal('sourceTitle',`<ul class="warnings">${state.warnings.map(msg=>'<li>'+esc(msg)+'</li>').join('')}</ul>
          <div class="form-actions">${button(t('close'),'close','primary')}</div>`);
        break;
      case 'reset':
        $('#search').value = filter = '';
        $('#arch-filter').value = archFilter = 'all';
        renderReleases();
        $('#search').focus();
        break;
      case 'search':
        go('images');
        $('#search').select();
        $('#search').focus();
        break;
      case 'jobs': case 'images': case 'logs':
        if (b.dataset.action==='logs') {
          logLevel = page==='overview' && errorsOnly ? 'error' : '';
          logQuery = '';
        }
        dialog.close();
        go(b.dataset.action);
        ($('#search') || content).focus();
        break;
      case 'new': case 'plan': planModal(id); break;
      case 'import': importModal(); break;
      case 'code': {
        b.disabled = true;
        b.setAttribute('aria-busy','true');
        const result = await api('codes',{});
        if (current()) {
          codeModal(result.code,false);
          if (!fromDialog) opener = focusTarget(b);
        }
        break;
      }
      case 'copy': await copyCode(id); break;
      case 'fetch': downloadModal(id); break;
      case 'refresh':
        b.disabled = true;
        await api('refresh',{});
        toast(t('checking'));
        if (stream) scheduleLoad(300);
        break;
      case 'logout': await api('logout',{}); showLogin(); break;
    }
  } catch (err) {
    if (!current()) return;
    if (dialog.open) {
      let box = dialog.querySelector('.error');
      if (!box) {
        box = document.createElement('p');
        box.setAttribute('role','alert');
        box.className = 'error';
        $('#modal-content').appendChild(box);
      }
      box.textContent = errorText(err);
    } else {
      opener = null;
      toast(errorText(err));
    }
  } finally {
    if (b.dataset.action==='code') {
      b.disabled = false;
      b.removeAttribute('aria-busy');
    }
    if (b.dataset.action==='refresh') b.disabled = !!state.refreshing;
  }
});

document.addEventListener('keydown', e => {
  if (e.defaultPrevented || e.ctrlKey || e.metaKey || e.altKey || e.isComposing || dialog.open || app.classList.contains('hidden')) return;
  const el = e.target;
  const key = e.key;
  if (el.id === 'search' && key === 'Escape') {
    e.preventDefault();
    if (el.value) {
      el.value = filter = '';
      renderReleases();
    } else $('#nav [aria-current]').focus();
    return;
  }
  if (el.id === 'search' && (key === 'ArrowDown' || key === 'Enter')) {
    const first = $('.release button');
    if (first) { e.preventDefault(); first.focus(); }
    return;
  }
  if (el.matches('input, textarea, select') || el.isContentEditable) return;
  if (!keysEnabled && key.length===1) return;
  if (/^[1-5]$/.test(key)) {
    e.preventDefault();
    go(pages[Number(key)-1]);
    ($('#search') || content.querySelector('input, button:enabled') || $('#nav [aria-current]')).focus();
    return;
  }
  if (key === '/') {
    e.preventDefault();
    if (page !== 'images') go('images');
    $('#search').focus();
    $('#search').select();
    return;
  }
  if (key === '?') { e.preventDefault(); keyboardHelp(); return; }
  if (key.toLowerCase() === 'm') { e.preventDefault(); $('#nav [aria-current]').focus(); return; }
  const group = el.closest('#nav, #image-rows');
  if (!group || !el.matches('button')) return;
  const items = [...group.querySelectorAll('button')];
  const index = items.indexOf(el);
  const destinations = {
    ArrowLeft:index-1, ArrowRight:index+1, ArrowUp:index-1,
    ArrowDown:index+1, Home:0, End:items.length-1
  };
  if (Object.hasOwn(destinations,key)) {
    e.preventDefault();
    items[Math.max(0,Math.min(items.length-1,destinations[key]))].focus();
  }
});
translateShell();
load();
