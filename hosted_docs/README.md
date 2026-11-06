# NeMoCUA documentation

## Requirements

- Node.js 22 or newer, with npm.
- pnpm on your `PATH`; Fern uses it to prepare the preview runtime.
- Internet access to install dependencies and download the preview runtime on first use.

Install pnpm if needed:

```bash
npm install -g pnpm@10.11.0
```

## Local preview

From the repository root:

```bash
cd hosted_docs
npm ci
npm start
```

Open **http://localhost:3000/nemocua**. Fern reloads page and configuration changes automatically. Stop the server with Ctrl+C.

To load the configured shared theme, authenticate with an account that has access:

```bash
npx fern login
```

You can also supply a `FERN_TOKEN` environment variable. Without theme access, the local preview uses Fern’s default theme.

## Validate changes

From `hosted_docs`:

```bash
npm run build
```

This validates configuration, MDX, and internal links. It does not publish the site or generate a static build directory. Without authentication, checks against previously published URLs may be skipped.

Pages are in `docs/`, navigation is in `docs/index.yml`, media is in `assets/`, and Fern configuration is in `fern/`.

See [Fern’s local preview documentation](https://buildwithfern.com/learn/docs/preview-publish/preview-changes) for details.
