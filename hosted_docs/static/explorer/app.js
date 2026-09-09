import { architecture, traceGraph, playgroundGraph, simulate, bounds, connection, names, features } from './graph.js';

const $ = s => document.querySelector(s);
const esc = value => String(value ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]);
const paths = {
  map: 'M3 4h6v6H3z M15 4h6v6h-6z M9 16h6v5H9z M6 10v3h12v-3 M12 13v3',
  trace: 'M4 5h4v4H4z M16 15h4v4h-4z M8 7h9v5 M14 10l3 3 3-3',
  lab: 'M9 3h6 M10 3v6l-6 9a2 2 0 0 0 2 3h12a2 2 0 0 0 2-3l-6-9V3 M8 15h8',
  layers: 'm3 7 9-4 9 4-9 4-9-4 M3 12l9 4 9-4 M3 17l9 4 9-4',
  cursor: 'm5 3 13 9-6 1-3 7-4-17',
  focus: 'M8 3H3v5 M16 3h5v5 M3 16v5h5 M21 16v5h-5 M8 8h8v8H8z',
  label: 'M4 5h16 M12 5v15 M8 20h8',
  code: 'm8 6-6 6 6 6 M16 6l6 6-6 6 M14 3l-4 18',
  plus: 'M12 5v14 M5 12h14',
  minus: 'M5 12h14',
  fit: 'M3 8V3h5 M16 3h5v5 M21 16v5h-5 M8 21H3v-5',
  help: 'M9 8a3 3 0 1 1 5 2c-2 1-2 2-2 4 M12 18h.01 M22 12a10 10 0 1 1-20 0 10 10 0 0 1 20 0',
  download: 'M12 3v12 m-5-5 5 5 5-5 M4 16v5h16v-5',
  reset: 'M3 11a9 9 0 1 1 3 8 M3 4v7h7',
  play: 'm8 4 12 8-12 8V4',
  pause: 'M8 4v16 M16 4v16',
  prev: 'm15 5-7 7 7 7',
  next: 'm9 5 7 7-7 7',
  close: 'm6 6 12 12 M6 18 18 6',
  link: 'm10 14 4-4 M9 16l-2 2a4 4 0 0 1-6-6l4-4a4 4 0 0 1 6 0 M13 8l2-2a4 4 0 0 1 6 6l-4 4a4 4 0 0 1-6 0',
  file: 'M5 2h9l5 5v15H5z M14 2v6h5 M8 12h8 M8 16h6',
  terminal: 'm5 6 6 6-6 6 M13 18h7',
  cpu: 'M7 7h10v10H7z M10 10h4v4h-4z M3 8h4 M3 16h4 M17 8h4 M17 16h4 M8 3v4 M16 3v4 M8 17v4 M16 17v4',
  window: 'M3 4h18v16H3z M3 9h18 M7 6h.01 M10 6h.01',
  database: 'M20 6c0 2-4 3-8 3S4 8 4 6s4-3 8-3 8 1 8 3v12c0 2-4 3-8 3s-8-1-8-3V6 M4 12c0 2 4 3 8 3s8-1 8-3',
  shield: 'm12 2 9 4v6c0 5-9 10-9 10S3 17 3 12V6l9-4 M8 12l3 3 5-6',
  info: 'M12 11v7 M12 7h.01 M22 12a10 10 0 1 1-20 0 10 10 0 0 1 20 0',
};
const icon = name => `<svg class="ico" viewBox="0 0 24 24" aria-hidden="true"><path d="${paths[name] || paths.cpu}"/></svg>`;
const button = (id, glyph, label, cls = '') => `<button id="${id}" class="icon ${cls}" title="${label}" aria-label="${label}">${icon(glyph)}</button>`;
let D;
try {
  const r = await fetch('knowledge.json');
  if (!r.ok) throw Error('Knowledge snapshot unavailable');
  D = await r.json();
} catch (e) {
  $('#app').innerHTML = '<div class="boot">Map unavailable<span>Start the local server and refresh.</span></div>';
  throw e;
}
const M = Object.fromEntries(D.modules.map(m => [m.id, m]));
const state = {
  mode: 'map', scope: 'system', selected: null, library: false, query: '', labels: true, isolate: false,
  flow: 'full', step: 0, running: false, full: 'full', service: 'computer', disabled: [], extensions: [],
  sim: null, simStep: -1, info: false, sourceList: false, edge: null,
};
function fromHash() {
  const p = new URLSearchParams(location.hash.slice(1));
  if (['map', 'trace', 'playground'].includes(p.get('mode'))) state.mode = p.get('mode');
  const s = p.get('scope');
  if (['system', 'cli', 'agent', 'services'].includes(s) || (s?.startsWith('module:') && M[s.slice(7)])) state.scope = s;
  if (D.flows.some(f => f.id === p.get('flow'))) state.flow = p.get('flow');
}
fromHash();
let G, camera = { x: 0, y: 0, z: 1 }, timer, drag, observer;
const positions = new Map();
const pointers = new Map();
let pinch, lastClick;
const activeFlow = () => D.flows.find(f => f.id === state.flow);
const graphKey = () => `${state.mode}:${state.mode === 'map' ? state.scope : state.mode === 'trace' ? state.flow : state.full + ':' + state.service}`;
function rememberPosition(n) { positions.set(graphKey() + ':' + n.id, { x: n.x, y: n.y }); }
function createGraph() {
  G = state.mode === 'map' ? architecture(state.scope, D)
    : state.mode === 'trace' ? traceGraph(activeFlow(), D)
      : playgroundGraph(state.full, state.service, state.extensions);
  G.nodes.forEach(n => {
    n.repo ||= M[n.module]?.repo || 'agent';
    Object.assign(n, positions.get(graphKey() + ':' + n.id) || {});
  });
}
function hash() {
  history.replaceState(null, '', '#' + new URLSearchParams({ mode: state.mode, scope: state.scope, flow: state.flow }));
}
function stop() { clearInterval(timer); timer = null; state.running = false; }
function change(next, fit = true) {
  stop(); Object.assign(state, { selected: null, edge: null, sourceList: false, sim: null, simStep: -1 }, next);
  hash(); createGraph(); shell(); if (fit) fitGraph(); else draw();
}
function shell() {
  observer?.disconnect();
  $('#app').innerHTML = `<div class="app">
    <header class="topbar">
      <button class="brand" id="home" aria-label="NemoCUA system map"><span class="brandmark">${icon('map')}</span>NemoCUA <small>ARCHITECTURE PLAYGROUND</small></button>
      <nav class="tabs" aria-label="Workspace">${[['map','map','Map'],['trace','trace','Trace'],['playground','lab','Playground']].map(([mode, glyph, title]) => `<button data-mode="${mode}" class="${state.mode === mode ? 'active' : ''}" aria-pressed="${state.mode === mode}">${icon(glyph)}${title}</button>`).join('')}</nav>
      <div class="top-actions"><span class="version"><i class="dot"></i>SOURCE SNAPSHOT</span>${button('provenance','info','Source commits')}${button('export','download','Export diagram as SVG')}${button('controls','help','Canvas controls')}</div>
    </header>
    <main class="board" id="board" aria-label="Interactive architecture diagram">
      <svg id="canvas" xmlns="http://www.w3.org/2000/svg" aria-label="${esc(G.title)} diagram" role="group"></svg>
      <div class="canvas-header">${header()}</div>
      <div class="explorer-rail">${button('library','layers','Component library',state.library ? 'active' : '')}${button('isolate','focus','Isolate selected connections',state.isolate ? 'active' : '')}${button('labels','label','Toggle edge labels',state.labels ? 'active' : '')}<span class="rail-divider"></span>${button('reset-layout','reset','Reset node positions')}</div>
      <div id="library-slot"></div><div id="inspector-slot"></div><div id="dock-slot"></div><div id="info-slot"></div><div id="edge-slot"></div>
      ${state.mode === 'playground' ? palette() : ''}
      <div class="canvas-footer"><div class="legend"><span><i></i>Request / control</span><span><i class="dashed"></i>Inference</span><span><i class="proposed"></i>Unverified / proposed</span></div><div class="zoom-control">${button('zoom-out','minus','Zoom out')}<output id="zoom-value">100%</output>${button('zoom-in','plus','Zoom in')}<span class="rail-divider"></span>${button('fit','fit','Fit diagram')}</div></div>
      <div class="hint">Drag to explore · double-click to drill in</div>
      <svg class="minimap" id="minimap" aria-label="Diagram minimap" role="button" tabindex="0"></svg>
    </main>
  </div>`;
  bindShell(); panels();
  observer = new ResizeObserver(() => { updateCamera(); drawMini(); });
  observer.observe($('#board'));
}
function header() {
  let crumbs = `<button data-scope="system">NemoCUA</button>`;
  if (state.mode === 'map' && state.scope !== 'system') {
    if (state.scope.startsWith('module:')) {
      const m = M[state.scope.slice(7)];
      crumbs += `<span>/</span><button data-scope="${m.repo}">${m.repo === 'agent' ? 'Agent' : m.repo === 'cli' ? 'CLI' : 'Services'}</button><span>/</span><button>${esc(G.title)}</button>`;
    } else crumbs += `<span>/</span><button>${esc(G.title)}</button>`;
  }
  if (state.mode === 'trace') crumbs += `<span>/</span><button>Execution trace</button>`;
  if (state.mode === 'playground') crumbs += `<span>/</span><button>What if?</button>`;
  let options;
  if (state.mode === 'map') options = [['system','System'],['cli','CLI'],['agent','Agent'],['services','Services']].map(([s, t]) => `<button data-scope="${s}" class="${state.scope === s ? 'active' : ''}">${t}</button>`).join('');
  else if (state.mode === 'trace') options = `<span class="sim-label">Illustrated flow</span><select id="flow" aria-label="Execution flow">${D.flows.map(f => `<option value="${f.id}" ${state.flow === f.id ? 'selected' : ''}>${f.name}</option>`).join('')}</select>`;
  else options = `<span class="sim-label">Simulation</span><button data-full="full" class="${state.full === 'full' ? 'active' : ''}">Full</button><button data-full="lite" class="${state.full === 'lite' ? 'active' : ''}">Lite</button><select id="service" aria-label="Target service">${['computer','browser','terminal'].map(s => `<option value="${s}" ${state.service === s ? 'selected' : ''}>${names[s][0]}</option>`).join('')}</select>`;
  return `<div class="breadcrumbs">${crumbs}</div><div class="view-controls">${options}</div>`;
}
function palette() {
  return `<div class="play-palette"><span class="palette-label">ADD AN EXTENSION</span>${Object.entries(features).map(([id, f]) => `<button data-extension="${id}" draggable="true" class="${state.extensions.includes(id) ? 'active' : ''}" title="${state.extensions.includes(id) ? 'Remove' : 'Add'} proposed ${f.name}">${state.extensions.includes(id) ? '−' : '+'} ${f.name}</button>`).join('')}</div>`;
}
function glyph(n) {
  if (n.kind === 'file') return paths.file;
  if (['computer','browser','ux'].includes(n.module)) return paths.window;
  if (['terminal','cli','entry','launcher'].includes(n.module)) return paths.terminal;
  if (['store','registry','result'].includes(n.id)) return paths.database;
  if (['gateway','auth'].includes(n.module)) return paths.shield;
  if (['router','http','sandbox'].includes(n.module)) return paths.link;
  if (['planner','executor','tools'].includes(n.module)) return paths.map;
  return paths.cpu;
}
function related() {
  const ids = new Set([state.selected]);
  G.edges.forEach(e => { if (e.a === state.selected) ids.add(e.b); if (e.b === state.selected) ids.add(e.a); });
  return ids;
}
function draw() {
  const svg = $('#canvas');
  if (!svg) return;
  const byId = Object.fromEntries(G.nodes.map(n => [n.id, n]));
  const nearby = related();
  const q = state.query.trim().toLowerCase();
  const result = state.mode === 'playground' ? simulate(G.path, state.disabled) : null;
  let svgText = `<defs><marker id="arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="5" markerHeight="5" orient="auto-start-reverse"><path d="M 1 1 L 9 5 L 1 9" fill="none" stroke="#8191a6" stroke-width="1.4"/></marker><marker id="arrow-green" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="5" markerHeight="5" orient="auto-start-reverse"><path d="M 1 1 L 9 5 L 1 9" fill="none" stroke="#b6e091" stroke-width="1.4"/></marker></defs><g id="viewport" transform="translate(${camera.x} ${camera.y}) scale(${camera.z})">`;
  for (const g of G.groups) {
    svgText += `<g class="group" ${g.scope ? `data-scope="${g.scope}" tabindex="0" role="button" aria-label="Open ${g.sub}"` : ''}><rect class="group-border" x="${g.x}" y="${g.y}" width="${g.w}" height="${g.h}"/><text class="group-title" x="${g.x+24}" y="${g.y+31}">${esc(g.name)}</text><text class="group-sub" x="${g.x+24}" y="${g.y+57}">${esc(g.sub)}</text>${g.scope ? `<text class="group-jump" x="${g.x+g.w-35}" y="${g.y+42}">↗</text>` : ''}</g>`;
  }
  for (let i = 0; i < G.edges.length; i++) {
    const e = G.edges[i], a = byId[e.a], b = byId[e.b];
    if (!a || !b) continue;
    const p = connection(a, b, e.side);
    const isRelated = e.a === state.selected || e.b === state.selected;
    const dim = state.isolate && state.selected && !isRelated;
    const traced = state.mode === 'trace' && i < state.step;
    const live = state.mode === 'trace' && i === state.step && state.running;
    const passed = state.mode === 'playground' && state.simStep > i && i < G.path.length - 1;
    const playLive = state.mode === 'playground' && state.simStep === i && state.running;
    const blocked = state.mode === 'playground' && state.sim && (state.disabled.includes(e.a) || state.disabled.includes(e.b));
    const labelWidth = e.label.length * 5.4 + 16;
    svgText += `<g class="edge ${e.kind || ''} ${isRelated ? 'related' : ''} ${dim ? 'dim' : ''} ${traced || passed ? 'passed' : ''} ${live || playLive ? 'live' : ''} ${blocked ? 'blocked' : ''}" data-edge="${i}"><path class="edge-line" d="${p.d}" marker-end="url(#${traced || passed || live || playLive ? 'arrow-green' : 'arrow'})"/><path class="edge-hit" d="${p.d}"/><title>${esc(a.name)} → ${esc(b.name)}${e.label ? ': ' + esc(e.label) : ''}</title>${state.labels && e.label ? `<g class="edge-tag" transform="translate(${p.lx},${p.ly})"><rect class="edge-label-bg" x="${-labelWidth/2}" y="-10" width="${labelWidth}" height="19"/><text class="edge-label" y="3">${esc(e.label)}</text></g>` : ''}</g>`;
  }
  for (const n of G.nodes) {
    const match = q && `${n.name} ${n.sub} ${M[n.module]?.name || ''} ${M[n.module]?.files.join(' ') || ''}`.toLowerCase().includes(q);
    const dim = (state.isolate && state.selected && !nearby.has(n.id)) || (q && !match);
    const off = state.mode === 'playground' && state.disabled.includes(n.id);
    const waiting = state.mode === 'playground' && state.sim && result.waiting.includes(n.id);
    const activeStep = state.mode === 'trace' && n.step === state.step || state.mode === 'playground' && state.simStep >= 0 && G.path[state.simStep] === n.id;
    const visited = state.mode === 'trace' && n.step < state.step || state.mode === 'playground' && state.simStep >= 0 && G.path.slice(0, state.simStep+1).includes(n.id);
    const label = n.name.length > 22 ? n.name.slice(0,20) + '…' : n.name;
    const sub = off ? 'Disconnected' : n.sub.length > 34 ? n.sub.slice(0,32) + '…' : n.sub;
    svgText += `<g data-node="${esc(n.id)}" role="button" tabindex="0" aria-label="${esc(n.name)}" aria-pressed="${n.id === state.selected}" class="graph-node repo-${n.repo} ${n.kind || ''} ${n.id === state.selected ? 'selected' : ''} ${dim ? 'dim' : ''} ${match ? 'match' : ''} ${off ? 'off' : ''} ${waiting ? 'waiting' : ''} ${activeStep ? 'active-step' : ''} ${visited ? 'visited' : ''}" transform="translate(${n.x},${n.y})"><title>${esc(n.name)}${n.source ? ' · double-click to read source' : ' · double-click to drill in'}</title><rect class="node-body" width="${n.w}" height="${n.h}" rx="11"/><rect class="node-icon-box" x="14" y="18" width="32" height="32" rx="8"/><g class="node-glyph" transform="translate(20,24) scale(.83)"><path d="${glyph(n)}"/></g><text class="node-name" x="57" y="34">${esc(label)}</text><text class="node-sub" x="16" y="63">${esc(sub)}</text><circle class="node-dot" cx="${n.w-15}" cy="${n.h-17}" r="2.5"/>${n.kind === 'file' && n.symbols !== null ? `<text class="node-count" x="${n.w-12}" y="13">${n.symbols} symbols</text>` : ''}${n.step !== undefined ? `<circle class="step-badge" cx="0" cy="0" r="12"/><text class="step-index" x="0" y="3.5">${n.step+1}</text>` : ''}</g>`;
  }
  svgText += '</g>';
  svg.innerHTML = svgText;
  updateCamera(); drawMini();
}
function updateCamera() {
  $('#viewport')?.setAttribute('transform', `translate(${camera.x} ${camera.y}) scale(${camera.z})`);
  if ($('#zoom-value')) $('#zoom-value').textContent = `${Math.round(camera.z*100)}%`;
}
function fitGraph() {
  const b = bounds(G), r = $('#board').getBoundingClientRect();
  const narrow = r.width < 650;
  const top = narrow ? 175 : state.mode === 'playground' ? 145 : 88;
  const bottom = state.mode === 'map' ? 64 : 160;
  const w = r.width - (narrow ? 70 : 155), h = r.height - top - bottom;
  const z = Math.max(.12, Math.min(1.4, w / b.w, h / b.h));
  camera = { z, x: (r.width - b.w*z)/2 - b.x*z + (narrow ? 12 : 10), y: top + (h-b.h*z)/2 - b.y*z };
  draw();
}
function zoom(factor, x, y) {
  const r = $('#board').getBoundingClientRect();
  x ??= r.width/2; y ??= r.height/2;
  const next = Math.max(.12, Math.min(3.5, camera.z * factor));
  const ratio = next/camera.z;
  camera.x = x - (x-camera.x)*ratio; camera.y = y - (y-camera.y)*ratio; camera.z = next;
  updateCamera(); drawMini();
}
function drawMini() {
  const mini = $('#minimap'); if (!mini) return;
  mini.style.visibility = state.selected || state.mode !== 'map' ? 'hidden' : 'visible';
  const b = bounds(G), r = $('#board').getBoundingClientRect();
  mini.setAttribute('viewBox', `${b.x} ${b.y} ${b.w} ${b.h}`);
  mini.innerHTML = G.nodes.map(n => `<rect class="mnode" x="${n.x}" y="${n.y}" width="${n.w}" height="${n.h}"/>`).join('') + `<rect class="mview" x="${-camera.x/camera.z}" y="${-camera.y/camera.z}" width="${r.width/camera.z}" height="${r.height/camera.z}"/>`;
}
function panels() {
  library(); inspector(); dock(); info();
}
function library() {
  const slot = $('#library-slot'); if (!slot) return;
  slot.innerHTML = state.library ? `<aside class="library"><input id="find-node" aria-label="Find component" placeholder="Find a component…" value="${esc(state.query)}">${['cli','agent','services'].map(repo => {
    const mods = D.modules.filter(m => m.repo === repo && `${m.name} ${m.summary} ${m.files.join(' ')}`.toLowerCase().includes(state.query.toLowerCase()));
    return mods.length ? `<h3>${repo === 'cli' ? 'CLI' : repo}</h3>${mods.map(m => `<button data-find="${m.id}"><i class="repo-dot ${repo}"></i>${esc(names[m.id]?.[0] || m.name)}</button>`).join('')}` : '';
  }).join('')}</aside>` : '';
  if ($('#find-node')) $('#find-node').oninput = e => {
    state.query = e.target.value; const pos = e.target.selectionStart;
    library(); draw(); $('#find-node').focus(); $('#find-node').setSelectionRange(pos,pos);
  };
  slot.querySelectorAll('[data-find]').forEach(b => b.onclick = () => {
    const id = b.dataset.find, current = G.nodes.find(n => n.module === id && n.kind !== 'file');
    state.query = ''; state.library = false;
    if (current) { selectNode(current.id); $('#library').classList.remove('active'); library(); }
    else { change({ mode: 'map', scope: M[id].repo, selected: id, library: false }); }
  });
}
function selectNode(id) {
  state.selected = id; state.edge = null; state.sourceList = false;
  const n = G.nodes.find(n => n.id === id);
  if (state.mode === 'trace' && n?.step !== undefined) { stop(); state.step = n.step; }
  draw(); inspector(); dock(); $('#edge-slot').innerHTML = '';
}
function inspector() {
  const slot = $('#inspector-slot');
  const n = G.nodes.find(n => n.id === state.selected);
  if (!n) { slot.innerHTML = ''; return; }
  const m = M[n.module];
  const simulation = state.mode === 'playground';
  const off = state.disabled.includes(n.id);
  const hasSources = Boolean(n.source || m?.files.length);
  slot.innerHTML = `<aside class="inspector"><div class="inspector-head"><div><small>${n.kind === 'proposal' ? 'Proposed extension' : n.kind === 'file' ? 'Source file' : esc(n.repo)}</small><h2>${esc(n.name)}</h2></div>${button('clear-selection','close','Close component')}</div>${n.kind === 'file' ? '' : `<p>${esc(n.kind === 'proposal' ? features[n.id.slice(4)]?.sub : m?.summary || n.sub)}</p>`}<div class="inspector-actions">${simulation && n.kind !== 'proposal' ? `<button id="disconnect" class="${off ? 'primary' : 'disconnect'}">${off ? 'Reconnect' : 'Disconnect'}</button>` : `<button id="drill" class="primary">${n.source ? 'Open source' : hasSources ? 'Drill in' : 'Connections'} ${icon(n.source ? 'code' : 'next')}</button>`}${hasSources ? `<button id="show-source">${icon('code')} Source</button>` : ''}${n.kind === 'proposal' ? '<button id="remove-extension">Remove</button>' : ''}</div>${state.sourceList && m ? `<div class="source-list">${m.files.map(f => `<button data-source="${esc(m.repo+':'+f)}">${esc(f)}</button>`).join('')}</div>` : ''}</aside>`;
  $('#clear-selection').onclick = clearSelection;
  if ($('#drill')) $('#drill').onclick = () => drill(n);
  if ($('#show-source')) $('#show-source').onclick = () => { if (n.source) openSource(n.source); else { state.sourceList = !state.sourceList; inspector(); } };
  if ($('#disconnect')) $('#disconnect').onclick = () => {
    stop(); state.disabled = off ? state.disabled.filter(x => x !== n.id) : [...state.disabled, n.id];
    state.sim = simulate(G.path, state.disabled); state.simStep = -1; draw(); inspector(); dock();
  };
  if ($('#remove-extension')) $('#remove-extension').onclick = () => extension(n.id.slice(4));
  slot.querySelectorAll('[data-source]').forEach(b => b.onclick = () => openSource(b.dataset.source));
}
function clearSelection() { state.selected = null; state.sourceList = false; state.edge = null; draw(); inspector(); $('#edge-slot').innerHTML = ''; }
function drill(n) {
  if (n.source) { openSource(n.source); return; }
  if (M[n.module]) change({ mode: 'map', scope: 'module:' + n.module, library: false, query: '' });
}
function dock() {
  const slot = $('#dock-slot');
  if (state.mode === 'map') { slot.innerHTML = ''; return; }
  if (state.mode === 'trace') {
    const f = activeFlow();
    slot.innerHTML = `<div class="trace-dock"><div class="transport">${button('previous','prev','Previous step', '')}<button id="play" class="icon primary" title="${state.running ? 'Pause' : 'Play'} trace" aria-label="${state.running ? 'Pause' : 'Play'} trace">${icon(state.running ? 'pause' : 'play')}</button>${button('next','next','Next step')}</div><div class="step-dots">${f.steps.map((s, i) => `<button data-step="${i}" class="${i === state.step ? 'current' : i < state.step ? 'past' : ''}" title="${esc(s[1])}" aria-label="Step ${i+1}: ${esc(s[1])}">${i+1}</button>`).join('')}</div><div class="step-caption"><small>${M[f.steps[state.step][0]].repo.toUpperCase()} · ${state.step+1}/${f.steps.length}</small>${esc(f.steps[state.step][1])}</div></div>`;
    $('#previous').disabled = state.step === 0; $('#next').disabled = state.step === f.steps.length-1;
    $('#previous').onclick = () => step(-1); $('#next').onclick = () => step(1); $('#play').onclick = play;
    slot.querySelectorAll('[data-step]').forEach(b => b.onclick = () => { stop(); state.step = Number(b.dataset.step); draw(); dock(); });
  } else {
    const r = state.sim;
    const text = state.running ? 'Tracing request…' : r ? r.success ? 'Path reaches task evidence' : `Blocked at ${names[r.blocked]?.[0] || r.blocked}` : 'Disconnect a node. Trace the impact.';
    slot.innerHTML = `<div class="play-dock"><button id="simulate" class="primary">${icon(state.running ? 'pause' : 'play')}${state.running ? 'Pause' : 'Run simulation'}</button><span id="sim-result" class="sim-result ${r && !state.running ? r.success ? 'success' : 'blocked' : ''}">${esc(text)}</span>${button('reset-sim','reset','Reset simulation')}</div>`;
    $('#simulate').onclick = runSimulation;
    $('#reset-sim').onclick = () => change({ disabled: [], extensions: [] });
  }
}
function step(delta) {
  stop(); state.step = Math.max(0, Math.min(activeFlow().steps.length-1, state.step+delta)); draw(); dock();
}
function play() {
  if (state.running) { stop(); draw(); dock(); return; }
  if (state.step === activeFlow().steps.length-1) state.step = 0;
  state.running = true;
  timer = setInterval(() => {
    if (state.step >= activeFlow().steps.length-1) stop(); else state.step++;
    draw(); dock();
  }, 1600);
  draw(); dock();
}
function runSimulation() {
  if (state.running) { stop(); draw(); dock(); return; }
  clearSelection(); state.sim = simulate(G.path, state.disabled); state.simStep = 0; state.running = true;
  timer = setInterval(() => {
    const end = state.sim.success ? G.path.length-1 : state.sim.stopIndex;
    if (state.simStep >= end) stop(); else state.simStep++;
    draw(); dock();
  }, 650);
  draw(); dock();
}
function extension(id) {
  if (!features[id]) return;
  const list = state.extensions.includes(id) ? state.extensions.filter(x => x !== id) : [...state.extensions, id];
  change({ extensions: list });
}
function info() {
  $('#info-slot').innerHTML = state.info ? `<aside class="repo-info">${Object.entries(D.repos).map(([key, r]) => `<div class="pin"><span><i class="repo-dot ${key}" style="display:inline-block"></i> ${key}${r.branch ? ' / ' + esc(r.branch) : ''}</span>${r.url && r.commit ? `<a href="${r.url}${key === 'cli' ? '/tree/' : '/-/tree/'}${r.commit}" target="_blank" rel="noreferrer"><code>${r.commit.slice(0,9)}</code></a>` : '<code>Architecture only</code>'}</div>`).join('')}<small>${esc(D.date)} · ${D.distribution === 'public' ? 'public architecture bundle' : 'static source snapshot'}<br>Simulations illustrate dependencies; no live tasks run.</small></aside>` : '';
}

