import {readFile, writeFile} from 'node:fs/promises';

const root = new URL('../static/explorer/', import.meta.url);
const data = JSON.parse(await readFile(new URL('knowledge.json', root), 'utf8'));
const code = await readFile(new URL('graph.js', root), 'utf8');
const {architecture, connection} = await import('data:text/javascript;base64,' + Buffer.from(code).toString('base64'));
const graph = architecture('system', data);
const nodes = Object.fromEntries(graph.nodes.map(n => [n.id, n]));
const escape = text => String(text).replace(/[&<>"']/g, c => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&apos;'}[c]));
const colors = {cli: '#b6e091', agent: '#99baf3', services: '#c5b0ed'};
let svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1280 866" role="img" aria-labelledby="title desc">
<title id="title">NemoCUA architecture explorer</title>
<desc id="desc">The operator CLI manages the OpenShell gateway. The sandbox harness plans and runs agent tasks. Tools call computer, browser and terminal services on a target machine. Inference returns through the model router. Open the interactive explorer to drill into each layer.</desc>
<defs>
<pattern id="dots" width="22" height="22" patternUnits="userSpaceOnUse"><circle cx="1" cy="1" r=".7" fill="#303945"/></pattern>
<marker id="arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="5" markerHeight="5" orient="auto"><path d="M1 1L9 5L1 9" fill="none" stroke="#8797ac" stroke-width="1.4"/></marker>
</defs>
<rect width="1280" height="866" rx="18" fill="#111419"/>
<rect x="1" y="1" width="1278" height="864" rx="18" fill="url(#dots)" stroke="#38424e"/>
<g font-family="-apple-system, BlinkMacSystemFont, Segoe UI, sans-serif">
<path d="M18 1H1262Q1279 1 1279 18V87H1V18Q1 1 18 1" fill="#1a1e25"/>
<text x="40" y="42" font-size="24" font-weight="700" fill="#e4eaf2">NemoCUA</text>
<text x="40" y="65" font-size="13" fill="#99a6b8">Architecture explorer</text>
<rect x="875" y="24" width="82" height="39" rx="8" fill="#303b2c"/>
<text x="916" y="49" text-anchor="middle" font-size="14" fill="#b6e091">Map</text>
<text x="1013" y="49" text-anchor="middle" font-size="14" fill="#99a6b8">Trace</text>
<text x="1138" y="49" text-anchor="middle" font-size="14" fill="#99a6b8">Playground</text>
<g transform="translate(35 91)">
`;
for (const g of graph.groups) {
  svg += `<rect x="${g.x}" y="${g.y}" width="${g.w}" height="${g.h}" rx="17" fill="#181d24" stroke="#425064" stroke-dasharray="5 5"/>
<text x="${g.x + 24}" y="${g.y + 30}" fill="#8e9eb2" font-size="11" letter-spacing="1.6">${escape(g.name)}</text>
<text x="${g.x + 24}" y="${g.y + 57}" fill="#d4dce7" font-size="17" font-weight="600">${escape(g.sub)}</text>
<text x="${g.x + g.w - 35}" y="${g.y + 44}" fill="#8e9eb2" font-size="20">↗</text>\n`;
}
for (const e of graph.edges) {
  const p = connection(nodes[e.a], nodes[e.b], e.side);
  const width = e.label.length * 5.7 + 14;
  svg += `<path d="${p.d}" fill="none" stroke="${e.kind === 'inference' ? '#b2a1d2' : '#778aa3'}" stroke-width="1.7" ${e.kind === 'inference' ? 'stroke-dasharray="5 4"' : ''} marker-end="url(#arrow)"/>
<rect x="${p.lx - width / 2}" y="${p.ly - 10}" width="${width}" height="21" rx="4" fill="#111419" stroke="#303a47"/>
<text x="${p.lx}" y="${p.ly + 4}" text-anchor="middle" fill="#a6b6ca" font-size="10">${escape(e.label)}</text>\n`;
}
for (const n of graph.nodes) {
  svg += `<g transform="translate(${n.x} ${n.y})">
<rect width="${n.w}" height="${n.h}" rx="11" fill="#222a34" stroke="#506079"/>
<rect x="16" y="20" width="4" height="40" rx="2" fill="${colors[n.repo]}"/>
<text x="33" y="33" fill="#e4eaf2" font-size="15" font-weight="600">${escape(n.name)}</text>
<text x="33" y="54" fill="#9fadc0" font-size="11">${escape(n.sub)}</text>
</g>\n`;
}
svg += `</g>
<text x="64" y="814" fill="#9baabd" font-size="13">${graph.groups.length} layers</text><circle cx="134" cy="809" r="2" fill="#627286"/>
<text x="149" y="814" fill="#9baabd" font-size="13">${data.modules.length} components</text><circle cx="264" cy="809" r="2" fill="#627286"/>
<text x="279" y="814" fill="#9baabd" font-size="13">${data.flows.length} flows</text><circle cx="346" cy="809" r="2" fill="#627286"/>
<text x="361" y="814" fill="#9baabd" font-size="13">Full / Lite simulations</text>
<rect x="913" y="790" width="298" height="44" rx="9" fill="#b6e091"/>
<text x="1062" y="818" text-anchor="middle" fill="#1c2915" font-size="15" font-weight="600">Explore the architecture ↗</text>
</g></svg>
`;
for (const file of ['../static/img/architecture-explorer.svg', '../../docs/architecture-explorer.svg']) {
  await writeFile(new URL(file, import.meta.url), svg);
}
console.log('Updated the README and documentation SVG previews.');
