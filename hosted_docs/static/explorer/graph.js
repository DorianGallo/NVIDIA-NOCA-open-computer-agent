// Curated architectural relationships. Coordinates are presentation, not runtime data.
const short = {
  cli: ['NemoCUA CLI', 'commands · configuration'],
  launcher: ['Task launcher', 'sandbox exec'],
  gateway: ['Managed gateway', 'OpenShell lifecycle'],
  sandbox: ['Sandbox link', 'URLs · CA · policy'],
  vm: ['Target provisioner', 'Multipass / SSH'],
  registry: ['Resource state', '~/.nemocua'],
  router: ['Model router', 'X-Model-Id → provider'],
  ux: ['Operator UI', 'TUI · desktop proxy'],
  entry: ['Harness entrypoint', 'run_with_harness.py'],
  harness: ['Harness', 'task ID · checkpoint'],
  store: ['Task store', 'JSON · events.jsonl'],
  planner: ['Planner', 'dependency graph'],
  executor: ['Executor', 'workers · exclusivity'],
  loop: ['Agent loop', 'observe → think → act'],
  tools: ['Tool collection', 'computer · browser · terminal'],
  llm: ['Model client', 'inference · parser'],
  http: ['Service client', 'HTTP(S) · bearer'],
  lite: ['Lite session', 'external decisions'],
  feedback: ['Human feedback', 'respond · inject'],
  observe: ['Run recorder', 'events · artifacts'],
  computer: ['Computer', 'HTTP :8000'],
  browser: ['Browser', 'HTTPS :8001'],
  terminal: ['Terminal', 'HTTPS :8002'],
  auth: ['Service admission', 'bearer · packaged TLS'],
  interaction: ['Interaction API', 'integration unverified'],
  platform: ['Native adapters', 'UIA · AT-SPI · macOS'],
};
export const names = short;
function node(id, x, y, extra = {}) {
  return { id, module: id, name: short[id]?.[0] || id, sub: short[id]?.[1] || '', x, y, w: 224, h: 80, ...extra };
}
function edge(a, b, label = '', extra = {}) { return { id: `${a}-${b}`, a, b, label, ...extra }; }
function group(id, name, sub, x, y, w, h, scope) { return { id, name, sub, x, y, w, h, scope }; }
export function architecture(scope, data) {
  const moduleMap = Object.fromEntries(data.modules.map(m => [m.id, m]));
  let g;
  if (scope === 'system') {
    g = {
      title: 'System',
      groups: [
        group('host', 'OPERATOR HOST', 'NemoCUA CLI', 30, 30, 300, 650, 'cli'),
        group('sandbox', 'AGENT SANDBOX', data.distribution === 'public' ? 'NeMoCUA agent' : 'NVLumina', 435, 30, 340, 650, 'agent'),
        group('target', 'TARGET MACHINE', 'NemoCUA services', 880, 30, 300, 650, 'services'),
      ],
      nodes: [node('cli', 68, 130), node('gateway', 68, 295), node('router', 68, 530),
        node('harness', 493, 130), node('planner', 493, 265), node('loop', 493, 400), node('tools', 493, 535),
        node('computer', 918, 185), node('browser', 918, 360), node('terminal', 918, 535)],
      edges: [edge('cli', 'gateway', 'lifecycle'), edge('gateway', 'harness', 'sandbox exec'),
        edge('harness', 'planner', 'plan'), edge('planner', 'loop', 'scheduled workers'),
        edge('loop', 'tools', 'tool call'), edge('loop', 'router', 'inference.local', { kind: 'inference' }),
        edge('tools', 'computer', 'REST', { kind: 'service' }), edge('tools', 'browser', 'REST', { kind: 'service' }),
        edge('tools', 'terminal', 'REST', { kind: 'service' })],
    };
  } else if (scope === 'cli') {
    g = {
      title: 'CLI', groups: [group('cli-boundary', 'OPERATOR HOST', 'Go / Cobra', 10, 20, 1100, 650)],
      nodes: [node('cli', 425, 100), node('ux', 60, 100), node('launcher', 60, 300), node('gateway', 425, 300),
        node('router', 790, 100), node('vm', 790, 300), node('registry', 60, 525), node('sandbox', 425, 525)],
      edges: [edge('ux', 'cli', 'operator intent'), edge('cli', 'launcher', 'task'), edge('cli', 'gateway', 'lifecycle'),
        edge('cli', 'vm', 'provision'), edge('cli', 'router', 'routes'), edge('gateway', 'sandbox', 'policy'),
        edge('vm', 'sandbox', 'target config'), edge('registry', 'sandbox', 'resource records')],
    };
  } else if (scope === 'agent') {
    g = {
      title: 'Agent', groups: [group('runtime', 'DURABLE RUNTIME', 'Task control', 10, 20, 300, 880),
        group('workers', 'WORKFLOW + WORKERS', 'Planning & execution', 370, 20, 680, 660),
        group('external-control', 'SERVICE TRANSPORT', 'Full + Lite', 370, 720, 680, 180)],
      nodes: [node('entry', 48, 110), node('harness', 48, 290), node('store', 48, 485), node('feedback', 48, 720),
        node('planner', 420, 110), node('executor', 760, 110), node('loop', 760, 290), node('tools', 760, 485),
        node('llm', 420, 290), node('observe', 420, 485), node('lite', 420, 780), node('http', 760, 780)],
      edges: [edge('entry', 'harness', 'dispatch'), edge('harness', 'store', 'persist / restore'),
        edge('harness', 'planner', 'workflow'), edge('planner', 'executor', 'DAG'), edge('executor', 'loop', 'subprocess'),
        edge('loop', 'tools', 'dispatch'), edge('loop', 'llm', 'model request', { kind: 'inference' }),
        edge('loop', 'observe', 'record'), edge('harness', 'feedback', 'control', { side: 'left' }),
        edge('tools', 'http', 'service call', { kind: 'service' }), edge('lite', 'http', 'direct request', { kind: 'service' })],
    };
  } else if (scope === 'services') {
    g = {
      title: 'Services', groups: [group('classic', 'LINKED SERVICES', 'Current CLI path', 15, 20, 1070, 420),
        group('next', 'INDEPENDENT SUBSYSTEM', 'CLI integration unverified', 15, 485, 1070, 205)],
      nodes: [node('auth', 440, 95), node('computer', 70, 290), node('browser', 440, 290), node('terminal', 800, 290),
        node('interaction', 250, 565, { kind: 'unverified' }), node('platform', 700, 565, { kind: 'unverified' })],
      edges: [edge('auth', 'computer', 'admission'), edge('auth', 'browser', 'admission'), edge('auth', 'terminal', 'admission'),
        edge('interaction', 'platform', 'typed dispatch', { kind: 'unverified' })],
    };
  } else {
    const id = scope.replace('module:', '');
    const m = moduleMap[id] || moduleMap.cli;
    const files = m.files;
    if (!files.length) {
      const base = architecture(m.repo, data);
      const neighbors = new Set([m.id]);
      base.edges.forEach(e => {
        if (e.a === m.id) neighbors.add(e.b);
        if (e.b === m.id) neighbors.add(e.a);
      });
      return {
        title: short[m.id]?.[0] || m.name,
        groups: [],
        nodes: base.nodes.filter(n => neighbors.has(n.id)),
        edges: base.edges.filter(e => neighbors.has(e.a) && neighbors.has(e.b)),
      };
    }
    const left = files.slice(0, Math.ceil(files.length / 2));
    const right = files.slice(left.length);
    const height = Math.max(500, Math.max(left.length, right.length) * 155 + 130);
    const centerY = height / 2 - 40;
    g = {
      title: short[m.id]?.[0] || m.name,
      groups: [group('files', m.repo.toUpperCase(), 'Implementation files', 10, 20, 1140, height)],
      nodes: [node(m.id, 445, centerY)], edges: [],
    };
    for (const [col, list] of [[0, left], [1, right]]) {
      list.forEach((file, i) => {
        const key = m.repo + ':' + file;
        const source = data.sources[key];
        const id = 'file-' + col + '-' + i;
        g.nodes.push(node(id, col ? 815 : 60, 115 + i * 155, { name: file.split('/').pop(), sub: file.split('/').slice(0, -1).join('/') || 'repository root', source: key, module: m.id, kind: 'file', symbols: source?.symbols?.length ?? null }));
        g.edges.push(edge(m.id, id, '', { kind: 'contains' }));
      });
    }
  }
  for (const n of g.nodes) n.repo = moduleMap[n.module]?.repo || 'external';
  return g;
}
export function traceGraph(flow, data) {
  const cols = Math.min(flow.steps.length, 4);
  const g = { title: flow.name, groups: [], nodes: [], edges: [] };
  flow.steps.forEach(([id, label], i) => {
    const row = Math.floor(i / cols);
    const col = row % 2 ? cols - 1 - i % cols : i % cols;
    const module = data.modules.find(m => m.id === id);
    g.nodes.push(node(`step-${i}`, 40 + col * 295, 95 + row * 210, { module: id, name: short[id][0], sub: label, step: i, repo: module.repo }));
    if (i) g.edges.push(edge(`step-${i-1}`, `step-${i}`, `${i}`, { kind: 'trace' }));
  });
  return g;
}
const featureChoices = {
  viewer: { name: 'Run viewer', sub: 'proposed · read artifacts', module: 'observe', attach: 'result', repo: 'agent' },
  adapter: { name: 'Semantic adapter', sub: 'proposed · capability gate', module: 'interaction', attach: 'tools', repo: 'agent' },
  doctor: { name: 'Compatibility doctor', sub: 'proposed · preflight', module: 'launcher', attach: 'cli', repo: 'cli' },
};
export const features = featureChoices;
export function playgroundGraph(mode, service, extensions = []) {
  const nodes = [node('cli', 50, 115), node('gateway', 50, 310),
    node('tools', 730, 310), node(service, 1060, 310),
    node('result', 730, 505, { name: 'Task evidence', sub: mode === 'lite' ? 'session events' : 'status · result · events', module: mode === 'lite' ? 'lite' : 'store' })];
  const path = mode === 'full'
    ? ['cli', 'gateway', 'harness', 'planner', 'loop', 'router', 'loop', 'tools', service, 'result']
    : ['cli', 'gateway', 'lite', 'tools', service, 'result'];
  if (mode === 'full') nodes.push(node('harness', 390, 115), node('planner', 730, 115), node('loop', 390, 310), node('router', 50, 505));
  else nodes.push(node('lite', 390, 310));
  const edges = [];
  path.slice(1).forEach((b, i) => {
    const a = path[i];
    edges.push(edge(a, b, a === 'router' ? 'model response' : b === 'router' ? 'inference' : b === service ? 'HTTP(S)' : '', { kind: a === 'router' || b === 'router' ? 'inference' : 'service', side: a === 'router' ? 'response' : undefined }));
  });
  const groups = [group('lab-host', 'HOST', '', 15, 40, 300, 605), group('lab-agent', 'AGENT SANDBOX', mode === 'lite' ? 'Lite session' : 'Full runtime', 355, 40, 635, 605), group('lab-target', 'TARGET', '', 1025, 40, 300, 605)];
  extensions.forEach((id, i) => {
    const f = featureChoices[id];
    if (!f) return;
    nodes.push(node('ext-' + id, 55 + i * 400, 775, { ...f, kind: 'proposal' }));
    edges.push(edge(f.attach, 'ext-' + id, 'proposed integration', { kind: 'proposal' }));
  });
  if (extensions.length) groups.push(group('extensions', 'YOUR EXTENSIONS', 'Hypothetical connections', 15, 705, 1310, 195));
  return { title: 'Playground', nodes, edges, groups, path };
}
// A deterministic teaching model, not an infrastructure health check.
export function simulate(path, disabled = []) {
  const down = new Set(disabled);
  const firstBlocked = path.findIndex(id => down.has(id));
  const reached = new Set(firstBlocked < 0 ? path : path.slice(0, firstBlocked));
  const waiting = new Set(firstBlocked < 0 ? [] : path.slice(firstBlocked + 1).filter(id => !reached.has(id) && !down.has(id)));
  return { blocked: firstBlocked < 0 ? null : path[firstBlocked], stopIndex: firstBlocked, reached: [...reached], waiting: [...waiting], success: firstBlocked < 0 };
}
export function bounds(g) {
  const boxes = [...g.groups, ...g.nodes];
  return { x: Math.min(...boxes.map(n => n.x)) - 30, y: Math.min(...boxes.map(n => n.y)) - 35,
    w: Math.max(...boxes.map(n => n.x + n.w)) - Math.min(...boxes.map(n => n.x)) + 60,
    h: Math.max(...boxes.map(n => n.y + n.h)) - Math.min(...boxes.map(n => n.y)) + 90 };
}
export function connection(a, b, side) {
  let sx, sy, ex, ey, d, lx, ly;
  const dx = b.x - a.x, dy = b.y - a.y;
  if (side === 'response') {
    sx = a.x + a.w; sy = a.y + a.h * .8; ex = b.x; ey = b.y + b.h * .8;
    const mid = (sx + ex) / 2;
    d = `M ${sx} ${sy} C ${mid} ${sy}, ${mid} ${ey}, ${ex} ${ey}`; lx = mid; ly = (sy + ey) / 2;
  } else if (side === 'left') {
    sx = a.x; sy = a.y + a.h / 2; ex = b.x; ey = b.y + b.h / 2;
    const bend = Math.min(a.x, b.x) - 28;
    d = `M ${sx} ${sy} C ${bend} ${sy}, ${bend} ${ey}, ${ex} ${ey}`; lx = bend; ly = (sy + ey) / 2;
  } else if (Math.abs(dx) < 50) {
    sx = a.x + a.w / 2; sy = a.y + (dy >= 0 ? a.h : 0); ex = b.x + b.w / 2; ey = b.y + (dy >= 0 ? 0 : b.h);
    const mid = (sy + ey) / 2;
    d = `M ${sx} ${sy} C ${sx} ${mid}, ${ex} ${mid}, ${ex} ${ey}`; lx = (sx + ex) / 2; ly = mid;
  } else {
    sx = a.x + (dx > 0 ? a.w : 0); sy = a.y + a.h / 2; ex = b.x + (dx > 0 ? 0 : b.w); ey = b.y + b.h / 2;
    const mid = (sx + ex) / 2;
    d = `M ${sx} ${sy} C ${mid} ${sy}, ${mid} ${ey}, ${ex} ${ey}`; lx = mid; ly = (sy + ey) / 2;
  }
  return { d, lx, ly };
}
