# syntax=docker/dockerfile:1
#
# Multi-stage build: `docker compose up -d --build` (or `docker build .`) produces
# the complete image from source. No prebuilt binary in the build context is needed,
# so a fresh `git clone` builds — dist/ is git-ignored and is no longer required.
#
#   frontend (web) -> Go binary with embedded UI (build) -> runtime image
#
# The Go binary is produced by build.sh with the same flags the release workflow's
# binaries job uses, so the image binary and the published release binary come from
# one source.

# ---------------------------------------------------------------- frontend ---
# Pinned to the Node 22 line the CI/release workflows use. On the build platform
# only; the frontend static export is architecture-independent.
FROM --platform=$BUILDPLATFORM node:22-bookworm-slim@sha256:e9f565d32859f0cbfb52125eafe8be39390f24dac302dc3cdf566e8ba3ab21ee AS web
ENV NEXT_TELEMETRY_DISABLED=1
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --ignore-scripts
COPY web/ ./
RUN npm run build:static

# ------------------------------------------------------------- Go binary ---
# Pinned to the exact Go release go.mod requires. The official image sets
# GOTOOLCHAIN=local, so a floating 1.26 tag that lags go.mod fails the build;
# bump this together with the go line in go.mod. The binary is CGO-free, so this
# stage runs on the build platform and cross-compiles to $TARGETARCH without QEMU.
FROM --platform=$BUILDPLATFORM golang:1.26.11-bookworm@sha256:dc40a13b61304647ed7e5d581d246b86413dfc29d63c6d018310feb93cd98fc0 AS build
WORKDIR /src
COPY go.mod go.sum ./
# go.mod replaces go-mitmproxy with the patched copy here (per-host upstream TLS).
COPY third_party/ third_party/
RUN go mod download
COPY . .
# Reuse the frontend built above; build.sh skips its own frontend step.
COPY --from=web /src/web/out ./server/webui/dist
ARG ARTEX_VERSION=dev
ARG TARGETOS
ARG TARGETARCH
# Same flags as the release binaries job (ARTEX_COMPRESS=0, -trimpath,
# -X main.version), driven through build.sh so there is one build path.
RUN ARTEX_SKIP_FRONTEND=1 \
    ARTEX_SKIP_NPM_CI=1 \
    ARTEX_COMPRESS=0 \
    ARTEX_OUTPUT=/out/artex \
    ARTEX_BUILD_VERSION="${ARTEX_VERSION}" \
    bash ./build.sh --target "${TARGETOS:-linux}/${TARGETARCH:-amd64}"

