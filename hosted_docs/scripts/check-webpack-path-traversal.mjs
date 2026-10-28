// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import path from 'node:path';

const require = createRequire(import.meta.url);
const requireFromServer = createRequire(require.resolve('webpack-dev-server'));
const requireFromMiddleware = createRequire(
  requireFromServer.resolve('webpack-dev-middleware'),
);
const getFilenameFromUrl = requireFromMiddleware('./utils/getFilenameFromUrl');
const {Volume, createFsFromVolume} = requireFromMiddleware('memfs');

// Keep every file in memory, including the private sibling used by the attack.
const outputPath = path.resolve('/webpack-output/public');
const outputFileSystem = createFsFromVolume(Volume.fromJSON({
  [path.join(outputPath, 'app.js')]: 'asset',
  [path.join(outputPath, 'nested', 'app.js')]: 'nested asset',
  [path.join(outputPath, '..', 'private.txt')]: 'private sibling',
  [path.join(outputPath, '..', 'public-copy', 'private.txt')]: 'sibling directory',
}));

const contextFor = publicPath => ({
  options: {publicPath},
  outputFileSystem,
  stats: {
    compilation: {
      options: {},
      outputOptions: {path: outputPath},
      getPath: value => value,
    },
  },
});

const context = contextFor('/assets');
for (const url of [
  '/assets../private.txt',
  '/assets%2e%2e/private.txt',
  '/assets../public-copy/private.txt',
  '/assets..',
]) {
  const extra = {};
  assert.equal(getFilenameFromUrl(context, url, extra), undefined, url);
  assert.equal(extra.errorCode, 403, `${url} must be rejected`);
}

for (const publicPath of ['/assets', '/assets/', 'auto']) {
  const prefix = publicPath === 'auto' ? '' : '/assets';
  for (const asset of ['app.js', 'nested/app.js']) {
    const extra = {};
    assert.equal(
      getFilenameFromUrl(contextFor(publicPath), `${prefix}/${asset}`, extra),
      path.join(outputPath, asset),
    );
    assert.equal(extra.errorCode, undefined);
  }
}

console.log('webpack-dev-middleware rejects path traversal and serves normal assets.');
