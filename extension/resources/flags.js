const host = acquireVsCodeApi();
const $ = id => document.getElementById(id);
const send = (type, index) => host.postMessage({type, index, revision:data.revision, uri:data.uri});
const labels = {red:'Errors', yellow:'Warnings', gray:'Ignored'};
let data = {}, limit = 40;
const state = host.getState() || {tier:'all', local:false, query:'', expanded:null};
$('app').innerHTML = `
<header><svg width="22" height="24" viewBox="0 0 24 24" aria-hidden="true">
<path d="M5 6L12 2L19 6V10H5ZM9 10L6 22M15 10L18 22M8 14L17 19M16 14L7 19M12 6V8"/></svg>
<strong>Watchtower</strong><button id="toggle"></button></header>
<section id="environment" aria-label="Environment">
<div class="line"><strong>Environment</strong><button id="preview"></button></div>
<div id="modes"><button id="development">Development</button><button id="production">Production</button></div>
<p id="guidance" role="status"></p></section>
<nav aria-label="Git tools"><button id="review">Review changes</button><button id="impact">Change impact</button></nav>
<section id="summary">
<button id="all" aria-label="All open findings">
<svg viewBox="0 0 80 80" aria-hidden="true">
<circle cx="40" cy="40" r="35" class="track"/>
<circle cx="40" cy="40" r="35" pathLength="100" class="yellow" id="warnings"/>
<circle cx="40" cy="40" r="35" pathLength="100" class="red" id="errors"/></svg>
<b id="total"></b>Open</button>
<div id="legend"></div></section>
<div class="line"><strong>Findings</strong><button id="scope"></button></div>
<input id="query" type="search" placeholder="Search file, rule or message" aria-label="Search findings">
<div id="caption" role="status"></div>
<main></main><button id="more">Show more</button>
<aside><div class="line"><strong>AI deep scan</strong><button id="setup" title="Configure AI provider and model"></button></div>
<p id="privacy"></p><button id="scan"></button><p id="notice" role="status"></p></aside>`;
const main = document.querySelector('main');
function button(text, action) {
  const el = document.createElement('button');
  el.textContent = text;
  el.onclick = action;
  return el;
}
function filter(tier) {
  state.tier = tier === state.tier ? 'all' : tier;
  limit = 40;
  render();
}
for (const [tier,label] of Object.entries(labels)) {
  const el = button(label, () => filter(tier));
  el.className = tier;
  el.id = tier;
  el.append(document.createElement('b'));
  $('legend').append(el);
}
$('all').onclick = () => filter('all');
$('scope').onclick = () => { state.local = !state.local; limit = 40; render(); };
$('query').value = state.query;
$('query').oninput = () => { state.query = $('query').value; limit = 40; render(); };
$('more').onclick = () => { limit += 40; render(); };
for (const id of ['setup','scan','toggle','impact','review','development','production','preview']) $(id).onclick = () => send(id);

