// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

import React from 'react';
import Layout from '@theme/Layout';
import Link from '@docusaurus/Link';
import CodeBlock from '@theme/CodeBlock';
import Head from '@docusaurus/Head';
import useBaseUrl from '@docusaurus/useBaseUrl';
import useDocusaurusContext from '@docusaurus/useDocusaurusContext';

const archiveLinks = [
  ['Linux amd64', 'https://docs-migration-pending.invalid/nemocua-cli/releases/latest/nemocua_linux_amd64.tar.gz'],
  ['Linux arm64', 'https://docs-migration-pending.invalid/nemocua-cli/releases/latest/nemocua_linux_arm64.tar.gz'],
  ['macOS Intel', 'https://docs-migration-pending.invalid/nemocua-cli/releases/latest/nemocua_darwin_amd64.tar.gz'],
  ['macOS Apple Silicon', 'https://docs-migration-pending.invalid/nemocua-cli/releases/latest/nemocua_darwin_arm64.tar.gz'],
  ['Checksums', 'https://docs-migration-pending.invalid/nemocua-cli/releases/latest/checksums.txt'],
];

function Card({
  title,
  children,
}: Readonly<{
  title: string;
  children: React.ReactNode;
}>) {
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
}: Readonly<{
  step: string;
  title: string;
  children: React.ReactNode;
}>) {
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
  const videoUrl = useBaseUrl('/videos/nemocua.mp4');
  const tuiSetupUrl = useBaseUrl('/videos/tui/setup-from-scratch.svg');
  const tuiTaskUrl = useBaseUrl('/videos/tui/target-task-run.svg');
  const tuiAdvancedUrl = useBaseUrl('/videos/tui/advanced-mode-tour.svg');
  const {siteConfig} = useDocusaurusContext();
  const releaseVersion = String(siteConfig.customFields.releaseVersion);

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
            <div className="heroVideoPanel" aria-label="Computer use demo video">
              <video className="heroVideo" autoPlay muted loop playsInline preload="metadata">
                <source src={videoUrl} type="video/mp4" />
              </video>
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
            <div className="tuiShowcase">
              <article className="tuiMainVisual">
                <div className="tuiMediaFrame">
                  <img
                    src={tuiSetupUrl}
                    alt="NeMoCUA TUI setup workflow showing guided sandbox and target-machine preparation"
                  />
                  <div className="tuiMotionFallback">
                    <p>
                      Motion reduced: review the setup workflow in the dedicated TUI guide instead of
                      playing the animated recording.
                    </p>
                    <Link to="/docs/docs/tui">Open the TUI guide</Link>
                  </div>
                </div>
                <div className="tuiMediaCaption">
                  <h3>Setup from scratch</h3>
                  <p>
                    Start the gateway, prepare a target, configure inference routes, and create a linked
                    sandbox without leaving the operator view.
                  </p>
                </div>
              </article>
              <div className="tuiDemoGrid">
                <article className="tuiDemoCard">
                  <div className="tuiMediaFrame">
                    <img
                      src={tuiTaskUrl}
                      alt="NeMoCUA TUI target task run showing a linked sandbox executing a computer-use task"
                    />
                    <div className="tuiMotionFallback">
                      <p>
                        Motion reduced: read how target task runs work in the TUI guide instead of
                        playing the animated recording.
                      </p>
                      <Link to="/docs/docs/tui">Open the TUI guide</Link>
                    </div>
                  </div>
                  <div className="tuiMediaCaption">
                    <h3>Target task runs</h3>
                    <p>Launch and monitor computer-use work against the linked target session.</p>
                  </div>
                </article>
                <article className="tuiDemoCard">
                  <div className="tuiMediaFrame">
                    <img
                      src={tuiAdvancedUrl}
                      alt="NeMoCUA TUI advanced mode tour showing operator panels for logs, inference, and settings"
                    />
                    <div className="tuiMotionFallback">
                      <p>
                        Motion reduced: explore advanced TUI panels in the guide instead of playing
                        the animated recording.
                      </p>
                      <Link to="/docs/docs/tui">Open the TUI guide</Link>
                    </div>
                  </div>
                  <div className="tuiMediaCaption">
                    <h3>Advanced mode</h3>
                    <p>Inspect logs, inference providers, task state, target machines, and local settings.</p>
                  </div>
                </article>
              </div>
              <div className="buttonRow">
                <Link className="primaryButton" to="/docs/docs/tui">Open TUI guide</Link>
                <a className="secondaryButton" href="#install">Install CLI</a>
              </div>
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
                  <li>Network access to release artifacts and container registries</li>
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
            <p>Installer URLs below are placeholders pending GitHub migration. Do not run the placeholder download commands.</p>
            <p>Until then, use <a href="https://github.com/NVIDIA/NemoCUA/releases">GitHub release archives</a> or follow the source-build steps in <Link to="/docs/quickstart/installation">Installation</Link>.</p>
            <div className="installStack">
              <InstallStep step="1" title="Run the installer">
                <p>Installs the latest tagged release. Use <code>NEMOCUA_INSTALL_VERSION=0.0.1</code> to pin a release.</p>
                <CodeBlock>curl -LsSf https://docs-migration-pending.invalid/nemocua-cli/install.sh | sh</CodeBlock>
              </InstallStep>
              <InstallStep step="2" title="Install Agent Skill">
                <p>Adds the <code>nemocua-cli</code> skill to local Codex, Claude, and generic agent skill directories.</p>
                <CodeBlock>{`# If the CLI is already installed:
nemocua agent-skill install

# Or use the hosted installer after its URL is updated:
curl -LsSf https://docs-migration-pending.invalid/nemocua-cli/install-agent-skill.sh | sh`}</CodeBlock>
              </InstallStep>
              <InstallStep step="3" title="Start OpenShell gateway">
                <CodeBlock>{`nemocua gateway start
nemocua gateway status  # wait for "Connected"`}</CodeBlock>
              </InstallStep>
              <InstallStep step="4" title="Start Inference Management">
                <p>Use an API key for an accessible provider. Replace the model placeholders with supported IDs; screenshot routes need a vision-capable model. The explicit base URL avoids the internal NVIDIA default.</p>
                <CodeBlock>{`printf 'NVIDIA API key: '
read -r -s NVIDIA_API_KEY
printf '\\n'
export NVIDIA_API_KEY
nemocua router provider create --name nvidia-prod --type nvidia --base-url https://integrate.api.nvidia.com --from-existing
nemocua router route add --alias nemocua/planning --provider nvidia-prod --model '<available-vision-model-id>' --timeout 60
nemocua router route add --alias nemocua/general --provider nvidia-prod --model '<available-vision-model-id>' --timeout 60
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
            <h2 className="sectionTitle brandText">Release downloads</h2>
            <p className="sectionSubtitle">
              Download URLs are placeholders pending GitHub migration for release <code>{`v${releaseVersion}`}</code>.
            </p>
            <div className="grid2">
              <Card title="Latest artifacts">
                <div className="downloadList">
                  {archiveLinks.map(([label, href]) => (
                    <a className="downloadLink" href={href} key={href}>
                      <span>{label}</span>
                      <span>{label === 'Checksums' ? 'SHA256' : 'tar.gz'}</span>
                    </a>
                  ))}
                </div>
              </Card>
              <Card title="Release layout">
                <ul className="featureList">
                  <li>Release paths will be set after GitHub migration.</li>
                  <li>The links shown here are not download endpoints.</li>
                  <li><code>checksums.txt</code> is published with each archive set.</li>
                </ul>
              </Card>
            </div>
          </div>
        </section>
      </main>
    </Layout>
  );
}
