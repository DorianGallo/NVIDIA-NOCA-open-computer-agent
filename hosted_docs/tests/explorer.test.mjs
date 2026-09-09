import test from 'node:test';
import assert from 'node:assert/strict';
import {readFile, readdir} from 'node:fs/promises';

const root = new URL('../static/explorer/', import.meta.url);
const read = file => readFile(new URL(file, root), 'utf8');
const data = JSON.parse(await read('knowledge.json'));
const graph = await import('data:text/javascript;base64,' + Buffer.from(await read('graph.js')).toString('base64'));
const keys = (object, allowed) => assert.deepEqual(Object.keys(object).sort(), [...allowed].sort());
const publicPath = /^(cmd|internal|docs)\/[a-zA-Z0-9_./-]+$/;

test('only the public browser asset allowlist ships', async () => {
  const files = await readdir(root);
  assert.deepEqual(files.sort(), ['app.js', 'graph.js', 'index.html', 'knowledge.json', 'style.css']);
  for (const file of files) {
    assert.doesNotMatch(await read(file), /gitlab-master|inference-api\.nvidia\.com|\/Users\/|\/private\/tmp|main-cli|main-ax/);
  }
});

test('public data contains only architecture and public CLI source links', () => {
  keys(data, ['distribution', 'date', 'repos', 'modules', 'flows', 'sources']);
  assert.equal(data.distribution, 'public');
  assert.match(data.date, /^\d{4}-\d{2}-\d{2}$/);
  keys(data.repos, ['cli', 'agent', 'services']);
  keys(data.repos.cli, ['name', 'branch', 'commit', 'url']);
  assert.match(data.repos.cli.commit, /^[a-f0-9]{40}$/);
  assert.equal(data.repos.cli.url, 'https://github.com/NVIDIA/NemoCUA');
  for (const repo of ['agent', 'services']) keys(data.repos[repo], ['name']);
  for (const m of data.modules) {
    keys(m, ['id', 'name', 'repo', 'summary', 'files']);
    assert.ok(Object.hasOwn(data.repos, m.repo));
    if (m.repo !== 'cli') assert.deepEqual(m.files, [], 'Internal files must be omitted');
    for (const file of m.files) assert.ok(data.sources['cli:' + file]);
  }
  for (const [id, source] of Object.entries(data.sources)) {
    keys(source, ['repo', 'path', 'url']);
    assert.equal(source.repo, 'cli');
    assert.equal(id, 'cli:' + source.path);
    assert.match(source.path, publicPath);
    assert.ok(!source.path.includes('..'));
    assert.equal(source.url, `${data.repos.cli.url}/blob/${data.repos.cli.commit}/${source.path}`);
  }
  for (const flow of data.flows) {
    keys(flow, ['id', 'name', 'steps']);
    for (const step of flow.steps) {
      assert.equal(step.length, 2);
      assert.ok(step.every(value => typeof value === 'string'));
    }
  }
});

test('every public drill-down and trace has connected, resolvable nodes', () => {
  const components = new Set(data.modules.map(m => m.id));
  assert.equal(components.size, data.modules.length);
  const check = g => {
    assert.ok(g.nodes.length > 0);
    const ids = new Set(g.nodes.map(n => n.id));
    assert.equal(ids.size, g.nodes.length);
    for (const n of g.nodes) {
      assert.ok(components.has(n.module));
      if (n.source) assert.ok(data.sources[n.source]);
      assert.ok(Number.isFinite(n.x) && Number.isFinite(n.y));
    }
    for (const e of g.edges) assert.ok(ids.has(e.a) && ids.has(e.b));
  };
  for (const scope of ['system', 'cli', 'agent', 'services', ...data.modules.map(m => 'module:' + m.id)]) {
    check(graph.architecture(scope, data));
  }
  for (const m of data.modules.filter(m => !m.files.length)) {
    const g = graph.architecture('module:' + m.id, data);
    assert.ok(g.nodes.some(n => n.id === m.id));
    assert.ok(g.edges.length > 0, m.id + ' should show component connections');
    assert.ok(g.nodes.every(n => !n.source));
  }
  for (const flow of data.flows) check(graph.traceGraph(flow, data));
});

test('README and documentation use the same non-scripted SVG preview', async () => {
  const preview = await readFile(new URL('../../docs/architecture-explorer.svg', import.meta.url), 'utf8');
  assert.equal(preview, await readFile(new URL('../static/img/architecture-explorer.svg', import.meta.url), 'utf8'));
  assert.match(preview, /<svg/);
  assert.doesNotMatch(preview, /<script|<foreignObject|\son\w+=/i);
});
