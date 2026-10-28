// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import deepmerge from 'deepmerge';

const require = createRequire(import.meta.url);
const svgrRequire = createRequire(require.resolve('@svgr/plugin-svgo'));
assert.equal(svgrRequire('deepmerge'), deepmerge, 'SVGR must use the patched package');

const poisoned = () => JSON.parse('{"__proto__":{"injected":true}}');
const cleanPrototype = value => {
  assert.equal(Object.getPrototypeOf(value), Object.prototype);
  assert.equal(value.injected, undefined);
};

// Cover writes from the target, source, and recursive/custom merges.
for (const target of [{}, Object.create(null), poisoned()]) {
  for (const source of [{}, Object.create(null), poisoned()]) {
    cleanPrototype(deepmerge(target, source));
    cleanPrototype(deepmerge(target, source, {clone: false}));
    cleanPrototype(deepmerge(target, source, {customMerge: () => deepmerge}));
    cleanPrototype(deepmerge({nested: target}, {nested: source}).nested);
  }
}
cleanPrototype(deepmerge([], [poisoned()])[0]);
cleanPrototype(deepmerge.all([poisoned(), {normal: true}]));
assert.equal({}.injected, undefined);

// Defining a data property must not execute inherited setters either.
let setterCalls = 0;
Object.defineProperty(Object.prototype, 'mergeSetterProbe', {
  set() { setterCalls++; }, configurable: true,
});
try {
  const result = deepmerge({mergeSetterProbe: 42}, {});
  assert.equal(setterCalls, 0);
  assert.equal(result.mergeSetterProbe, 42);
} finally {
  delete Object.prototype.mergeSetterProbe;
}

const symbol = Symbol('own');
const target = {nested: {a: 1}, items: [1], [symbol]: {a: 1}};
const source = {nested: {b: 2}, items: [2], [symbol]: {b: 2}};
assert.deepEqual(deepmerge(target, source), {
  nested: {a: 1, b: 2}, items: [1, 2], [symbol]: {a: 1, b: 2},
});
assert.deepEqual(target.nested, {a: 1});
assert.deepEqual(deepmerge({items: [1]}, {items: [2]}, {arrayMerge: (_, b) => b}), {items: [2]});
console.log('deepmerge prevents prototype poisoning and preserves normal merge behavior.');
