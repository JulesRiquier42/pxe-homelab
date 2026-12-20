"use strict";
const $ = s => document.querySelector(s);
const icons = {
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
document.querySelectorAll('[data-icon]').forEach(e=>e.innerHTML=icon(e.dataset.icon));
const labels={overview:'Vue d’ensemble',images:'Images système',jobs:'Installations',logs:'Journal en direct',settings:'Paramètres'};
const marks={debian:'D',ubuntu:'U',arch:'A',rocky:'R',pve:'P',pbs:'B',raspios:'R','ubuntu-pi':'U'};
let state={releases:[],jobs:[],events:[],warnings:[]}, page='overview', stream=null, filter='', archFilter='all', refreshTimer, toastTimer;
const esc=s=>String(s??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
function toast(msg){const t=$('#toast');t.textContent=msg;t.classList.remove('hidden');clearTimeout(toastTimer);toastTimer=setTimeout(()=>t.classList.add('hidden'),3500)}
async function api(path,body,method='POST'){
 const opts=body===undefined?{}:{method,headers:{'Content-Type':'application/json','X-PXE-Request':'1'},body:JSON.stringify(body)};
 const res=await fetch('/api/'+path,opts);const data=await res.json().catch(()=>({error:'Réponse invalide'}));
 if(res.status===401 && path!=='login'){showLogin();throw Error('Connexion requise')}
 if(!res.ok)throw Error(data.error||'Erreur du serveur');return data
}
function showLogin(){if(stream){stream.close();stream=null}$('#login').classList.remove('hidden');$('#app').classList.add('hidden')}
async function load(){
 try{state=await api('state');state.events??=[];$('#login').classList.add('hidden');$('#app').classList.remove('hidden');
  try{$('#node-address').textContent=new URL(state.base).host}catch{}
  if(!stream){stream=new EventSource('/api/events');stream.onmessage=e=>{const ev=JSON.parse(e.data);state.events.push(ev);if(state.events.length>500)state.events.shift();renderLogs();clearTimeout(refreshTimer);refreshTimer=setTimeout(()=>load(),900)}}
  render();
 }catch(e){showLogin()}
}
$('#login-form').addEventListener('submit',async e=>{e.preventDefault();const f=new FormData(e.target);try{await api('login',{password:f.get('password')});e.target.reset();$('#login-error').textContent='';await load()}catch(err){$('#login-error').textContent=err.message}});
function go(p){if(!labels[p])p='overview';page=p;location.hash=p;render()}
window.addEventListener('hashchange',()=>{page=labels[location.hash.slice(1)]?location.hash.slice(1):'overview';render()});
$('#account').onclick=()=>go('settings');
$('#nav').addEventListener('click',e=>{const b=e.target.closest('[data-page]');if(b)go(b.dataset.page)});
function heroArt(){return '<svg class="hero-art" viewBox="0 0 300 220" fill="none" aria-hidden="true"><defs><linearGradient id="box" x1="0" x2="1" y1="0" y2="1"><stop stop-color="#57c9bc"/><stop offset="1" stop-color="#20878a"/></linearGradient></defs><g stroke="#70d6ca" stroke-opacity=".36" stroke-width="1"><path d="M18 157 149 207 286 151M18 168 149 218 286 162M35 145l-20 8m253-13 22 9M150 31v-17m-3 0h6M38 81l25 9m181-8 26-11M70 182l-13 14m177-12 15 13"/><circle cx="15" cy="153" r="4"/><circle cx="286" cy="151" r="4"/><circle cx="149" cy="207" r="4"/></g><g stroke="#8be8d6" stroke-width="1.5" stroke-linejoin="round"><path d="m65 129 84 32 91-38-85-31Z" fill="#18545d"/><path d="m65 129 84 32v18l-84-33Z" fill="#17434e"/><path d="m149 161 91-38v18l-91 38Z" fill="#20646a"/><path d="m65 101 84 32 91-38-85-31Z" fill="#276f73"/><path d="m65 101 84 32v18l-84-33Z" fill="#17434e"/><path d="m149 133 91-38v18l-91 38Z" fill="#20646a"/><path d="m65 73 84 32 91-38-85-31Z" fill="url(#box)"/><path d="m65 73 84 32v18L65 90Z" fill="#17434e"/><path d="m149 105 91-38v18l-91 38Z" fill="#20646a"/><path d="m85 69 67-25 64 23-68 28Z" stroke="#a3eee0" fill="#44aaa3"/><path d="m112 67 37 14 38-15-37-13Z" stroke="#baf5e9" fill="#30918e"/></g><g fill="#7cf2c9"><circle cx="78" cy="84" r="2.5"/><circle cx="78" cy="112" r="2.5"/><circle cx="78" cy="140" r="2.5"/></g><g stroke="#64b7b2" stroke-width="2"><path d="m91 89 35 13m-35 15 35 13m-35 15 35 13m39-43 58-24m-58 52 58-24m-58 52 58-24"/></g></svg>'}
function button(text,action,cls='secondary',id=''){return '<button class="'+cls+'" data-action="'+action+'"'+(id?' data-id="'+esc(id)+'"':'')+'>'+text+'</button>'}
function sortedReleases(){return [...state.releases].sort((a,b)=>a.name.localeCompare(b.name,'fr')||a.arch.localeCompare(b.arch))}
function card(r){
 const label=r.local?(r.url?'En cache':'Importée'):r.busy?'Préparation en cours':r.url?'À télécharger':'Fichier manquant';
 const action=r.local?button('Configurer','plan','primary',r.id)
   :r.busy?button('Voir le journal','logs')
   :r.url?button(icon('download')+' Télécharger','fetch','secondary',r.id):button('Importer un ISO','import');
 return '<article class="card"><div class="card-top"><div class="os-icon os-'+esc(r.os)+'">'+esc(marks[r.os]||'?')+'</div><div><h3>'+esc(r.name)+'</h3><div class="version">'+esc(r.version)+'</div></div></div>'+
  '<div class="tags"><span class="tag">'+esc(r.arch)+'</span><span class="tag '+(r.local?'ready':'')+'">'+label+'</span></div><div class="actions">'+action+'</div></article>'
}
function sectionHead(h,p,action=''){return '<div class="section-head"><div><h2>'+h+'</h2><p>'+p+'</p></div>'+action+'</div>'}
function pageHead(h,p,action=''){return '<div class="page-head"><div><h1>'+h+'</h1><p>'+p+'</p></div><div class="actions">'+action+'</div></div>'}
function logRows(events){return events.length?events.map(e=>'<div class="log-row"><span class="log-time">'+esc(new Date(e.time).toLocaleTimeString('fr-FR'))+'</span><span class="level '+esc(e.level)+'">'+esc(e.level)+'</span><span class="log-message">'+esc(e.message)+'</span></div>').join(''):'<div class="empty">Aucun événement pour le moment.</div>'}
function renderLogs(){const box=$('#log-list');if(box)box.innerHTML=logRows([...state.events].reverse().slice(0,page==='overview'?5:500))}
function render(){
 if($('#app').classList.contains('hidden'))return;
 $('#crumb').textContent=labels[page];document.querySelectorAll('#nav button').forEach(b=>b.classList.toggle('active',b.dataset.page===page));
 const c=$('#content'), rs=sortedReleases();
 if(page==='overview'){
 const local=rs.filter(r=>r.local).length,active=state.jobs.filter(j=>['preparing','started'].includes(j.status)).length;
 c.innerHTML='<section class="hero">'+heroArt()+'<div class="hero-copy"><div class="eyebrow"><i class="dot"></i> CONSOLE DE DÉPLOIEMENT</div><h1>Déploiement réseau</h1><p>Prépare tes images et installe tes machines depuis le réseau local.</p><div class="hero-actions">'+button(icon('plus')+' Nouvelle installation','new','primary')+button('Code client','code','secondary')+'</div></div></section>'+
 '<div class="metrics">'+[['layers',local,'Images en cache'],['play',active,'Installations actives'],['server',rs.length,'Versions disponibles']].map(m=>'<div class="metric"><span class="metric-icon">'+icon(m[0])+'</span><div><strong>'+m[1]+'</strong><small>'+m[2]+'</small></div></div>').join('')+'</div>'+
 '<section class="section">'+sectionHead('Catalogue des images','Seules les images que tu choisis sont téléchargées.',button('Tout voir','images','ghost'))+
 (rs.length?'<div class="cards">'+rs.slice(0,6).map(card).join('')+'</div>':'<div class="panel empty">Catalogue en cours d’actualisation. Consulte le journal si aucune image n’apparaît.</div>')+'</section>'+
 '<section class="section">'+sectionHead('Activité récente','Événements du serveur en direct.',button('Journal complet','logs','ghost'))+'<div class="panel log-list" id="log-list"></div></section>';
 renderLogs();return
 }
 if(page==='images'){
 c.innerHTML=pageHead('Images système','Actualiser vérifie les versions disponibles sans télécharger d’image.',button(icon('upload')+' Importer un ISO','import')+button(icon('refresh')+' Actualiser','refresh','primary'))+
 '<div class="toolbar"><input id="search" placeholder="Rechercher une distribution" value="'+esc(filter)+'"><select id="arch-filter"><option value="all">Toutes les architectures</option><option value="amd64">amd64</option><option value="arm64">arm64</option></select></div>'+
 (state.warnings?.length?'<div class="notice">Certaines sources sont indisponibles. Les versions déjà connues restent affichées.</div>':'')+'<div id="image-cards" class="cards"></div>';
 $('#arch-filter').value=archFilter;$('#search').oninput=e=>{filter=e.target.value;renderCards()};$('#arch-filter').onchange=e=>{archFilter=e.target.value;renderCards()};renderCards();return
 }
 if(page==='jobs'){
 c.innerHTML=pageHead('Installations','Suivi des préparations et des démarrages.',button(icon('plus')+' Nouvelle installation','new','primary')+button('Code client','code'))+
 '<div class="panel table-wrap">'+(state.jobs.length?'<table><thead><tr><th>Machine</th><th>Image</th><th>État</th></tr></thead><tbody>'+state.jobs.map(j=>'<tr><td>'+esc(j.host)+'</td><td class="mono">'+esc(j.release)+'</td><td class="status-'+esc(j.status)+'">'+esc(statusName(j.status))+(j.error?' · '+esc(j.error):'')+'</td></tr>').join('')+'</tbody></table>':'<div class="empty">Aucune installation active.</div>')+'</div>';return
 }
 if(page==='logs'){c.innerHTML=pageHead('Journal en direct','Événements du serveur et étapes signalées par les installateurs.')+'<div class="panel log-list" id="log-list"></div>';renderLogs();return}
 if(page==='settings'){
 c.innerHTML=pageHead('Paramètres','Configuration de la console et du serveur.')+
 '<div class="panel settings-panel"><h2>Accès au serveur</h2><p class="muted">Adresse des clients</p><p class="mono">'+esc(state.base)+'</p><hr><h2>Mot de passe administrateur</h2><form id="password-form"><label>Mot de passe actuel<input name="current" type="password" autocomplete="current-password" required></label><label>Nouveau mot de passe<input name="new" type="password" minlength="12" autocomplete="new-password" required></label><button class="primary">Modifier le mot de passe</button></form><hr>'+button('Se déconnecter','logout')+'</div>';
 $('#password-form').onsubmit=async e=>{e.preventDefault();const f=Object.fromEntries(new FormData(e.target));try{await api('password',f);showLogin();toast('Mot de passe modifié')}catch(err){toast(err.message)}};return
 }
}
function statusName(s){return {preparing:'Préparation',ready:'Prête',started:'Démarrée',finished:'Étape finale',failed:'Échec'}[s]||s}
function renderCards(){const el=$('#image-cards');if(!el)return;const list=sortedReleases().filter(r=>(archFilter==='all'||r.arch===archFilter)&&(r.name+' '+r.version).toLowerCase().includes(filter.toLowerCase()));el.innerHTML=list.length?list.map(card).join(''):'<div class="empty">Aucune image correspondante.</div>'}
const dialog=$('#modal');
function modal(title,body){$('#modal-content').innerHTML='<div class="modal-head"><h2>'+esc(title)+'</h2><button class="close" data-action="close" aria-label="Fermer">×</button></div>'+body;if(!dialog.open)dialog.showModal()}
function planModal(id){
 const local=sortedReleases().filter(r=>r.local);
 if(!local.length || (id && !local.some(r=>r.id===id))){
  modal('Choisir une image','<p>Aucune image locale disponible pour cette installation.</p><p class="muted">Télécharge ou importe une image, ou utilise un code client pour choisir l’OS au démarrage.</p><div class="form-actions">'+button('Code client','code')+button('Voir les images','images','primary')+'</div>');
  return
 }
 const options=local.map(r=>'<option value="'+esc(r.id)+'" '+(r.id===id?'selected':'')+'>'+esc(r.name+' '+r.version+' · '+r.arch)+'</option>').join('');
 modal('Préparer une installation','<p class="muted">Seules les images locales sont proposées. Le code permettra de démarrer l’installation sur le client.</p><form id="plan-form"><div class="form-grid">'+
 '<label class="full">Image<select name="release" required>'+options+'</select></label>'+
 '<label>Hostname<input name="host" value="node" required pattern="[a-z][a-z0-9-]*"></label><label>Domaine<input name="domain" value="home.arpa" required></label>'+
 '<label>Utilisateur Linux<input name="user" value="admin" required></label><label>Mot de passe du système<input name="password" type="password" minlength="12" autocomplete="new-password" required></label>'+
 '<label class="full">Disque cible<input name="disk" placeholder="/dev/nvme0n1" required><small>Ce disque sera entièrement effacé.</small></label>'+
 '<label>IPv4 / préfixe<input name="cidr" placeholder="Vide = DHCP"></label><label>Passerelle<input name="gateway" placeholder="Ex. 10.0.0.1"></label>'+
 '<label>DNS<input name="dns" placeholder="Ex. 10.0.0.1"></label><label>MAC réseau<input name="mac" placeholder="Optionnel"></label>'+
 '<label class="full">E-mail Proxmox<input name="email" type="email" placeholder="admin@home.arpa"></label>'+
 '<label class="full">Confirmation<input name="confirm" placeholder="Saisir ERASE" required></label></div>'+
 '<div class="notice">L’installation effacera le disque indiqué. Proxmox exige une IP statique et un e-mail. Pour Ubuntu en réseau statique, renseigne la MAC.</div>'+
 '<div class="error" id="form-error"></div><div class="form-actions"><button class="primary">Créer le code</button></div></form>');
 $('#plan-form').onsubmit=async e=>{e.preventDefault();const f=Object.fromEntries(new FormData(e.target));const b=e.target.querySelector('button');b.disabled=true;try{const result=await api('jobs',f);codeModal(result.code,true);await load()}catch(err){$('#form-error').textContent=err.message;b.disabled=false}}
}
function codeModal(code,prepared){modal(prepared?'Installation préparée':'Code de configuration client','<p class="muted">'+(prepared?'Saisis ce code au démarrage du client pour installer l’image locale sélectionnée.':'Saisis ce code au démarrage du client pour ouvrir le catalogue. Tu pourras utiliser une image locale ou confirmer le téléchargement de la version de ton choix.')+'</p><div class="code-box"><strong>'+esc(code)+'</strong></div><p class="muted">Code à usage unique et à durée limitée.</p><div class="form-actions">'+button('Copier','copy','secondary',code)+button('Fermer','close','primary')+'</div>')}
function downloadModal(id){
 const image=state.releases.find(r=>r.id===id);
 if(!image||image.local||!image.url)return;
 modal('Télécharger cette image ?', '<p><strong>'+esc(image.name+' '+image.version+' · '+image.arch)+'</strong></p>'+
  '<p class="muted">Le serveur téléchargera et vérifiera cette version. Les mises à jour nécessiteront aussi ton accord.</p>'+
  '<div class="error" id="download-error" role="alert"></div><div class="form-actions">'+button('Annuler','close')+'<button id="confirm-download" class="primary">'+icon('download')+' Télécharger</button></div>');
 $('#confirm-download').onclick=async e=>{
  const confirm=e.currentTarget;
  confirm.disabled=true;
  try{
   await api('fetch',{id,sha256:image.sha256});
   if(confirm.isConnected)dialog.close();
   toast('Téléchargement lancé. Suis sa progression dans le journal.');
   await load()
  }catch(err){
   if(confirm.isConnected){$('#download-error').textContent=err.message;confirm.disabled=false}
  }
 }
}
function importModal(){
 modal('Importer un ISO','<form id="import-form"><div class="form-grid"><label>Distribution<select name="os">'+Object.entries({debian:'Debian',ubuntu:'Ubuntu Server',arch:'Arch Linux',rocky:'Rocky Linux',pve:'Proxmox VE',pbs:'Proxmox Backup Server'}).map(x=>'<option value="'+x[0]+'">'+x[1]+'</option>').join('')+'</select></label><label>Architecture<select name="arch"><option>amd64</option><option>arm64</option></select></label><label class="full">Version<input name="version" placeholder="ex. 13.1" required pattern="[a-zA-Z0-9._-]+"></label><label class="full">Fichier ISO<input name="file" type="file" accept=".iso" required></label></div><div class="error" id="form-error"></div><div id="upload-progress" class="muted"></div><div class="form-actions"><button class="primary">Importer</button></div></form>');
 $('#import-form').onsubmit=e=>{e.preventDefault();const f=new FormData(e.target),q=new URLSearchParams({os:f.get('os'),arch:f.get('arch'),version:f.get('version')});const x=new XMLHttpRequest();x.open('POST','/api/import?'+q);x.setRequestHeader('X-PXE-Request','1');x.upload.onprogress=v=>{if(v.lengthComputable)$('#upload-progress').textContent='Envoi '+Math.round(v.loaded/v.total*100)+' %'};x.onload=()=>{if(x.status===200){dialog.close();toast('ISO importé');load()}else{$('#form-error').textContent='Import impossible : '+(JSON.parse(x.responseText).error||x.status)}};x.onerror=()=>$('#form-error').textContent='Connexion interrompue';x.send(f.get('file'))}
}
document.addEventListener('click',async e=>{
 const b=e.target.closest('[data-action]');if(!b)return;const a=b.dataset.action,id=b.dataset.id;
 try{
 if(a==='close')dialog.close();
 else if(a==='images'||a==='logs'){dialog.close();go(a)}
 else if(a==='new'||a==='plan')planModal(id);
 else if(a==='import')importModal();
 else if(a==='code'){const d=await api('codes',{});codeModal(d.code,false)}
 else if(a==='copy'){
  if(navigator.clipboard&&window.isSecureContext){await navigator.clipboard.writeText(id);toast('Code copié')}
  else{const field=document.createElement('textarea');field.value=id;field.style.position='fixed';field.style.opacity='0';dialog.appendChild(field);field.select();const copied=document.execCommand('copy');field.remove();toast(copied?'Code copié':'Sélectionne le code pour le copier')}
 }
 else if(a==='fetch')downloadModal(id);
 else if(a==='refresh'){await api('refresh',{});toast('Vérification des versions lancée');setTimeout(load,1500)}
 else if(a==='logout'){await api('logout',{});showLogin()}
 }catch(err){toast(err.message)}
});
page=labels[location.hash.slice(1)]?location.hash.slice(1):'overview';
load();
