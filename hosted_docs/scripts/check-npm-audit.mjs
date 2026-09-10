// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

import {spawnSync} from 'node:child_process';

const acceptedAdvisories = new Map([
  ['https://github.com/advisories/GHSA-5p2g-fcmc-qvqq', 'image-size'],
  ['https://github.com/advisories/GHSA-w3rx-r6r6-pgpr', 'image-size'],
]);

const audit = spawnSync('npm', ['audit', '--json'], {
  encoding: 'utf8',
  maxBuffer: 10 * 1024 * 1024,
});

if (audit.error) {
  throw audit.error;
}

let report;
try {
  report = JSON.parse(audit.stdout);
} catch (error) {
  console.error(audit.stderr || audit.stdout);
  throw new Error(`npm audit did not return valid JSON: ${error.message}`);
}

if (audit.status !== 0 && audit.status !== 1) {
  console.error(audit.stderr || audit.stdout);
  throw new Error(`npm audit failed with exit code ${audit.status}`);
}

const foundAccepted = new Set();
const unexpected = [];

for (const [packageName, vulnerability] of Object.entries(
  report.vulnerabilities ?? {},
)) {
  for (const advisory of vulnerability.via ?? []) {
    if (typeof advisory === 'string') {
      continue;
    }

    const expectedPackage = acceptedAdvisories.get(advisory.url);
    if (expectedPackage === packageName) {
      foundAccepted.add(advisory.url);
    } else {
      unexpected.push(
        `${packageName}: ${advisory.title} (${advisory.url ?? 'no advisory URL'})`,
      );
    }
  }
}

const staleAcceptances = [...acceptedAdvisories.keys()].filter(
  advisory => !foundAccepted.has(advisory),
);

if (unexpected.length > 0) {
  console.error('Unaccepted npm vulnerabilities:');
  for (const vulnerability of unexpected) {
    console.error(`- ${vulnerability}`);
  }
  process.exit(1);
}

if (staleAcceptances.length > 0) {
  console.error('Remove stale npm vulnerability acceptances:');
  for (const advisory of staleAcceptances) {
    console.error(`- ${advisory}`);
  }
  process.exit(1);
}

console.log(
  `npm audit found only ${foundAccepted.size} documented image-size advisories.`,
);
