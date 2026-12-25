// Only static markup is written with innerHTML. Repository and AI text is untrusted.
const host = acquireVsCodeApi();
const main = document.querySelector('main');
main.innerHTML = `
<header><div><small>WATCHTOWER &nbsp; / &nbsp; GIT</small><h1 id="root"></h1></div>
<button id="refresh">Refresh</button></header>
<p id="scope"></p><section id="metrics"></section>
<nav><button id="changes">Review changes</button><button id="impact">Change impact</button></nav>
<p role="status" id="status"></p><section id="warnings"></section>
<div id="content"></div>`;
const $ = id => document.getElementById(id);
let state = {};
const expanded = new Set();
const send = (type, fields = {}) => host.postMessage({type, revision:state.revision, ...fields});
const sum = (rows, fn) => rows.reduce((count,row) => count + fn(row),0);
function element(tag, text, style) {
  const node = document.createElement(tag);
  if (text !== undefined) node.textContent = text;
  if (style) node.className = style;
  return node;
}
function action(label, fn, style) {
  const button = element('button',label,style);
  button.onclick = fn;
  button.disabled = state.busy;
  return button;
}
function jump(file,line) {
  return action(file+' · '+line, () => send('open',{file,line}), 'link');
}
function metric(label,count,style) {
  const box = element('div');
  box.append(element('strong',count,style),element('span',label));
  $('metrics').append(box);
}
function note(card,file,kind,item) {
  const row = element('div',undefined,'note');
  row.append(element('b',kind,kind==='AI suggestion'?'accent':'warn'),
    jump(file,item.Line));
  const [title,reason,...steps] = item.Message.split(/\r?\n/).filter(Boolean);
  const heading = element('p');
  heading.append(element('strong',title));
  row.append(heading);
  if (reason) row.append(element('p',reason));
  if (steps.length) row.append(element('p','How to fix it — '+steps.join(' ')));
  card.append(row);
}
function changeCard(change,index) {
  const card = element('article');
  const title = element('h2');
  title.append(element('span',change.File), element('small',change.Status),
    element('b','+'+change.Added,'add'),element('b','−'+change.Removed,'remove'));
  card.append(title);
  for (const issue of change.Issues || []) note(card, change.File, issue.Kind, issue);
  if (!change.Issues?.length) card.append(element('p',change.Status==='Deleted' ?
    'File removed. Check remaining callers under Change impact.' : 'No local comments on the changed lines.'));
  for (const item of change.Notes || []) note(card,change.File,'AI suggestion',item);
  if (change.Notes?.length === 0) card.append(element('p','AI review returned no comments.'));
  if (change.Patch) {
    const details = element('details');
    details.open = expanded.has(change.File);
    details.ontoggle = () => {
      if (details.isConnected) details.open ? expanded.add(change.File) : expanded.delete(change.File);
    };
    details.append(element('summary','Preview patch'));
    const pre = element('pre');
    for (const line of change.Patch.trimEnd().split('\n')) {
      pre.append(element('div',line,line.startsWith('+')?'add':line.startsWith('-')?'remove':'muted'));
    }
    details.append(pre);
    if (change.Added) {
      const ai = action('Review patch with AI',()=>send('ai',{index}),'primary');
      ai.disabled ||= state.stale;
      details.append(ai,element('p','Optional · Includes removed lines. Check for secrets before sharing.'));
    }
    card.append(details);
  } else if (change.Added || change.Removed) {
    card.append(element('p','This patch exceeds 24 KB. Preview and AI review are unavailable.'));
  }
  return card;
}
function impactPriority(item) {
  if (item.References?.some(ref => ref.Note.startsWith('Check arguments'))) return 0;
  if (item.Status==='Removed' || item.Status==='Signature changed') return 1;
  return 2;
}
function countLabel(count, noun) {
  return count+' '+noun+(count===1?'':'s');
}
function impactCard(item) {
  const card = element('article');
  const title = element('h2');
  const refs = item.References || [];
  const files = new Set(refs.map(ref=>ref.File));
  const tests = refs.filter(ref=>ref.Test).length;
  title.append(element('span',item.Name),element('small',item.Status,
    ['Removed','Signature changed'].includes(item.Status)?'warn':'accent'));
  card.append(title,item.Status==='Removed' ? element('p',item.File+' · removed from the working tree') : jump(item.File,item.Line));
  if (item.Before && item.Before!==item.After) card.append(element('code','− '+item.Before,'remove'));
  if (item.After) card.append(element('code',item.After===item.Before ? item.After : '+ '+item.After,item.After===item.Before?'muted':'add'));
  card.append(element('p',refs.length ? `${countLabel(refs.length,'call')} · ${countLabel(files.size,'file')} · ${countLabel(tests,'call')} in tests` :
    'No direct calls found. Dynamic references may still exist.'));
  for (const ref of refs) {
    const row = element('div',undefined,'ref');
    row.append(jump(ref.File,ref.Line),element('small',(ref.Test?'Test · ':'')+ref.Note,ref.Note.startsWith('Check')?'warn':'muted'));
    card.append(row);
  }
  return card;
}
function render() {
  const {report,tab,stale,error,busy} = state;
  const changes = report?.Changes || [];
  const impacts = report?.Impacts || [];
  const impact = tab==='impact';
  $('root').textContent = state.root || 'Git review';
  $('refresh').disabled = busy;
  $('scope').textContent = 'Saved Python changes since HEAD · Includes staged and untracked files. Save edits and refresh to update.';
  $('metrics').replaceChildren();
  if (report) {
    metric('Changed files',changes.length);
    metric('Lines added','+'+sum(changes,c=>c.Added),'add');
    metric('Lines removed','−'+sum(changes,c=>c.Removed),'remove');
    metric('Changed symbols',impacts.length);
  }
  for (const name of ['changes','impact']) $(name).setAttribute('aria-pressed',tab===name);
  $('warnings').replaceChildren();
  for (const warning of report?.Warnings || []) $('warnings').append(element('p',warning,'warn'));
  $('status').textContent = error || (busy ? (report?'Waiting for AI review…':'Indexing saved Python files…') :
    stale ? 'Saved changes detected. Refresh before reviewing.' :
    impact ? `${report?.Indexed} files indexed · Calls are estimates. Tests have not been run.` :
    'Local checks · AI review runs only when requested here.');
  const rows = impact ? [...impacts].sort((a,b)=>impactPriority(a)-impactPriority(b)).map(impactCard) : changes.map(changeCard);
  $('content').replaceChildren(...rows);
  if (report && !rows.length) $('content').append(element('article',impact ?
    'No changed Python functions or classes found.' : 'No saved Python changes found.'));
}
for (const tab of ['changes','impact']) {
  $(tab).onclick = () => {state.tab=tab; send('tab',{tab});render();};
}
$('refresh').onclick = () => send('refresh');
window.addEventListener('message',event=>{
  if (state.revision!==event.data.revision) expanded.clear();
  state=event.data;
  render();
});
send('ready');
