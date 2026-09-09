# NeMoCUA CLI Docusaurus Docs

This directory contains the NeMoCUA Docusaurus documentation site.

## Local development

```bash
npm ci
npm run start
```

## Production build

```bash
npm run build
npm run serve
```

The GitHub Actions CI workflow runs the production build. A public documentation deployment workflow and URL will be selected separately before publication.

## Architecture playground

From the repository root:

```bash
cd hosted_docs
npm ci
npm run build
npm run serve -- --host 127.0.0.1 --port 4174
```

Open **[the interactive explorer](http://127.0.0.1:4174/NemoCUA/explorer/)**, or choose **Explorer** in the documentation navbar. Maps support pan, zoom, component drill-down and public CLI source links. Trace animates five curated flows; Playground simulates Full/Lite paths, failures and proposed extensions. It does not run infrastructure or models.

GitHub README rendering cannot run the explorer's JavaScript. For this local trial, both the root README's static SVG preview and its "Try" link open `http://127.0.0.1:4174/NemoCUA/explorer/` directly. Start the server above before opening either link. Before publishing, change both links to the hosted site's `/NemoCUA/explorer/` URL. The current site configuration targets `https://nvidia.github.io/NemoCUA/`; this local integration does not deploy or enable GitHub Pages.

### Updating the explorer

The explorer is maintained in this repository under `hosted_docs/static/explorer/`. No additional repository is needed to run, build, or update it.

- `index.html`: application shell.
- `app.js` and `style.css`: diagram interactions and appearance.
- `graph.js`: component relationships, diagram layouts, and simulation behavior.
- `knowledge.json`: curated components, trace flows, and public CLI source links pinned to a commit.

Edit those files directly. After changing the system diagram, regenerate both SVG previews and build the site from the repository root:

```bash
node hosted_docs/scripts/render-explorer-preview.mjs
npm --prefix hosted_docs run build
```

Keep the dataset limited to architecture metadata and public CLI source links. It must not contain embedded source code, internal repository URLs, internal branches and commits, or local paths. Agent and services components show their connections instead of internal files.

`npm run test:explorer` (from `hosted_docs/`) checks the shipped asset allowlist, public data schema, graph references, and matching SVG previews. It runs automatically before every production build. The preview generator updates both `docs/architecture-explorer.svg` and `hosted_docs/static/img/architecture-explorer.svg`.
