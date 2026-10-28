# Patched deepmerge

Based on the published MIT-licensed `deepmerge@4.3.1` npm package. The CommonJS
bundle includes its upstream `is-mergeable-object` implementation. The upstream
license and TypeScript declarations are retained unchanged.

Local version: `4.3.1-nemocua.1`. This is a local patch, not an upstream release.

## Security change

[GHSA-gcqx-w48m-w2h4](https://github.com/advisories/GHSA-gcqx-w48m-w2h4)
has no published patched release as of 2026-10-28. All three writes to the merge
result now use `Object.defineProperty` to create own data properties instead of
invoking inherited setters. This prevents `__proto__` keys copied from either
input from changing the returned object's prototype, including null-prototype
sources/targets and nested merges. Existing source-key safety checks are retained.

Only the CommonJS entrypoint used by SVGR is shipped; the UMD bundle and upstream
build tooling are omitted. Run `npm run check:deepmerge-prototype` in `hosted_docs`
to verify the installed package and its resolution from SVGR. Replace this local
package and override when an upstream release fixes the advisory.