# ------------------------------------------------------- third-party tools ---
# Web-recon toolbox (drost-community take 1, #100): pinned release binaries, staged
# on the build platform and copied into /usr/local/bin of the runtime image so hunt
# workers can run them directly through their Bash tool. Versions pinned per tool;
# upgrade deliberately.
#
# Every archive is verified against a SHA-256 written down here, per asset and per
# architecture, not against the *_checksums.txt of its own GitHub release. Checking
# against that file catches a corrupted or swapped download and a moved tag, but the
# digest and the artifact it describes come from the same publisher and the same
# release: a replacement asset and a replacement checksums file agree with each
# other and the build passes. Pinning the digest here moves that decision out of the
# build, so a swapped asset fails unless the diff that swaps it also changes the
# digest a reviewer reads.
#
# Cost: a version bump is now three edits (the version ARG and the two digests), and
# a publisher re-uploading an asset under the same tag breaks the build until the
# digest is bumped on purpose. That is the trade: the build stops trusting the
# channel it downloads from.
#
# sqlmap has no release binaries: it is a shallow clone of a pinned tag, checked
# against the expected commit, which is the same idea.
FROM --platform=$BUILDPLATFORM debian:bookworm-slim@sha256:734a72b3d6142a71993b4bc580ca01d8ca687f77a2c422d96a961d3376b179bc AS tools
ARG TARGETARCH
ARG NUCLEI_VERSION=v3.11.1
ARG NUCLEI_SHA256_AMD64=ea63d4ae232808cd7c6bc00d0142428e231fab59dae01042246097d195835ab6
ARG NUCLEI_SHA256_ARM64=8044e3d9768ba0a744b2872c1a87e813006f013da97ca9f50f7661a4203bec07
ARG HTTPX_VERSION=v1.12.0
ARG HTTPX_SHA256_AMD64=9d8439e8b6c9aa7d1e2314817a392e00d5178da3af5652f7475f88868f418f76
ARG HTTPX_SHA256_ARM64=fd7b123c1dfbc3d69f19f524e4eebcd6ec06b9a6cbd56813c76f11645197331e
ARG SUBFINDER_VERSION=v2.17.0
ARG SUBFINDER_SHA256_AMD64=a39c3e5c7a26ef3c430915c4d6cbf7716a00f26769a75e9405aba796142eba37
ARG SUBFINDER_SHA256_ARM64=24913d49dddc1d3a5e99a4a7580da5be980959b9415b96f52c4f7f4124392190
ARG KATANA_VERSION=v1.8.0
ARG KATANA_SHA256_AMD64=cb027ae99d0757061b70c07a15c7a80f62c5a535ab52c4a329f80c4b0a7309d2
ARG KATANA_SHA256_ARM64=80e269210727a855511ffac8dfb01297b2344742acec71a35e8ba4a67a90f0f2
ARG FFUF_VERSION=v2.3.0
ARG FFUF_SHA256_AMD64=b2a3c725fcb9da175159682f54d6e9149f2905b00d84d155e7efc5d599975ceb
ARG FFUF_SHA256_ARM64=e2d712615d53da797ee929006e41f2df5a7960a5353133db9c150ddaa22ae4e8
ARG DALFOX_VERSION=v3.2.4
ARG DALFOX_SHA256_AMD64=c11cfd2f8261973f0a2a2a1eba5a147ce77712a29acfa6343f9847fb8bb7eca2
ARG DALFOX_SHA256_ARM64=fd56b0b7da2d06868cd73b504f41d21314629feffcd5bdc97718db1c9dd2fa70
ARG SQLMAP_VERSION=1.9.9
ARG SQLMAP_COMMIT=cceda39208b5aad478de2c3f731df4239d9881f6
RUN apt-get update && apt-get install -y --no-install-recommends \
      ca-certificates curl git unzip \
    && rm -rf /var/lib/apt/lists/*
RUN set -eux; \
    case "${TARGETARCH:-amd64}" in \
      amd64) PD_ARCH=amd64; FFUF_ARCH=amd64; DALFOX_ARCH=x86_64; \
             NUCLEI_SUM="$NUCLEI_SHA256_AMD64"; HTTPX_SUM="$HTTPX_SHA256_AMD64"; \
             SUBFINDER_SUM="$SUBFINDER_SHA256_AMD64"; KATANA_SUM="$KATANA_SHA256_AMD64"; \
             FFUF_SUM="$FFUF_SHA256_AMD64"; DALFOX_SUM="$DALFOX_SHA256_AMD64" ;; \
      arm64) PD_ARCH=arm64; FFUF_ARCH=arm64; DALFOX_ARCH=aarch64; \
             NUCLEI_SUM="$NUCLEI_SHA256_ARM64"; HTTPX_SUM="$HTTPX_SHA256_ARM64"; \
             SUBFINDER_SUM="$SUBFINDER_SHA256_ARM64"; KATANA_SUM="$KATANA_SHA256_ARM64"; \
             FFUF_SUM="$FFUF_SHA256_ARM64"; DALFOX_SUM="$DALFOX_SHA256_ARM64" ;; \
      *) echo "unsupported architecture: ${TARGETARCH}" >&2; exit 1 ;; \
    esac; \
    mkdir -p /out; \
    fetch() { base="$1"; asset="$2"; want="$3"; name="$4"; \
      rm -rf /tmp/t; mkdir -p /tmp/t/x; \
      curl -fsSL "$base/$asset" -o "/tmp/t/$asset"; \
      if [ -z "$want" ]; then echo "no pinned digest for $asset" >&2; exit 1; fi; \
      got="$(sha256sum "/tmp/t/$asset" | cut -d' ' -f1)"; \
      if [ "$want" != "$got" ]; then echo "checksum mismatch for $asset: want $want got $got" >&2; exit 1; fi; \
      case "$asset" in *.zip) unzip -q "/tmp/t/$asset" -d /tmp/t/x ;; *) tar -xzf "/tmp/t/$asset" -C /tmp/t/x ;; esac; \
      find /tmp/t/x -type f -name "$name" -exec install -m 0755 {} /out/ \; ; \
      [ -x "/out/$name" ] || { echo "$name not found in $asset" >&2; exit 1; }; \
      rm -rf /tmp/t; }; \
    gh="https://github.com"; \
    fetch "$gh/projectdiscovery/nuclei/releases/download/$NUCLEI_VERSION" \
      "nuclei_${NUCLEI_VERSION#v}_linux_${PD_ARCH}.zip" "$NUCLEI_SUM" nuclei; \
    fetch "$gh/projectdiscovery/httpx/releases/download/$HTTPX_VERSION" \
      "httpx_${HTTPX_VERSION#v}_linux_${PD_ARCH}.zip" "$HTTPX_SUM" httpx; \
    fetch "$gh/projectdiscovery/subfinder/releases/download/$SUBFINDER_VERSION" \
      "subfinder_${SUBFINDER_VERSION#v}_linux_${PD_ARCH}.zip" "$SUBFINDER_SUM" subfinder; \
    fetch "$gh/projectdiscovery/katana/releases/download/$KATANA_VERSION" \
      "katana_${KATANA_VERSION#v}_linux_${PD_ARCH}.zip" "$KATANA_SUM" katana; \
    fetch "$gh/ffuf/ffuf/releases/download/$FFUF_VERSION" \
      "ffuf_${FFUF_VERSION#v}_linux_${FFUF_ARCH}.tar.gz" "$FFUF_SUM" ffuf; \
    fetch "$gh/hahwul/dalfox/releases/download/$DALFOX_VERSION" \
      "dalfox-${DALFOX_VERSION}-linux-${DALFOX_ARCH}-musl.tar.gz" "$DALFOX_SUM" dalfox; \
    git clone --quiet --depth 1 --branch "$SQLMAP_VERSION" https://github.com/sqlmapproject/sqlmap /opt/sqlmap; \
    commit="$(git -C /opt/sqlmap rev-parse HEAD)"; \
    if [ "$commit" != "$SQLMAP_COMMIT" ]; then echo "sqlmap commit mismatch: want $SQLMAP_COMMIT got $commit" >&2; exit 1; fi; \
    rm -rf /opt/sqlmap/.git

# -------------------------------------------------------- nuclei templates ---
# nuclei ships no templates in the binary: on first run it clones
# projectdiscovery/nuclei-templates into $HOME/nuclei-templates. Where the process
# cannot reach github.com that install fails softly — it logs "nuclei-templates are
# not installed, installing...", then "no templates found in path", and exits 0, so a
# scan starts with an empty template set and looks like a broken tool. That is the
# normal case behind an egress allowlist, and the case for every agent-run scan: the
# executor's HOME is /app/data/exec-home, not the root-owned home the image is
# built with. Bake the set at a fixed path instead, and point nuclei at it with
# NUCLEI_TEMPLATES_DIR in the runtime stage, so the lookup does not depend on HOME or
# on which user the process runs as. Tag and commit are both pinned and asserted: a
# moved tag fails the build rather than silently changing the template set.
ARG NUCLEI_TEMPLATES_VERSION=v10.5.1
ARG NUCLEI_TEMPLATES_COMMIT=79fb682760ab3d5b0e22afbb44709353cbebf023
RUN set -eux; \
    git clone --quiet --depth 1 --branch "$NUCLEI_TEMPLATES_VERSION" \
      https://github.com/projectdiscovery/nuclei-templates /opt/nuclei-templates; \
    commit="$(git -C /opt/nuclei-templates rev-parse HEAD)"; \
    if [ "$commit" != "$NUCLEI_TEMPLATES_COMMIT" ]; then echo "nuclei-templates commit mismatch: want $NUCLEI_TEMPLATES_COMMIT got $commit" >&2; exit 1; fi; \
    rm -rf /opt/nuclei-templates/.git; \
    count="$(find /opt/nuclei-templates -name '*.yaml' | wc -l)"; \
    echo "baked nuclei templates: $count"; \
    test "$count" -gt 10000

# ---------------------------------------------------------------- runtime ---
FROM python:3.12-slim-bookworm@sha256:935c3c5b12357a7e10caa9c1e6ca5692344d97cf229832ef584be2cec9fc03df
ARG TARGETARCH
# Common tools: ripgrep / curl / vim, plus a set of recon staples (add/remove as needed).
RUN apt-get update && apt-get install -y --no-install-recommends \
      ca-certificates ripgrep curl wget vim git jq unzip xz-utils \
      dnsutils iputils-ping netcat-openbsd inetutils-telnet whois nmap \
      arp-scan arping fping iproute2 netdiscover net-tools nfs-common \
      python3-impacket python3-paramiko python3-scapy rpcbind sqlite3 xxd \
      hashcat hydra john ncrack openssh-client ssh-audit sshpass \
      iptables \
    && rm -rf /var/lib/apt/lists/*
# Node 22 from the official nodejs.org tarball: bookworm's apt nodejs is 18,
# Playwright requires >=20, and 20 is end-of-life. 22 matches the CI and release
# workflows. Verified against a digest pinned here rather than against the fetched
# SHASUMS256.txt, for the reason given at the tools stage.
ARG NODE_VERSION=22.23.4
ARG NODE_SHA256_AMD64=1805bcd35e6815559bd2eb97db438d3fdb0eb3a5e6a977b7c1badca76337e9ce
ARG NODE_SHA256_ARM64=6287aa46b6c375d816e63ae66d024fbbfd70404825aabdfdf898a970871d2f4b
RUN set -eux; \
    case "${TARGETARCH:-amd64}" in \
      amd64) NODE_ARCH=x64; want="$NODE_SHA256_AMD64" ;; \
      arm64) NODE_ARCH=arm64; want="$NODE_SHA256_ARM64" ;; \
      *) echo "unsupported architecture: ${TARGETARCH}" >&2; exit 1 ;; \
    esac; \
    base="https://nodejs.org/dist/v${NODE_VERSION}"; \
    asset="node-v${NODE_VERSION}-linux-${NODE_ARCH}.tar.xz"; \
    curl -fsSL "$base/$asset" -o "/tmp/$asset"; \
    [ -n "$want" ] || { echo "no pinned digest for $asset" >&2; exit 1; }; \
    got="$(sha256sum "/tmp/$asset" | cut -d' ' -f1)"; \
    if [ "$want" != "$got" ]; then echo "checksum mismatch for $asset: want $want got $got" >&2; exit 1; fi; \
    tar -xJf "/tmp/$asset" -C /usr/local --strip-components=1 --no-same-owner; \
    rm -f "/tmp/$asset"; \
    node --version; npm --version
# Pinned, checksum-verified recon binaries and the sqlmap checkout from the tools stage,
# plus the baked nuclei template set (see the tools stage for why it is baked).
COPY --from=tools /out/ /usr/local/bin/
COPY --from=tools /opt/sqlmap /opt/sqlmap
COPY --from=tools /opt/nuclei-templates /opt/nuclei-templates
# Read by nuclei in preference to $HOME/nuclei-templates, so root and the executor
# resolve the same set. The directory stays root-owned and world-readable; scans
# never need to write to it. The second variable keeps the set frozen: without it a
# start with network access runs the routine template update against the public
# repository, which rewrites the baked tree (and, on a slow link, adds tens of MB to
# the writable layer for a result the bake already provides).
ENV NUCLEI_TEMPLATES_DIR=/opt/nuclei-templates \
    DISABLE_NUCLEI_TEMPLATES_PUBLIC_DOWNLOAD=true
# -duc is what keeps this a check rather than an update: `nuclei -tl` runs the
# automatic nuclei/templates update check first, so it could replace the pinned set
# with the latest release inside the layer we are about to inspect.
RUN set -eux; \
    ln -s /opt/sqlmap/sqlmap.py /usr/local/bin/sqlmap; \
    nuclei -version >/dev/null; httpx -version; subfinder -version; katana -version; \
    ffuf -V >/dev/null; dalfox --version >/dev/null; sqlmap --version >/dev/null; \
    templates="$(nuclei -tl -silent -duc | wc -l)"; \
    echo "nuclei templates visible at build time: $templates"; \
    test "$templates" -gt 10000

# bbot recursive recon orchestrator (#117): blacklanternsecurity/bbot, AGPL-3.0
# (same license as ARTEX; standalone CLI dependency, not linked code). Own venv to
# isolate from the image python. Every module dependency is preinstalled here, so
# scans run with --no-deps and never need pip or a download at runtime, which would
# fail under a program's egress allowlist.
#
# Nothing in this step is fetched unverified, and bbot's own installer
# (`bbot --install-all-deps`, Ansible) is never run: it downloads its modules' tools
# at versions bbot picks with no checksum, builds massdns/masscan from `master`, takes
# Chromium's latest snapshot, pip-installs module packages without hashes and pulls an
# Ansible Galaxy collection. Instead:
#
# 1. OS packages from Debian's signed apt repository: what bbot's installer would add
#    (its core deps, git, the C toolchain and libpcap/openssl headers for the source
#    builds, a JRE for jadx) plus Debian's chromium for gowitness on both arches.
# 2. bbot, its Python dependency tree and every module's deps_pip from a hash-pinned
#    requirements file (pip --require-hashes --no-deps). The pins live in
#    docker/bbot-requirements.in; docker/bbot-requirements-{amd64,arm64}.txt are
#    generated from it for this image's Python (3.12) and glibc (manylinux_2_28):
#      uv pip compile docker/bbot-requirements.in --python-platform x86_64-manylinux_2_28 \
#        --python-version 3.12 --generate-hashes --no-header -o docker/bbot-requirements-amd64.txt
#      (and aarch64-manylinux_2_28 -> -arm64.txt)
#    wordninja and pluginbase are the sdist-only dependencies; they are built without
#    build isolation against a hash-pinned setuptools (docker/bbot-build-requirements.txt,
#    removed again afterwards), so the build backend is pinned too and every other
#    package must be a wheel.
# 3. The modules' external tools from docker/bbot-tools.lock by docker/bbot-tools.sh:
#    release assets checked against a SHA-256 written in that file, source builds at a
#    pinned commit. The build fails when bbot's modules ask for other versions than the
#    lock holds (check-versions), so a bbot bump forces the lock to be revisited.
#    retire.js is `npm ci --ignore-scripts` from docker/retirejs/package-lock.json, run by
#    the image's Node (bbot would fetch a second Node 18 for it); nuclei is the pinned
#    binary from the tools stage, already on PATH.
#
# The tools live in /opt/bbot/tools; root's bbot home links to it.
COPY docker/bbot-build-requirements.txt docker/bbot-requirements-amd64.txt docker/bbot-requirements-arm64.txt /tmp/bbot-requirements/
COPY docker/bbot-tools.sh docker/bbot-tools.lock /tmp/bbot-tools/
COPY docker/retirejs/package.json docker/retirejs/package-lock.json /tmp/bbot-tools/retirejs/
RUN set -eux; \
    apt-get update; \
    apt-get install -y --no-install-recommends \
      unzip curl git make gcc bash debianutils tar xz-utils p7zip-full openssl libssl-dev \
      autoconf automake libtool libpcap0.8-dev default-jre-headless chromium; \
    rm -rf /var/lib/apt/lists/*; \
    python -m venv /opt/bbot; \
    /opt/bbot/bin/pip install --no-cache-dir --require-hashes \
      -r /tmp/bbot-requirements/bbot-build-requirements.txt; \
    /opt/bbot/bin/pip install --no-cache-dir --require-hashes --no-deps --no-build-isolation \
      --only-binary=:all: --no-binary=wordninja,pluginbase \
      -r "/tmp/bbot-requirements/bbot-requirements-${TARGETARCH:-amd64}.txt"; \
    /opt/bbot/bin/pip uninstall -y setuptools; \
    /opt/bbot/bin/pip check; \
    rm -rf /tmp/bbot-requirements; \
    ln -s /opt/bbot/bin/bbot /usr/local/bin/bbot; \
    tools=/opt/bbot/tools; \
    nuclei_version="$(nuclei -version 2>&1 | grep -oE 'v[0-9]+\.[0-9]+\.[0-9]+' | head -n1)"; \
    bash /tmp/bbot-tools/bbot-tools.sh check-versions /tmp/bbot-tools/bbot-tools.lock /opt/bbot/bin/python \
      "nuclei=${nuclei_version}"; \
    bash /tmp/bbot-tools/bbot-tools.sh install /tmp/bbot-tools/bbot-tools.lock "$tools" "${TARGETARCH:-amd64}"; \
    ln -s /usr/local "$tools/node"; \
    mkdir "$tools/retirejs"; \
    cp /tmp/bbot-tools/retirejs/package.json /tmp/bbot-tools/retirejs/package-lock.json "$tools/retirejs/"; \
    (cd "$tools/retirejs" && npm ci --ignore-scripts --omit=optional --no-audit --no-fund); \
    touch "$tools/telerik/testfile.txt"; \
    mkdir -p /root/.bbot /root/.config/bbot; touch /root/.config/bbot/bbot.yml; \
    ln -s "$tools" /root/.bbot/tools; \
    /opt/bbot/bin/python -c 'import sys, yaml; p = sys.argv[1]; c = yaml.safe_load(open(p)) or {}; c.setdefault("modules", {}).setdefault("gowitness", {})["chrome_path"] = "/usr/bin/chromium"; yaml.safe_dump(c, open(p, "w"))' \
      /root/.config/bbot/bbot.yml; \
    bash /tmp/bbot-tools/bbot-tools.sh mark-core-deps /opt/bbot/bin/python /root/.bbot/cache; \
    bash /tmp/bbot-tools/bbot-tools.sh smoke /tmp/bbot-tools/bbot-tools.lock "$tools" "${TARGETARCH:-amd64}"; \
    rm -rf /tmp/bbot-tools
# Proof that scans need nothing from the network for their dependencies: with
# networking switched off for this step, bbot loads and sets up (dry run) the modules
# with an external tool or a pip dependency, the way scans run it (--no-deps), so each
# module finds its tool and imports its packages. "Installing" would mean bbot found a
# core dependency missing and tried to fetch it. Left out of the dry run because their
# setup() downloads scan-time data, not a dependency (it fails offline by design):
# nuclei (templates), dnsbrute and medusa (SecLists wordlists), retirejs (the retire.js
# vulnerability repository), webbrute_shortnames (a word model). Their tools are
# checked directly here (retire, jadx) or by the smoke run above (medusa, massdns),
# and nuclei by the tools stage.
RUN --network=none set -eux; \
    test -x /opt/bbot/tools/retirejs/node_modules/.bin/retire; \
    /opt/bbot/tools/node/bin/node /opt/bbot/tools/retirejs/node_modules/.bin/retire --version; \
    /opt/bbot/tools/jadx/bin/jadx --version; \
    chromium --version; \
    bbot --version >/dev/null; \
    bbot --dry-run -y --no-deps --no-color -t example.com \
      -m wafw00f,paramminer_getparams,lightfuzz,sslcert,gowitness,trufflehog,fingerprintx,legba,jadx,telerik,trajan,portscan,dnsbrute_mutations,dnscommonsrv,baddns,baddns_direct,baddns_zone,badsecrets,crt_db,kreuzberg \
      >/tmp/bbot-dry.log 2>&1 || { cat /tmp/bbot-dry.log; exit 1; }; \
    ! grep -qE "Installing|ERRR|CRITICAL" /tmp/bbot-dry.log || { cat /tmp/bbot-dry.log; exit 1; }; \
    rm -f /tmp/bbot-dry.log


# Preinstall Playwright MCP and CLI so no network download is needed at runtime.
# The three packages and every transitive dependency are installed with `npm ci` from
# docker/playwright/package-lock.json (integrity hashes) into /opt/playwright, with
# --ignore-scripts: none of them needs an install script (the browsers are fetched by
# `playwright install` below, not by a postinstall). The versions are the ones in
# docker/playwright/package.json; upgrade deliberately with
# `npm install --package-lock-only --ignore-scripts` in that directory.
# @playwright/mcp: the seeded browser MCP runs the playwright-mcp binary directly.
# `npx @playwright/mcp` is not used: it queries the npm registry on every start even
# with the package installed.
# @playwright/cli: provides playwright-cli, verified with --help right after install.
# playwright (browser management) preinstalls chromium plus its system dependencies via
# --with-deps. @playwright/mcp and @playwright/cli use their own playwright-core
# (hoisted to /opt/playwright/node_modules/playwright-core), which expects a different
# Chromium build than playwright 1.64.1 installs, so that build is installed as well
# (second install line); without it neither can launch a browser.
# The binaries are linked into /usr/local/bin, and the packages into the global npm
# root, so `playwright-mcp` on PATH and NODE_PATH="$(npm root -g)" (see
# scripts/docker-login-probe.js) keep working as with `npm install -g`.
COPY docker/playwright/package.json docker/playwright/package-lock.json /opt/playwright/
RUN set -eux; \
    cd /opt/playwright; \
    npm ci --ignore-scripts --no-audit --no-fund; \
    for bin in playwright playwright-cli playwright-mcp; do \
      ln -s "/opt/playwright/node_modules/.bin/$bin" "/usr/local/bin/$bin"; \
    done; \
    mkdir -p "$(npm root -g)"; \
    ln -s /opt/playwright/node_modules/@playwright "$(npm root -g)/@playwright"; \
    ln -s /opt/playwright/node_modules/playwright "$(npm root -g)/playwright"; \
    playwright-cli --help; \
    playwright install --with-deps chromium; \
    /opt/playwright/node_modules/.bin/playwright-core install chromium; \
    rm -rf /var/lib/apt/lists/*
# Agent processes run as the executor with HOME and XDG_CACHE_HOME in the data
# directory (server/execpriv_unix.go); the browsers installed above stay in root's
# cache, which /root's 0711 lets the executor reach.
ENV PLAYWRIGHT_BROWSERS_PATH=/root/.cache/ms-playwright
WORKDIR /app
# Binary compiled from source in the build stage above.
COPY --from=build /out/artex /app/artex
# Daemon startup script: relaunches the process after a crash and forwards SIGTERM
# to artex — docker stop only signals PID 1; without forwarding, artex never receives it,
# cannot shut down gracefully, and is hard-killed by SIGKILL after 10 seconds.
COPY start.sh egress.sh /app/
RUN chmod +x /app/artex /app/start.sh && mkdir -p -m 0700 /app/keys \
    && chmod 0711 /root
# bbot finds its tools, config and core-deps marker only under $HOME, and agent
# processes get a fresh per-run HOME. Snapshot root's bbot home into a read-only
# seed; the bbot on PATH copies it into the caller's home (never overwriting) and
# then runs the real bbot (docker/bbot-home.sh). The check scans a loopback HTTP
# server as the executor from an empty home: gowitness and fingerprintx must
# produce events, and nothing may call ansible-galaxy.
COPY docker/bbot-home.sh /opt/bbot/bbot-home.sh
RUN set -eux; \
    chmod 0755 /opt/bbot/bbot-home.sh; \
    sh /opt/bbot/bbot-home.sh seed /opt/bbot/home-seed /opt/bbot/bin/python; \
    rm -f /usr/local/bin/bbot; \
    printf '#!/bin/sh\nexec /opt/bbot/bbot-home.sh exec /opt/bbot/home-seed /opt/bbot/bin/bbot "$@"\n' >/usr/local/bin/bbot; \
    chmod 0755 /usr/local/bin/bbot; \
    sh /opt/bbot/bbot-home.sh check /opt/bbot/home-seed 10001
# No setuid or setgid programs (su, passwd, mount, bbot's chrome_sandbox, ...): an
# agent process runs as the executor and must not regain root through one, even
# when the container runs without docker-compose.yml's no-new-privileges.
RUN find / -xdev -perm /6000 -type f -exec chmod a-s {} +
COPY skills/ /app/skills/
# persistence points: data/ (traffic index, task files, transcripts) and keys/ (jwt.key, secret.key, via ARTEX_JWT_KEY_DIR)
VOLUME ["/app/data", "/app/keys"]
# The process binds :8787 inside the container; the host-side exposure is docker-compose's
# ARTEX_BIND_ADDR (127.0.0.1 by default). This acknowledges the plain-HTTP bind the
# server otherwise refuses on a non-loopback address.
ENV ARTEX_ALLOW_INSECURE_BIND=1
# start.sh: when the isolation self-test refuses the start (exit 78, a setup problem),
# hold idle instead of exiting, so a restart policy does not loop the container.
ENV ARTEX_HOLD_ON_REFUSAL=1
# Health: unhealthy while start.sh holds on an isolation refusal (it writes
# /run/artex-refused, root-only, so an agent process cannot clear it), and when the API
# stops answering. Plain HTTP first, then TLS (-tls-cert) without verification of the
# self-signed loopback certificate.
HEALTHCHECK --interval=30s --timeout=5s --start-period=60s --retries=3 \
    CMD [ ! -e /run/artex-refused ] && { curl -fsS -o /dev/null http://127.0.0.1:8787/api/health || curl -fsSk -o /dev/null https://127.0.0.1:8787/api/health; }
EXPOSE 8787 8788
ENTRYPOINT ["/app/start.sh"]
CMD ["-addr", ":8787", "-proxy", ":8788"]
