// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

import React from 'react';
import Layout from '@theme/Layout';
import Link from '@docusaurus/Link';
import CodeBlock from '@theme/CodeBlock';
import Head from '@docusaurus/Head';

function Card({
  title,
  children,
}: {
  title: string;
  children: React.ReactNode;
}) {
  return (
    <article className="docCard">
      <h3>{title}</h3>
      {children}
    </article>
  );
}

function InstallStep({
  step,
  title,
  children,
}: {
  step: string;
  title: string;
  children: React.ReactNode;
}) {
  return (
    <article className="docCard installStep">
      <div className="installStepHeader">
        <span className="stepBadge">{step}</span>
        <h3>{title}</h3>
      </div>
      {children}
    </article>
  );
}

export default function Home(): React.ReactElement {
  return (
    <Layout>
      <Head>
        <meta
          name="description"
          content="NeMoCUA CLI runs agents in OpenShell sandboxes, links them to target machines, and manages inference routes plus persistent task execution."
        />
      </Head>
      <main className="heroPage">
        <section className="heroTop">
          <div className="heroShell">
            <span className="eyebrow">A desktop for every agent</span>
            <h1 className="heroTitle brandText">Give each agent a desktop it can control.</h1>
            <p className="heroSubtitle">
              NeMoCUA CLI runs each agent in an OpenShell sandbox on the operator machine, links that
              sandbox to a target machine, and manages inference routes plus persistent
              task execution around that connection.
            </p>
            <div className="heroActions">
              <a className="primaryButton" href="#install">Install CLI</a>
              <a className="secondaryButton playgroundButton" href="http://nemocua.nvidia.com/">See how it works</a>
              <a className="secondaryButton" href="#features">Features</a>
              <a className="secondaryButton" href="#requirements">Requirements</a>
              <Link className="secondaryButton" to="/docs/docs/">Docs</Link>
            </div>
          </div>
        </section>

        <section className="sectionBand" id="features">
          <div className="heroShell">
            <h2 className="sectionTitle brandText">Secured computer use, with easy deployment and observability.</h2>
            <p className="sectionSubtitle">
              Create or register a target machine, deploy computer-use services there, link OpenShell
              agent sandboxes to those targets, and keep each visual session observable.
            </p>
            <div className="grid3">
              <Card title="Computer Use Agent">
                <p>Give sandboxed agents controlled access to a target-machine desktop through screenshots, mouse, and keyboard actions.</p>
                <ul className="featureList">
                  <li>Multipass VM or BYOVM support</li>
                  <li>Desktop control services deployment</li>
                  <li>Sandbox-to-VM linking</li>
                </ul>
              </Card>
              <Card title="Browser Use Support">
                <p>Run browser services on the same controlled target when a computer-use task needs web navigation.</p>
                <ul className="featureList">
                  <li>Pairs browser APIs with desktop context</li>
                  <li>Runs alongside the computer-use service</li>
                  <li>Supports repeatable web interactions</li>
                </ul>
              </Card>
              <Card title="Terminal Use Support">
                <p>Use terminal execution when desktop work needs setup, diagnostics, or command-line verification.</p>
                <ul className="featureList">
                  <li>Runs on the linked target</li>
                  <li>Pairs CLI output with desktop state</li>
                  <li>Terminal-only BYOVM support where needed</li>
                </ul>
              </Card>
            </div>
          </div>
        </section>

        <section className="sectionBand sectionAlt" id="tui">
          <div className="heroShell">
            <h2 className="sectionTitle brandText">Run the operator workflow from the TUI.</h2>
            <p className="sectionSubtitle">
              The NeMoCUA TUI brings setup, target-machine links, task runs, logs, inference routes,
              and local settings into one guided terminal interface.
            </p>
            <div className="buttonRow">
              <Link className="primaryButton" to="/docs/docs/tui">Open TUI guide</Link>
              <a className="secondaryButton" href="#install">Install CLI</a>
            </div>
          </div>
        </section>

        <section className="sectionBand sectionAlt" id="requirements">
          <div className="heroShell">
            <h2 className="sectionTitle brandText">System requirements</h2>
            <p className="sectionSubtitle">
              NeMoCUA CLI runs on the operator machine and connects agents within OpenShell sandboxes
              to VM or physical target machines. Install host dependencies before creating sandboxes or registering targets.
            </p>
            <div className="grid3">
              <Card title="Supported platforms">
                <ul className="featureList">
                  <li>Linux amd64 and Linux arm64</li>
                  <li>macOS Intel and macOS Apple Silicon</li>
                  <li>Windows through WSL2 using the Linux CLI artifact</li>
                </ul>
              </Card>
              <Card title="Host dependencies">
                <ul className="featureList">
                  <li><code>curl</code>, <code>tar</code>, and a POSIX shell for the installer</li>
                  <li>Docker Engine for OpenShell-managed sandboxes; Colima is recommended on macOS</li>
                  <li>Network access to GitHub, package artifacts, and container registries</li>
                </ul>
              </Card>
              <Card title="VM target dependencies">
                <ul className="featureList">
                  <li>Multipass is required for <code>nemocua vm create</code></li>
                  <li>BYOVM target machines need SSH access; only password auth is currently supported</li>
                </ul>
              </Card>
            </div>
          </div>
        </section>

        <section className="sectionBand" id="install">
          <div className="heroShell">
            <h2 className="sectionTitle brandText">Get started in minutes</h2>
            <p className="sectionSubtitle">
              Install the CLI on the operator machine, then use it to create agent sandboxes and prepare target machines for computer use.
            </p>
            <div className="installStack">
              <InstallStep step="1" title="Build from source">
                <p>Clone the public repository and build the CLI with Go 1.26.1 or newer.</p>
                <CodeBlock>{`git clone https://github.com/NVIDIA/NemoCUA.git
cd NemoCUA
go build -o nemocua .`}</CodeBlock>
              </InstallStep>
              <InstallStep step="2" title="Install Agent Skill">
                <p>Adds the <code>nemocua-cli</code> skill to local Codex, Claude, and generic agent skill directories.</p>
                <CodeBlock>{`# If the CLI is already installed:
nemocua agent-skill install

# Or copy the skill from this source checkout:
mkdir -p ~/.codex/skills
cp -R agent_skills/nemocua-cli ~/.codex/skills/`}</CodeBlock>
              </InstallStep>
              <InstallStep step="3" title="Start OpenShell gateway">
                <CodeBlock>{`nemocua gateway start
nemocua gateway status  # wait for "Connected"`}</CodeBlock>
              </InstallStep>
              <InstallStep step="4" title="Start Inference Management">
                <CodeBlock>{`export NVIDIA_API_KEY=""  # Your Inference Hub API key
nemocua router provider create --name nvidia-prod --type nvidia --from-existing
nemocua router route add --alias nemocua/planning --provider nvidia-prod --model azure/openai/gpt-5.5 --timeout 60
nemocua router route add --alias nemocua/general --provider nvidia-prod --model azure/openai/gpt-5.5 --timeout 60
nemocua router start --foreground`}</CodeBlock>
              </InstallStep>
              <InstallStep step="5" title="Prepare a computer-use target">
                <CodeBlock>{`nemocua vm create  # Create a local Multipass target
nemocua vm add     # Register an existing target machine`}</CodeBlock>
              </InstallStep>
              <InstallStep step="6" title="Create, link, and run">
                <CodeBlock>{`nemocua sandbox create
nemocua sandbox link <sandbox> <vm>
nemocua task start <sandbox> --task-id demo-task --query "open settings"`}</CodeBlock>
              </InstallStep>
            </div>
          </div>
        </section>

        <section className="sectionBand sectionAlt" id="docs">
          <div className="heroShell">
            <h2 className="sectionTitle brandText">Docs reference</h2>
            <p className="sectionSubtitle">
              Exact setup notes for agent sandboxes, Codex runtimes, inference routes, target machines,
              and local state live in the configuration docs.
            </p>
            <div className="buttonRow">
              <Link className="primaryButton" to="/docs/docs/">Open docs</Link>
              <a className="secondaryButton playgroundButton" href="http://nemocua.nvidia.com/">See how it works</a>
              <Link className="secondaryButton" to="/docs/docs/managed">Managed setup</Link>
              <Link className="secondaryButton" to="/docs/docs/agent-skills">Agent Skills</Link>
            </div>
          </div>
        </section>

        <section className="sectionBand" id="use-cases">
          <div className="heroShell">
            <h2 className="sectionTitle brandText">Where computer use helps</h2>
            <div className="grid3">
              <Card title="Desktop validation">
                <p>Open applications, inspect windows, click through flows, and verify state from the same screen the agent uses.</p>
              </Card>
              <Card title="Browser-in-desktop tasks">
                <p>Drive web tasks while retaining desktop context for downloads, dialogs, authentication, and external tools.</p>
              </Card>
              <Card title="Remote physical machines">
                <p>Register physical target machines over SSH and deploy computer-use services where the real workflow already runs.</p>
              </Card>
            </div>
          </div>
        </section>

        <section className="sectionBand sectionAlt" id="releases">
          <div className="heroShell">
            <h2 className="sectionTitle brandText">Public releases</h2>
            <p className="sectionSubtitle">
              Versioned GitHub Releases provide verified CLI archives for supported Linux and macOS systems.
            </p>
            <div className="grid2">
              <Card title="Source">
                <p>Build the current CLI from the NVIDIA/NemoCUA repository on GitHub.</p>
                <a className="downloadLink" href="https://github.com/NVIDIA/NemoCUA">
                  <span>Open repository</span>
                  <span>GitHub</span>
                </a>
              </Card>
              <Card title="Release content">
                <ul className="featureList">
                  <li>Linux and macOS archives for amd64 and arm64.</li>
                  <li>Checksums and build provenance.</li>
                  <li>Versioned, immutable GitHub Releases.</li>
                </ul>
              </Card>
            </div>
          </div>
        </section>
      </main>
    </Layout>
  );
}
