"use strict";
const $ = s => document.querySelector(s);
const icons = {
 sun:'<circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M5 19l1.5-1.5m11-11L19 5"/>',
 moon:'<path d="M20.8 13A9 9 0 0 1 11 3.2 9 9 0 1 0 20.8 13Z"/>',
 keyboard:'<rect x="2" y="5" width="20" height="14" rx="3"/><path d="M6 9h.1M10 9h.1M14 9h.1M18 9h.1M6 12h.1M10 12h.1M14 12h.1M18 12h.1M8 15h8"/>',
 grid:'<rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/>',
 layers:'<path d="m12 3 9 5-9 5-9-5 9-5Z"/><path d="m3 12 9 5 9-5M3 16l9 5 9-5"/>',
 play:'<circle cx="12" cy="12" r="9"/><path d="m10 8 6 4-6 4Z"/>',
 terminal:'<rect x="3" y="4" width="18" height="16" rx="3"/><path d="m7 9 3 3-3 3m6 0h4"/>',
 settings:'<circle cx="12" cy="12" r="3"/><path d="m9 3 1 2h4l1-2 3 2-1 2 2 3 2 1v3l-2 1-2 3 1 2-3 2-1-2h-4l-1 2-3-2 1-2-2-3-2-1v-3l2-1 2-3-1-2Z"/>',
 server:'<rect x="3" y="3" width="18" height="8" rx="2"/><rect x="3" y="13" width="18" height="8" rx="2"/><path d="M7 7h.1M7 17h.1M12 7h5m-5 10h5"/>',
 download:'<path d="M12 3v12m-5-5 5 5 5-5M4 17v4h16v-4"/>',
 plus:'<path d="M12 4v16M4 12h16"/>', refresh:'<path d="M20 7v5h-5M4 17v-5h5"/><path d="M5 10a7 7 0 0 1 12-5l3 3M4 16l3 3a7 7 0 0 0 12-5"/>',
 activity:'<path d="M2 12h5l3-8 4 16 3-8h5"/>', check:'<path d="m4 12 5 5L20 6"/>',
 upload:'<path d="M12 16V4m-5 5 5-5 5 5M4 17v4h16v-4"/>'
};
function icon(n){return '<svg class="icon" viewBox="0 0 24 24" aria-hidden="true">'+(icons[n]||'')+'</svg>'}
function heroArt(){return '<svg class="hero-art" viewBox="0 0 300 220" fill="none" aria-hidden="true"><defs><linearGradient id="box" x1="0" x2="1" y1="0" y2="1"><stop stop-color="#57c9bc"/><stop offset="1" stop-color="#20878a"/></linearGradient></defs><g stroke="#70d6ca" stroke-opacity=".36" stroke-width="1"><path d="M18 157 149 207 286 151M18 168 149 218 286 162M35 145l-20 8m253-13 22 9M150 31v-17m-3 0h6M38 81l25 9m181-8 26-11M70 182l-13 14m177-12 15 13"/><circle cx="15" cy="153" r="4"/><circle cx="286" cy="151" r="4"/><circle cx="149" cy="207" r="4"/></g><g stroke="#8be8d6" stroke-width="1.5" stroke-linejoin="round"><path d="m65 129 84 32 91-38-85-31Z" fill="#18545d"/><path d="m65 129 84 32v18l-84-33Z" fill="#17434e"/><path d="m149 161 91-38v18l-91 38Z" fill="#20646a"/><path d="m65 101 84 32 91-38-85-31Z" fill="#276f73"/><path d="m65 101 84 32v18l-84-33Z" fill="#17434e"/><path d="m149 133 91-38v18l-91 38Z" fill="#20646a"/><path d="m65 73 84 32 91-38-85-31Z" fill="url(#box)"/><path d="m65 73 84 32v18L65 90Z" fill="#17434e"/><path d="m149 105 91-38v18l-91 38Z" fill="#20646a"/><path d="m85 69 67-25 64 23-68 28Z" stroke="#a3eee0" fill="#44aaa3"/><path d="m112 67 37 14 38-15-37-13Z" stroke="#baf5e9" fill="#30918e"/></g><g fill="#7cf2c9"><circle cx="78" cy="84" r="2.5"/><circle cx="78" cy="112" r="2.5"/><circle cx="78" cy="140" r="2.5"/></g><g stroke="#64b7b2" stroke-width="2"><path d="m91 89 35 13m-35 15 35 13m-35 15 35 13m39-43 58-24m-58 52 58-24m-58 52 58-24"/></g></svg>'}
const $$ = selector => [...document.querySelectorAll(selector)];
const esc = value => String(value ?? '').replace(/[&<>"']/g, ch =>
  ({'&':'&amp;', '<':'&lt;', '>':'&gt;', '"':'&quot;', "'":'&#39;'}[ch]));
const app = $('#app'), login = $('#login'), content = $('#content'), dialog = $('#modal');
const marks = {centos:'C', 'ubuntu-desktop':'U', 'raspios-desktop':'R', debian:'D', ubuntu:'U', arch:'A', rocky:'R', pve:'P', pbs:'B', raspios:'R', 'ubuntu-pi':'U'};
const pages = $$('#nav button').map(b => b.dataset.page);
const currentPage = () => pages.includes(location.hash.slice(1)) ? location.hash.slice(1) : 'overview';
let page = currentPage(), state = {releases:[],jobs:[],events:[]};
let filter = '', archFilter = 'all', stream, refreshTimer, toastTimer, loginError, opener;
let loadSequence = 0;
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

function translateShell() {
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
  stream?.close();
  stream = null;
  if (dialog.open) dialog.close();
  content.replaceChildren();
  document.title = 'PXE Homelab';
  app.classList.add('hidden');
  login.classList.remove('hidden');
  $('#login-form input').focus();
}
async function load() {
  const seq = ++loadSequence;
  let data;
  try { data = await api('state'); }
  catch (err) {
    if (seq === loadSequence) {
      if (app.classList.contains('hidden')) showLogin();
      toast(errorText(err));
    }
    return;
  }
  if (seq !== loadSequence) return;
  state = data;
  state.events ??= [];
  const first = app.classList.contains('hidden');
  login.classList.add('hidden');
  app.classList.remove('hidden');
  $('#node-address').textContent = new URL(state.base).host;
  if (!stream) {
    stream = new EventSource('/api/events');
    stream.onmessage = e => {
      state.events.push(JSON.parse(e.data));
      if (state.events.length > 500) state.events.shift();
      renderLogs();
      clearTimeout(refreshTimer);
      refreshTimer = setTimeout(load, 900);
    };
  }
  render();
  if (first) $('#nav [aria-current]').focus({preventScroll:true});
}
$('#login-form').onsubmit = async e => {
  e.preventDefault();
  const form = e.currentTarget;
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
  }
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
function card(r) {
  const label = r.local ? (r.url ? 'cached':'imported') : r.busy ? 'preparing' : r.url ? 'remote':'missing';
  const action = r.local ? button(t('configure'),'plan','primary',r.id) + button(t('remove'),'remove','ghost',r.id)
    : r.busy ? button(t('showLog'),'logs')
    : r.url ? button(icon('download')+t('download'),'fetch','secondary',r.id) : button(t('importISO'),'import');
  return `<article class="card" data-release="${esc(r.id)}">
    <div class="card-top"><div aria-hidden="true" class="os-icon os-${esc(r.os)}">${esc(marks[r.os]||'?')}</div>
    <div><h3>${esc(nameOf(r))}</h3><div class="version">${esc(r.version)}</div></div></div>
    <div class="tags"><span class="tag">${esc(r.arch)}</span>
      <span class="tag ${r.local?'ready':''}">${t(label)}</span></div>
    <div class="actions">${action}</div></article>`;
}
function heading(title, hint, actions='', section=false) {
  const tag = section ? 'h2' : 'h1';
  return `<div class="${section?'section':'page'}-head">
    <div><${tag}>${t(title)}</${tag}><p>${t(hint)}</p></div><div class="actions">${actions}</div></div>`;
}
function renderLogs() {
  const box = $('#log-list');
  if (!box) return;
  const events = state.events.slice(page === 'overview' ? -5 : -500).reverse();
  box.innerHTML = events.map(e => `<div class="log-row">
    <span class="log-time">${esc(new Date(e.time).toLocaleTimeString(language))}</span>
    <span class="level ${esc(e.level)}">${esc(t(e.level))}</span>
    <span class="log-message">${esc(localized(e,'message'))}</span></div>`).join('')
    || `<div class="empty">${t('noEvents')}</div>`;
}
function jobButtons() {
  return button(icon('plus')+t('newJob'),'new','primary') + button(t('clientCode'),'code');
}
function overview() {
  const rs = sortedReleases();
  const metrics = [
    ['layers', rs.filter(r=>r.local).length, 'cachedCount'],
    ['play', state.jobs.filter(j=>['preparing','started'].includes(j.status)).length, 'activeCount'],
    ['server', rs.length, 'releases']
  ];
  content.innerHTML = `<section class="hero">${heroArt()}<div class="hero-copy">
    <div class="eyebrow"><i class="dot"></i>${t('console')}</div>
    <h1>${t('deployment')}</h1><p>${t('intro')}</p><div class="hero-actions">${jobButtons()}</div></div></section>
    <div class="metrics">${metrics.map(([glyph,value,label])=>`<div class="metric">
      <span class="metric-icon">${icon(glyph)}</span><div><strong>${value}</strong><small>${t(label)}</small></div></div>`).join('')}</div>
    <section class="section">${heading('catalog','manual',button(t('all'),'images','ghost'),true)}
      ${rs.length?`<div class="cards">${rs.slice(0,6).map(card).join('')}</div>`:`<div class="panel empty">${t('loading')}</div>`}
    </section>
    <section class="section">${heading('recent','events',button(t('fullLog'),'logs','ghost'),true)}
      <div class="panel log-list" id="log-list"></div></section>`;
  renderLogs();
}
function renderCards() {
  const list = sortedReleases().filter(r => (archFilter === 'all' || r.arch === archFilter)
    && (nameOf(r)+' '+r.version).toLowerCase().includes(filter.toLowerCase()));
  $('#image-cards').innerHTML = list.map(card).join('') || `<div class="empty">${t('noMatches')}</div>`;
  describeCards();
}
function images() {
  if (!$('#search')) {
    content.innerHTML = heading('images','refreshHint',button(icon('upload')+t('importISO'),'import')
      +button(icon('refresh')+t('refresh'),'refresh','primary')) + `
    <div class="toolbar"><div class="search-wrap"><input type="search" id="search" placeholder="${t('search')}"
      aria-label="${t('search')}" aria-keyshortcuts="/" value="${esc(filter)}"><kbd aria-hidden="true">/</kbd></div>
    <select id="arch-filter" aria-label="${t('architecture')}"><option value="all">${t('architectures')}</option>
      <option value="amd64">amd64</option><option value="arm64">arm64</option></select></div>
    <div class="notice" id="source-warning">${t('unavailable')}</div><div id="image-cards" class="cards"></div>`;
    $('#arch-filter').value = archFilter;
    $('#search').oninput = e => { filter = e.target.value; renderCards(); };
    $('#arch-filter').onchange = e => { archFilter = e.target.value; renderCards(); };
  }
  $('#source-warning').hidden = !state.warnings?.length;
  renderCards();
}
function jobs() {
  content.innerHTML = heading('jobs','jobsHint',jobButtons()) + `<div class="panel table-wrap">${state.jobs.length
    ? `<table><thead><tr><th>${t('machine')}</th><th>${t('image')}</th><th>${t('status')}</th></tr></thead><tbody>
      ${state.jobs.map(j => `<tr><td>${esc(j.host)}</td><td class="mono">${esc(j.release)}</td>
      <td class="status-${esc(j.status)}">${esc(t(j.status))}${j.error?' · '+esc(localized(j,'error')):''}</td></tr>`).join('')}
      </tbody></table>`
    : `<div class="empty">${t('noJobs')}</div>`}</div>`;
}
function settings() {
  // Leave the form mounted during live updates and language changes.
  if (!$('#password-form')) {
    content.innerHTML = `<div class="page-head"><div><h1 data-text="settings"></h1><p data-text="settingsHint"></p></div></div>
      <div class="panel settings-panel"><h2 data-text="access"></h2><p class="muted" data-text="address"></p>
      <p class="mono" id="base-url"></p><hr><h2 data-text="adminPassword"></h2>
      <form id="password-form">
        <label><span data-text="current"></span><input name="current" type="password" autocomplete="current-password" required></label>
        <label><span data-text="newPassword"></span><input name="new" type="password" minlength="12" autocomplete="new-password" required></label>
        <button class="primary" data-text="change"></button>
      </form><hr><button class="secondary" data-action="logout" data-text="logout"></button></div>`;
    translateShell();
    $('#password-form').onsubmit = async e => {
      e.preventDefault();
      try {
        await api('password',Object.fromEntries(new FormData(e.currentTarget)));
        showLogin();
        toast(t('changed'));
      } catch (err) { toast(errorText(err)); }
    };
  }
  $('#base-url').textContent = state.base;
}
function describeCards() {
  $$('.card').forEach(card => {
    card.querySelectorAll('button').forEach(b =>
      b.setAttribute('aria-label',[b.textContent, ...[...card.querySelectorAll('h3,.version,.tag')].map(e=>e.textContent)].join(' · ')));
  });
}
function focusTarget(el) {
  const release = el.closest('[data-release]')?.dataset.release;
  const action = el.dataset.action;
  return () => {
    if (el.isConnected) return el;
    if (release) {
      const buttons = [...($$('.card').find(c=>c.dataset.release === release)?.querySelectorAll('button') ?? [])];
      return buttons.find(b=>b.dataset.action === action) || buttons[0];
    }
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
    case 'overview': overview(); describeCards(); break;
    case 'images': images(); break;
    case 'jobs': jobs(); break;
    case 'logs':
      content.innerHTML = heading('logs','logsHint')+'<div class="panel log-list" id="log-list"></div>';
      renderLogs();
      break;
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
    <button class="close" data-action="close" aria-label="${t('close')}">×</button></div>${body}`;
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
    <label class="full">${t('confirmation')}<input name="confirm" placeholder="${t('erase')}" required></label></div>
    <div class="notice">${t('planWarning')}</div><div class="error" role="alert"></div>
    <div class="form-actions">${button(t('cancel'),'close')}<button class="primary" type="submit">${t('createCode')}</button></div></form>`);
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
function removeModal(id) {
  const image = state.releases.find(r=>r.id===id);
  if (!image?.local) return;
  modal('confirmRemove', `<p><strong>${esc(nameOf(image)+' '+image.version+' · '+image.arch)}</strong></p>
    <p class="muted">${t('removeHint')}</p><div class="error" id="remove-error" role="alert"></div>
    <div class="form-actions">${button(t('cancel'),'close')}<button id="confirm-remove" class="danger">${t('remove')}</button></div>`);
  $('#confirm-remove').onclick = async e => {
    const confirm = e.currentTarget;
    confirm.disabled = true;
    try {
      await api('delete',{id});
      if (confirm.isConnected) dialog.close();
      toast(t('removed'));
      await load();
    } catch (err) {
      if (confirm.isConnected) {
        $('#remove-error').textContent = errorText(err);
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
    <p class="muted">${t('shortcutHint')}</p><div class="form-actions">${button(t('close'),'close','primary')}</div>`);
}
document.addEventListener('click', async e => {
  const b = e.target.closest('button');
  if (!b) return;
  if (b.dataset.lang && language !== b.dataset.lang) {
    language = b.dataset.lang;
    savePreference('language',language);
    translateShell();
    if (page === 'images') content.replaceChildren();
    render();
  }
  const id = b.dataset.id;
  try {
    switch (b.dataset.action) {
      case 'theme':
        theme = document.documentElement.dataset.theme === 'dark' ? 'light' : 'dark';
        savePreference('theme',theme);
        translateShell();
        break;
      case 'keyboard': keyboardHelp(); break;
      case 'close': dialog.close(); break;
      case 'images': case 'logs':
        dialog.close();
        go(b.dataset.action);
        ($('#search') || content).focus();
        break;
      case 'new': case 'plan': planModal(id); break;
      case 'import': importModal(); break;
      case 'code': {
        const result = await api('codes',{});
        if (!app.classList.contains('hidden') && (!b.closest('dialog') || dialog.open)) codeModal(result.code,false);
        break;
      }
      case 'copy': await copyCode(id); break;
      case 'fetch': downloadModal(id); break;
      case 'remove': removeModal(id); break;
      case 'refresh': await api('refresh',{}); toast(t('checking')); setTimeout(load,1500); break;
      case 'logout': await api('logout',{}); showLogin(); break;
    }
  } catch (err) { toast(errorText(err)); }
});

document.addEventListener('keydown', e => {
  if (e.defaultPrevented || e.ctrlKey || e.metaKey || e.altKey || e.isComposing || dialog.open || app.classList.contains('hidden')) return;
  const el = e.target;
  const key = e.key;
  if (el.id === 'search' && key === 'Escape') {
    e.preventDefault();
    if (el.value) {
      el.value = filter = '';
      renderCards();
    } else $('#nav [aria-current]').focus();
    return;
  }
  if (el.id === 'search' && (key === 'ArrowDown' || key === 'Enter')) {
    const first = $('.card button');
    if (first) { e.preventDefault(); first.focus(); }
    return;
  }
  if (el.matches('input, textarea, select') || el.isContentEditable) return;
  if (/^[1-5]$/.test(key)) {
    e.preventDefault();
    go(pages[Number(key)-1]);
    ($('#search') || content.querySelector('input, button') || $('#nav [aria-current]')).focus();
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
  const group = el.closest('#nav, .cards');
  if (!group || !el.matches('button')) return;
  // Arrows move from card to card. Tab reaches the second button of a card.
  const items = group.id === 'nav' ? [...group.querySelectorAll('button')] : $$('.card').map(c=>c.querySelector('button'));
  const index = items.indexOf(group.id === 'nav' ? el : el.closest('.card').querySelector('button'));
  const columns = group.id === 'nav' ? 1 : getComputedStyle(group).gridTemplateColumns.split(' ').length;
  const destinations = {
    ArrowLeft:index-1, ArrowRight:index+1, ArrowUp:index-columns,
    ArrowDown:index+columns, Home:0, End:items.length-1
  };
  if (Object.hasOwn(destinations,key)) {
    e.preventDefault();
    items[Math.max(0,Math.min(items.length-1,destinations[key]))].focus();
  }
});
translateShell();
load();
