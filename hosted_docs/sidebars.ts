// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

const sidebars = {
  docs: [
    {
      type: 'category',
      label: 'Quickstart',
      items: ['quickstart/index', 'quickstart/installation'],
    },
    {
      type: 'category',
      label: 'Docs',
      link: {type: 'doc', id: 'docs/index'},
      items: [
        'docs/managed',
        'docs/tui',
        'docs/codex',
        'docs/agent-skills',
        'docs/inference',
        'docs/vm-byovm',
        'docs/local-state',
        'docs/lightweight',
      ],
    },
    'architecture/index',
    'cua-task-management/index',
  ],
};

export default sidebars;