function bindShell() {
  document.querySelectorAll('[data-mode]').forEach(b => b.onclick = () => change({ mode: b.dataset.mode, step: 0, library: false, query: '' }));
  document.querySelectorAll('.canvas-header [data-scope]').forEach(b => b.onclick = () => change({ mode: 'map', scope: b.dataset.scope }));
  document.querySelectorAll('[data-full]').forEach(b => b.onclick = () => change({ full: b.dataset.full, disabled: [] }));
  $('#home').onclick = () => change({ mode: 'map', scope: 'system', query: '', library: false });
  $('#library').onclick = () => { state.library = !state.library; $('#library').classList.toggle('active', state.library); library(); };
  $('#isolate').onclick = () => { state.isolate = !state.isolate; $('#isolate').classList.toggle('active', state.isolate); if (!state.selected && state.isolate) toast('Select a component to isolate its connections'); draw(); };
  $('#labels').onclick = () => { state.labels = !state.labels; $('#labels').classList.toggle('active', state.labels); draw(); };
  $('#reset-layout').onclick = () => { for (const key of positions.keys()) if (key.startsWith(graphKey()+':')) positions.delete(key); createGraph(); fitGraph(); };
  $('#fit').onclick = fitGraph; $('#zoom-in').onclick = () => zoom(1.2); $('#zoom-out').onclick = () => zoom(1/1.2);
  $('#controls').onclick = () => $('#help').showModal(); $('#provenance').onclick = () => { state.info = !state.info; info(); };
  $('#export').onclick = exportDiagram;
  if ($('#flow')) $('#flow').onchange = e => change({ flow: e.target.value, step: 0 });
  if ($('#service')) $('#service').onchange = e => change({ service: e.target.value, disabled: [] });
  document.querySelectorAll('[data-extension]').forEach(b => {
    b.onclick = () => extension(b.dataset.extension);
    b.ondragstart = e => e.dataTransfer.setData('text/plain', b.dataset.extension);
  });
  $('#board').ondragover = e => { if (state.mode === 'playground') e.preventDefault(); };
  $('#board').ondrop = e => {
    if (state.mode !== 'playground') return;
    e.preventDefault(); const id = e.dataTransfer.getData('text/plain');
    if (features[id] && !state.extensions.includes(id)) extension(id);
  };
  $('#minimap').onclick = fitGraph;
  $('#minimap').onkeydown = e => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); fitGraph(); } };
  bindCanvas();
}
function bindCanvas() {
  const svg = $('#canvas');
  svg.onwheel = e => {
    e.preventDefault(); const r = svg.getBoundingClientRect();
    zoom(Math.exp(-e.deltaY*.0015), e.clientX-r.left, e.clientY-r.top);
  };
  svg.onpointerdown = e => {
    if (e.button !== 0) return;
    pointers.set(e.pointerId, { x: e.clientX, y: e.clientY });
    if (pointers.size === 2) {
      const p = [...pointers.values()];
      pinch = { distance: Math.hypot(p[1].x-p[0].x, p[1].y-p[0].y), z: camera.z }; drag = null;
      return;
    }
    svg.setPointerCapture(e.pointerId);
    const el = e.target.closest('[data-node]'), n = el ? G.nodes.find(n => n.id === el.dataset.node) : null;
    drag = { pointer: e.pointerId, startX: e.clientX, startY: e.clientY, cam: { ...camera }, n, nx: n?.x, ny: n?.y, moved: false, target: e.target };
  };
  svg.onpointermove = e => {
    if (pointers.has(e.pointerId)) pointers.set(e.pointerId, { x: e.clientX, y: e.clientY });
    if (pinch && pointers.size === 2) {
      const p = [...pointers.values()], r = svg.getBoundingClientRect();
      const target = pinch.z * Math.hypot(p[1].x-p[0].x, p[1].y-p[0].y) / pinch.distance;
      zoom(target / camera.z, (p[0].x+p[1].x)/2-r.left, (p[0].y+p[1].y)/2-r.top); return;
    }
    if (!drag || drag.pointer !== e.pointerId) return;
    const dx = e.clientX-drag.startX, dy = e.clientY-drag.startY;
    if (Math.abs(dx)+Math.abs(dy) > 4) drag.moved = true;
    if (!drag.moved) return;
    svg.classList.add('dragging');
    if (drag.n) { drag.n.x = drag.nx + dx/camera.z; drag.n.y = drag.ny + dy/camera.z; draw(); }
    else { camera.x = drag.cam.x+dx; camera.y = drag.cam.y+dy; updateCamera(); drawMini(); }
  };
  svg.onpointerup = e => {
    pointers.delete(e.pointerId); if (pointers.size < 2) pinch = null;
    svg.classList.remove('dragging');
    if (!drag) return;
    const d = drag; drag = null;
    if (d.moved) { if (d.n) rememberPosition(d.n); return; }
    if (d.n) {
      const now = performance.now();
      if (lastClick?.id === d.n.id && now-lastClick.time < 380) { lastClick = null; drill(d.n); }
      else { lastClick = { id: d.n.id, time: now }; selectNode(d.n.id); }
      return;
    }
    const edgeElement = d.target.closest('[data-edge]');
    if (edgeElement) {
      const index = Number(edgeElement.dataset.edge), item = G.edges[index]; state.edge = index;
      const a = G.nodes.find(n => n.id === item.a), b = G.nodes.find(n => n.id === item.b);
      $('#edge-slot').innerHTML = `<aside class="edge-card"><div>${esc(a.name)} → ${esc(b.name)}<small>${esc(item.label || 'Component relationship')}</small></div>${button('close-edge','close','Close connection')}</aside>`;
      $('#close-edge').onclick = () => $('#edge-slot').innerHTML = ''; return;
    }
    if (!d.target.closest('.group[data-scope]')) clearSelection();
  };
  svg.onpointercancel = e => { pointers.delete(e.pointerId); pinch = null; drag = null; svg.classList.remove('dragging'); };
  svg.ondblclick = e => {
    e.preventDefault(); const n = e.target.closest('[data-node]');
    if (n) drill(G.nodes.find(x => x.id === n.dataset.node));
    else { const g = e.target.closest('.group[data-scope]'); if (g) change({ scope: g.dataset.scope }); }
  };
  svg.onkeydown = e => {
    const n = e.target.closest('[data-node]'), g = e.target.closest('.group[data-scope]');
    if (e.key === 'Enter' && n) { e.preventDefault(); selectNode(n.dataset.node); }
    if (e.key === 'Enter' && g) { e.preventDefault(); change({ scope: g.dataset.scope }); }
  };
}
function openSource(key) {
  const s = D.sources[key]; if (!s) return;
  if (typeof s.content !== 'string') {
    if (s.url) window.open(s.url, '_blank', 'noopener,noreferrer');
    return;
  }
  $('#source-body').innerHTML = `<div class="dialog-top"><div><h2>${esc(s.path)}</h2><small>${s.repo} · ${D.repos[s.repo].commit.slice(0,10)} · ${s.lines} lines</small></div>${button('close-source','close','Close source')}</div><div class="source-tools"><input id="source-find" aria-label="Find in source" placeholder="Find in file…"><select id="source-symbol" aria-label="Jump to symbol"><option value="1">Jump to symbol</option>${s.symbols.map(x => `<option value="${x.line}">${x.line} · ${esc(x.name)}</option>`).join('')}</select><a href="${s.url}" target="_blank" rel="noreferrer">Pinned source ↗</a></div><div class="source-code">${s.content.split('\n').map((line, i) => `<div class="code-line" id="line-${i+1}"><span>${i+1}</span><code>${esc(line)||' '}</code></div>`).join('')}</div>`;
  $('#source').showModal(); $('#close-source').onclick = () => $('#source').close();
  $('#source-find').oninput = e => {
    const q = e.target.value.toLowerCase();
    document.querySelectorAll('.code-line').forEach(el => el.classList.toggle('hit', !!q && el.querySelector('code').textContent.toLowerCase().includes(q)));
    $('.code-line.hit')?.scrollIntoView({ block: 'center' });
  };
  $('#source-symbol').onchange = e => {
    document.querySelectorAll('.code-line.target').forEach(el => el.classList.remove('target'));
    const el = $('#line-'+e.target.value); el?.classList.add('target'); el?.scrollIntoView({ block: 'center' });
  };
}
async function exportDiagram() {
  const svg = $('#canvas').cloneNode(true), b = bounds(G);
  svg.setAttribute('viewBox', `${b.x} ${b.y} ${b.w} ${b.h}`); svg.setAttribute('width', b.w); svg.setAttribute('height', b.h);
  svg.querySelector('#viewport').removeAttribute('transform');
  const style = document.createElementNS('http://www.w3.org/2000/svg', 'style');
  style.textContent = await (await fetch('style.css')).text();
  svg.prepend(style);
  const bg = document.createElementNS('http://www.w3.org/2000/svg', 'rect');
  for (const [key, value] of Object.entries({ x:b.x, y:b.y, width:b.w, height:b.h, fill:'#111419' })) bg.setAttribute(key, value);
  svg.insertBefore(bg, svg.querySelector('#viewport'));
  // Export ignores on-screen focus dimming and omits interactive affordances.
  svg.querySelectorAll('.dim').forEach(el => el.classList.remove('dim'));
  const url = URL.createObjectURL(new Blob([new XMLSerializer().serializeToString(svg)], { type: 'image/svg+xml' }));
  const a = document.createElement('a'); a.href = url; a.download = `nemocua-${state.mode}-${state.scope.replace(':','-')}.svg`; a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000); toast('Diagram exported');
}
function toast(message) { $('#toast').textContent = message; $('#toast').style.display = 'block'; setTimeout(() => $('#toast').style.display = 'none', 2200); }
document.querySelectorAll('[data-close]').forEach(b => b.onclick = () => document.getElementById(b.dataset.close).close());
document.addEventListener('keydown', e => {
  if ($('dialog[open]') || ['INPUT','TEXTAREA','SELECT'].includes(document.activeElement.tagName)) return;
  if (e.key === 'Escape') { clearSelection(); return; }
  if (e.key.toLowerCase() === 'f') { e.preventDefault(); fitGraph(); }
  if (e.key === ' ' && state.mode !== 'map' && document.activeElement.tagName !== 'BUTTON') { e.preventDefault(); state.mode === 'trace' ? play() : runSimulation(); }
  if (state.mode === 'trace' && ['ArrowLeft','ArrowRight'].includes(e.key)) { e.preventDefault(); step(e.key === 'ArrowRight' ? 1 : -1); }
});
window.addEventListener('hashchange', () => { stop(); fromHash(); state.selected = null; createGraph(); shell(); fitGraph(); });
createGraph(); shell(); fitGraph(); hash();