function render() {
  if (!data.rows) return;
  host.setState(state);
  const {rows,enabled,running,python,file,provider,mode,scan} = data;
  const prod = data.environment === 'production';
  $('development').setAttribute('aria-pressed', !prod);
  $('production').setAttribute('aria-pressed', prod);
  $('preview').hidden = prod && !data.preview;
  $('preview').textContent = data.preview ? 'End preview' : 'Preview production';
  $('guidance').textContent = !enabled ? 'Checks are paused.' : data.preview ? 'Temporary production checks. Your saved mode stays the same.' :
    prod ? 'Security, reliability and deployment checks.' :
    data.deploymentHint ? 'Deployment file found. Preview production checks before release.' : 'Security and reliability checks. Deployment checks are off.';
  const scoped = rows.filter(row => !state.local || row.isActive);
  const counts = {red:0,yellow:0,gray:0};
  for (const row of scoped) counts[row.tier]++;
  const total = counts.red + counts.yellow;
  $('total').textContent = total;
  $('toggle').textContent = !enabled ? 'Resume' : running ? '● Active' : 'Offline';
  $('toggle').title = enabled ? 'Pause local analysis' : 'Resume local analysis';
  $('toggle').className = enabled && running ? 'live' : '';
  $('scope').textContent = state.local ? 'Current file' : 'All files';
  $('scope').title = state.local ? 'Show all reported files' : 'Limit to the current file';
  $('scope').setAttribute('aria-pressed', state.local);
  for (const tier of ['all',...Object.keys(labels)]) {
    $(tier).setAttribute('aria-pressed', state.tier === tier);
    if (tier !== 'all') $(tier).lastChild.textContent = counts[tier];
  }
  $('warnings').setAttribute('stroke-dasharray', (total ? 100 : 0)+' 100');
  $('errors').setAttribute('stroke-dasharray', (100*counts.red/(total || 1))+' 100');
  const query = state.query.trim().toLowerCase();
  const matches = rows.map((row,index) => ({row,index})).filter(({row}) =>
    (!state.local || row.isActive) && (state.tier === 'all' ? row.tier !== 'gray' : row.tier === state.tier)
    && [row.fileName,row.code,row.message,row.explanation || '',row.fix || ''].some(v => v.toLowerCase().includes(query)));
  $('caption').textContent = state.tier === 'gray' ? 'Ignore directives · current file only' :
    Math.min(limit,matches.length)+' of '+matches.length+' shown'+(state.local ? ' · '+(file || 'No file selected') : ' · Reported diagnostics');
  const focus = document.activeElement?.closest('article')?.dataset.key;
  const fragment = document.createDocumentFragment();
  let restore;
  for (const {row,index} of matches.slice(0,limit)) {
    const key = JSON.stringify([row.uri,row.line,row.column,row.code,row.message]);
    const open = key === state.expanded;
    const card = document.createElement('article');
    card.dataset.key = key;
    const head = button('', () => { state.expanded = open ? null : key; render(); });
    head.setAttribute('aria-expanded', open);
    head.className = 'head';
    if (key === focus) restore = head;
    const tag = document.createElement('b');
    tag.className = row.tier;
    tag.textContent = ({red:'Error',yellow:'Warning',gray:'Ignored'})[row.tier]+' · '+row.code+(row.isAI?' · AI':'')+(/^DEP-|^JS-001$/.test(row.code)?' · Production check':'');
    const message = document.createElement('div');
    message.textContent = row.message;
    const path = document.createElement('small');
    path.textContent = row.fileName+' : '+(row.line+1);
    head.append(tag,message,path);
    card.append(head);
    if (open) {
      for (const [label,text] of [['Why it matters',row.explanation],['How to fix it',row.fix]]) {
        if (!text) continue;
        const detail = document.createElement('p');
        const heading = document.createElement('strong');
        heading.textContent = label;
        detail.append(heading,document.createElement('br'),text);
        card.append(detail);
      }
      card.append(button('Go to line',()=>send('jump',index)));
      if (row.tier !== 'gray' && row.fileName.endsWith('.py')) {
        card.append(button('Quick fix',()=>send('fix',index)),button('Ignore',()=>send('ignore',index)));
      }
    }
    fragment.append(card);
  }
  main.replaceChildren(fragment);
  restore?.focus({preventScroll:true});
  $('more').hidden = matches.length <= limit;
  if (!matches.length) {
    main.textContent = !enabled ? 'Analysis paused. Resume to check files.' : !running ? 'Analysis engine unavailable. ' :
      state.local && !file ? 'Open a file to see its findings.' :
      query || state.tier !== 'all' ? 'No matches for these filters. ' : 'No open findings reported. Checks cover Python, JavaScript, TypeScript, JSX, TSX and .env files.';
    if (running && (query || state.tier !== 'all')) main.append(button('Clear filters',()=>{
      state.query = $('query').value = ''; filter('all');
    }));
  }
  if (enabled && !running) main.prepend(button('Restart engine',()=>send('restart')));
  $('setup').textContent = provider === 'auto' ? 'Auto · Configure' : provider+' · Configure';
  $('privacy').textContent = 'Static checks run locally. AI may send file contents to your provider. Mode: '+({onSave:'on save',manual:'manual',off:'off'})[mode]+'.';
  const busy = scan?.status === 'scanning';
  $('scan').disabled = !enabled || !running || !python || busy || mode === 'off';
  $('scan').textContent = mode === 'off' ? 'Deep Scan is off' : !python ? 'Open a .py file to scan' : busy ? 'Scanning '+file+'…' : 'Scan '+file;
  $('notice').textContent = scan?.status === 'error' ? (scan.message || 'Scan failed. Check your provider settings.') :
    scan?.status === 'done' ? 'Last scan · '+scan.count+' findings'+(scan.model?' · '+scan.model:'') : '';
}
window.addEventListener('message', e => { data = e.data; render(); });
document.addEventListener('keydown', e => {
  if (e.ctrlKey || e.metaKey || e.altKey || e.target === $('query')) return;
  const heads = [...main.querySelectorAll('.head')];
  const i = heads.indexOf(document.activeElement);
  if (['ArrowDown','j','ArrowUp','k'].includes(e.key)) {
    e.preventDefault();
    heads[Math.max(0,Math.min(heads.length-1,i+(['ArrowDown','j'].includes(e.key)?1:-1)))]?.focus();
  }
  if (['0','Escape','1','2','4'].includes(e.key)) filter(({1:'red',2:'yellow',4:'gray'})[e.key] || 'all');
  if (e.key === '/') { e.preventDefault(); $('query').focus(); }
});
send('ready');
