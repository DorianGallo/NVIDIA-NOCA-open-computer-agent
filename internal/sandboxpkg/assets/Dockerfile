# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

ARG BASE_IMAGE=ghcr.io/nvidia/nemocua:latest
FROM ${BASE_IMAGE}

WORKDIR /app

ENV DEBIAN_FRONTEND=noninteractive

RUN apt-get update && apt-get install -y --no-install-recommends \
    bash \
    ca-certificates \
    curl \
    git \
    gnupg \
    iproute2 \
    iptables \
    netcat-openbsd \
    openssh-client \
    procps \
    python3-pip \
    rsync \
    util-linux \
    vim \
    wget \
    && rm -rf /var/lib/apt/lists/*

RUN python3 -m pip install --no-cache-dir --break-system-packages httpx websockets || \
    python3 -m pip install --no-cache-dir httpx websockets

ENV PYTHONPATH=/app
ENV PYTHONUNBUFFERED=1

RUN mkdir -p /sandbox /app/config /app/logs /app/workspace \
    && if ! getent group sandbox >/dev/null; then groupadd sandbox; fi \
    && if ! id -u sandbox >/dev/null 2>&1; then useradd --gid sandbox --home-dir /sandbox --shell /bin/bash sandbox; fi \
    && usermod --home /sandbox sandbox \
    && chown -R sandbox:sandbox /sandbox /app \
    && printf 'export PS1="\\u@\\h:\\w\\$ "\n' > /sandbox/.bashrc \
    && printf '[ -f ~/.bashrc ] && . ~/.bashrc\n' > /sandbox/.profile \
    && chown sandbox:sandbox /sandbox/.bashrc /sandbox/.profile

COPY config.toml /app/config/config.toml
COPY codex_config.toml /tmp/codex_config.toml
COPY runtime.env /app/runtime.env

RUN if [ -s /tmp/codex_config.toml ]; then \
        mkdir -p /app/.codex \
        && cp /tmp/codex_config.toml /app/.codex/config.toml; \
    fi \
    && rm -f /tmp/codex_config.toml

RUN chown -R sandbox:sandbox /app /sandbox

USER sandbox

ENTRYPOINT ["/bin/bash"]
