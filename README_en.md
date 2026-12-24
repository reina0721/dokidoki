<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/assets/cover-dark.svg" />
  <source media="(prefers-color-scheme: light)" srcset=".github/assets/cover-light.svg" />
  <img alt="DokiDoki — Open-Source Video, SVG-Masked Danmaku, Circles & Realtime Community System" src=".github/assets/cover-light.svg" width="100%" />
</picture>

# DokiDoki

**An open-source video community system uniting CMAF adaptive streaming, SVG-masked danmaku, interest circles, sharded realtime rooms, and hot-switchable multi-engine storage**

[![Backend CI][ci-backend-shield]][ci-backend-url]
[![Frontend CI][ci-frontend-shield]][ci-frontend-url]
[![Console CI][ci-console-shield]][ci-console-url]
![OpenAPI 3.1][openapi-shield]
![5 Locales][i18n-en-shield]

[![Go 1.27 Zero-CGO][go-shield]](backend/README.md)
[![React 19 TanStack Start][react-shield]](frontend/README.md)
[![Nuxt 4 Nitro BFF][nuxt-shield]](console/README.md)
[![Multi-Engine Datastore][datastore-shield]](backend/docs/specs/storage-and-datastore.md)

[简体中文](README.md) · **English** &nbsp;|&nbsp; [Features](#features) · [Architecture](#architecture) · [Quick Start](#quick-start) · [Workspaces](#workspaces) · [Documentation](#documentation)

</div>

## Features

<table width="100%">
<tr>
<td width="50%" valign="top">
<h3>🎬 Streaming &amp; Masked Danmaku</h3>
<p><sub>High-frame-rate interactive playback and media pipeline</sub></p>
<ul>
<li><strong>Adaptive Transcoding</strong>: FFmpeg CMAF multi-bitrate segments, timeline sprite sheets, and multi-tier covers</li>
<li><strong>SVG-Masked Danmaku</strong>: Subject-contour mask avoidance, sharded live lanes, and track styling</li>
<li><strong>Interactive Video &amp; ASR</strong>: Branching story graphs, multi-locale subtitles, and automated speech transcription</li>
<li><strong>Collections &amp; Sync</strong>: Playlists, fingerprint-resumable uploads, and cross-device watch history merging</li>
</ul>
</td>
<td width="50%" valign="top">
<h3>🌸 Moments, Columns &amp; Circles</h3>
<p><sub>Multi-genre co-creation and interest-driven social graph</sub></p>
<ul>
<li><strong>Multi-Format Creation</strong>: Image moments, Markdown columns, visual portfolios, Q&amp;A, and community wikis</li>
<li><strong>Circles &amp; Co-Creation</strong>: Topic-focused interest circles, tag aggregation, and multi-author submissions</li>
<li><strong>Hybrid Push-Pull Feeds</strong>: Follow graph fan-out paired with time-decayed popularity rankings</li>
<li><strong>Full-Text &amp; Vector Search</strong>: Cross-genre lexical and embedding retrieval across videos, posts, and creators</li>
</ul>
</td>
</tr>
<tr>
<td width="50%" valign="top">
<h3>⚡ Realtime Rooms &amp; Delivery</h3>
<p><sub>Dedicated stateful gateway isolated from core API latency</sub></p>
<ul>
<li><strong>Standalone Gateway</strong>: <code>realtime-gateway</code> serves WebSocket / SSE with stateless HMAC tickets and graceful quiescing</li>
<li><strong>Sharded Rooms &amp; Pub/Sub</strong>: 16-channel client pool, presence broadcasts, and Redis / NATS cross-node backplane</li>
<li><strong>Categorized Inbox</strong>: Multi-category notifications, quiet-hour policies, and batched email digests</li>
<li><strong>Native Push Channels</strong>: Unified WebPush, Apple APNs, and Firebase Cloud Messaging (FCM) delivery</li>
</ul>
</td>
<td width="50%" valign="top">
<h3>🪪 Identity, Vanity &amp; Ledger</h3>
<p><sub>Zero-trust credentials paired with programmable incentives</sub></p>
<ul>
<li><strong>Passwordless &amp; MFA</strong>: Email / UID / handle login, magic links, TOTP, and WebAuthn Passkeys</li>
<li><strong>Vanity Vault &amp; Cosmetics</strong>: Atomic short-UID claiming with cooldowns, profile decorations, and verified badges</li>
<li><strong>Trigger Rule Workshop</strong>: Safe expression engine for growth quests, seasonal events, and reward grants</li>
<li><strong>Double-Entry Coin Ledger</strong>: Experience tiers and idempotent double-entry currency, tipping, and store flows</li>
</ul>
</td>
</tr>
<tr>
<td width="50%" valign="top">
<h3>🛡️ Governance &amp; Risk Control</h3>
<p><sub>Crowdsourced peer moderation and automated anti-abuse</sub></p>
<ul>
<li><strong>Disciplinary Jury</strong>: Anonymized case sampling, peer voting, public rulings, and appeal workflows</li>
<li><strong>Millisecond Filtering</strong>: Hot-reloaded Aho-Corasick multi-locale keyword matching and tiered review queues</li>
<li><strong>Adaptive Rate Limiting</strong>: Dual-key sliding windows, risk-scored CAPTCHA challenges, and session profiling</li>
<li><strong>Anti-Spam Rollbacks</strong>: Async bot-traffic scrubbing, progressive bans, and engagement counter reconciliation</li>
</ul>
</td>
<td width="50%" valign="top">
<h3>🌐 Multi-Locale UI &amp; Federation</h3>
<p><sub>Purpose-built web workspaces and open protocol bridges</sub></p>
<ul>
<li><strong>Purpose-Built Web UIs</strong>: OKLab borderless acrylic community client + step-up authenticated admin console</li>
<li><strong>Native 5-Locale Typography</strong>: Stateless <code>zh-Hans</code> / <code>zh-Hant</code> / <code>en</code> / <code>ja</code> / <code>ko</code> negotiation, translation, and <code>:lang()</code> CJK routing</li>
<li><strong>Developer Platform</strong>: Scoped Personal Access Tokens (PAT), signed outbound Webhooks, and Bot APIs</li>
<li><strong>Open Web Bridges</strong>: RSS feeds, oEmbed rich cards, and ActivityPub / AT Protocol federation bridges</li>
</ul>
</td>
</tr>
</table>

## Architecture

```mermaid
flowchart TB
    subgraph Entry["Clients & Single Machine Contract (OpenAPI 3.1)"]
        direction LR
        FE["frontend · Community Client<br/>React 19 · TanStack Start · OKLab Optical UI"]:::client
        CON["console · Admin Console<br/>Nuxt 4 · Vue 3 · Nitro Step-Up BFF"]:::console
        OPEN["Open Ecosystem<br/>PAT · Webhook · RSS · ActivityPub / AT"]:::open
    end

    subgraph Online["Online Service Processes (CGO_ENABLED=0)"]
        direction LR
        SRV["server<br/>Unified /api/v1 · 5-Locale Negotiation · Session & RBAC"]:::online
        GW["realtime-gateway<br/>WebSocket / SSE · Stateless HMAC Tickets · Sharded Rooms"]:::online
    end

    subgraph Async["Async Compute & Self-Healing Operations"]
        direction LR
        MW["media-worker<br/>FFmpeg CMAF · Sprite Sheets · ASR Subtitles"]:::worker
        AW["async-worker<br/>Rankings · Anti-Abuse Scrubbing · Search Reconcile"]:::worker
        OPS["system-updater / dokidoki-ops<br/>Ed25519 Signed Rollback · Offline Recovery CLI"]:::worker
    end

    subgraph Microkernel["Go 1.27 Three-Module Microkernel & Autonomous Extension Tree"]
        direction TB
        KERN["kernel (stdlib-only DAG & lifecycle) ← contracts (narrow SPIs & HTTP envelope)"]:::kernel
        EXT["extcatalog Static Named Assembly · Zero leaf-to-leaf imports<br/>system · platform · domains (7 domain groups) · integrations"]:::kernel
    end

    subgraph Storage["Zero-Config Embedded Boot ⇄ Online Probing & Live Migration"]
        direction LR
        LOCAL["Single-Node Zero External Deps (./data/)<br/>4 Isolated SQLite DBs (control / data / jobs / audit) + Local FS & Memory Bus"]:::storage
        SCALE["Stateless HA Cluster (CLUSTER_MODE=stateless_ha)<br/>PostgreSQL 17 · MongoDB 8 · Redis · NATS · S3 · Search Engines"]:::storage
    end

    FE & CON & OPEN --> SRV
    FE & CON --> GW
    SRV & GW & MW & AW & OPS --> EXT
    EXT --> KERN
    EXT --> LOCAL
    LOCAL <-->|"Live Probing · Lock-Free EpochPool Hot-Switch & Migration"| SCALE

    classDef client fill:#FFEAF0,stroke:#E05275,stroke-width:1.6px,color:#18181B
    classDef console fill:#E8FBF2,stroke:#16A36A,stroke-width:1.6px,color:#18181B
    classDef open fill:#EEF4FF,stroke:#3B6FD4,stroke-width:1.6px,color:#18181B
    classDef online fill:#FCE7F3,stroke:#DB2777,stroke-width:1.6px,color:#18181B
    classDef worker fill:#FEF3C7,stroke:#D97706,stroke-width:1.6px,color:#18181B
    classDef kernel fill:#F3E8FF,stroke:#7E42CE,stroke-width:1.6px,color:#18181B
    classDef storage fill:#E0F7FA,stroke:#0E8A9E,stroke-width:1.6px,color:#18181B
```

- **Physical Leaf Autonomy & Static Assembly**: `backend/kernel` (Go stdlib only) ← `backend/contracts` ← `backend/extensions` form a strict DAG. Each leaf owns its routes, 5-locale dictionaries, engine-agnostic repositories, and `openapi.yaml` fragment with zero leaf-to-leaf imports; `extcatalog` generates named bindings across 7 profiles, and removing any domain leaf still compiles cleanly (`tests/archcold`).
- **Zero-Config Single-Node to Live Multi-Engine Scaling**: Empty env vars boot four isolated pure-Go SQLite databases (`control.db`, `data.db`, `jobs.db`, `audit.db`), a `0600` master key, and local storage under `./data/`; operators can probe, migrate, and hot-switch live via lock-free `EpochPool` coordinators in the console to PostgreSQL, MongoDB, Redis, NATS, and S3 (with transactional outbox and idempotent inbox guarantees).
- **Single OpenAPI 3.1 Contract Across Workspaces**: `backend/.cache/final-openapi.yaml` is exported from the active catalog profile and drives strongly typed SDK generation and drift checks (`sync:openapi:check`) in both `frontend/` and `console/` without hand-written shadow DTOs.
- **Compute Isolation & Ed25519 Self-Healing Releases**: Heavy transcoding, ASR, search reconciliation, and anti-abuse jobs run in isolated workers outside API latency budgets; all 6 static binaries compile with `CGO_ENABLED=0` and support Ed25519-verified updates with `/readyz` rollback via `system-updater`.

## Quick Start

### Option A: One-Command Full-Stack Live Reload (Client + Console + Backend)

Requires only Docker Engine 24+ and Docker Compose v2.33+ (Linux, macOS, and Windows; zero host Go/Node/DB setup):

```sh
cd dev-scaffold
cp .env.example .env
docker compose up --watch
```

Open Community Client at `http://localhost:3000`, Admin Console at `http://localhost:3100` (complete initial admin and storage setup on first visit), and Backend API at `http://localhost:30000`.

> [!TIP]
> **Windows + WSL2 without Docker Desktop**: When editing on a Windows drive while running native Docker inside WSL2 (where 9P mounts omit Linux `inotify` events), use [`dev-scaffold/win/`](dev-scaffold/win/README.md) for atomic ext4 mirroring and instant Vite HMR / Air live reload.

### Option B: Zero-Dependency Native Backend Boot (Pure Go + Embedded SQLite)

On Linux (native Linux, WSL2, or [`.devcontainer/`](.devcontainer/devcontainer.json)) with **Go 1.27.4+**:

```sh
cd backend
make prepare
make run
```

Initializes isolated SQLite storage under `./data/` and listens on `https://127.0.0.1:30000` (ephemeral local TLS in dev; set `SERVER_TLS_MODE=proxy` behind a proxy for HTTP). Full unit tests and race checks (`make verify` / `make race`) run without Docker.

<details>
<summary><strong>Expand native frontend/console startup, Compose profiles &amp; verification gates</strong></summary>

<br />

```sh
# Native community client (http://127.0.0.1:3000, Node.js 22.12+ & pnpm 12+)
cd frontend && pnpm install --ignore-scripts && pnpm run sync:openapi && pnpm run dev

# Native admin console (http://127.0.0.1:3100)
cd console && pnpm install --ignore-scripts && pnpm run prepare && pnpm run sync:openapi && pnpm run dev

# Optional dev-scaffold profiles: realtime gateway, workers, PostgreSQL 17 & MongoDB 8.0 replica set
cd dev-scaffold && docker compose --profile realtime --profile workers --profile postgres --profile mongodb up --watch

# Full workspace verification gates (run on Linux / WSL2)
cd backend && make arch-static && make surface-check && make doccheck && make verify && make race
cd frontend && pnpm run verify
cd console && pnpm run verify
```

</details>

## Workspaces

| Workspace / Path | Stack &amp; Deliverables | Responsibility |
|---|---|---|
| [`backend/`](backend/README.md) | `Go 1.27` · `Zero-CGO` · 3 Go Modules · 6 Binaries | Pure-stdlib `kernel`, narrow `contracts`, four-quadrant `extensions/`, static catalog assembler, and architecture/doc governance tools |
| [`frontend/`](frontend/README.md) | `React 19` · `TanStack Start` · `Vite 8` · `pnpm Monorepo` | Community client: OKLab dynamic palettes, borderless luminous acrylic UI, 7 narrow host ports, OpenAPI SDK, and 16-shard realtime pool |
| [`console/`](console/README.md) | `Nuxt 4` · `Vue 3` · `Reka UI` · `Nitro BFF` | Admin &amp; ops console: streaming same-origin BFF, step-up auth (TOTP / Passkey), 7 governance domains, and live datastore migration UI |
| [`dev-scaffold/`](dev-scaffold/README.md) | `Docker Compose Watch` · `Air` · [`win/`](dev-scaffold/win/README.md) | Cross-platform one-container-per-tier dev harness isolated from production images, wiring ports/origins, Go live reload, and frontend HMR |
| [`.devcontainer/`](.devcontainer/devcontainer.json) | `Dev Containers` · `Linux Toolchain` | Containerized Linux workspace configuration for reproducible builds and verification |
| [`.github/workflows/`](.github/workflows/backend.yml) | `GitHub Actions` | [`backend.yml`](.github/workflows/backend.yml), [`frontend.yml`](.github/workflows/frontend.yml), and [`console.yml`](.github/workflows/console.yml) CI pipelines, race checks, drift gates, and `doccheck` |

## Documentation

| Category | Entrypoints |
|---|---|
| **Development &amp; Ops** | [Development &amp; Testing](backend/docs/guides/development-and-testing.md) · [Operations &amp; Self-Healing Release](backend/docs/guides/operations-and-release.md) · [Binaries &amp; Profiles](backend/cmd/README.md) · [Dev Scaffold](dev-scaffold/README.md) |
| **Protocols &amp; Storage** | [HTTP, Auth &amp; RBAC](backend/docs/specs/http-and-auth.md) · [5-Locale i18n &amp; Expressions](backend/docs/specs/i18n-and-expression.md) · [Storage &amp; Datastore Contract](backend/docs/specs/storage-and-datastore.md) · [Domain Catalog](backend/docs/specs/domain-catalog.md) · [Config Reference](backend/docs/specs/configuration.md) |
| **Backend Microkernel** | [Module Overview](backend/docs/architecture/overview.md) · [Microkernel &amp; Lifecycle](backend/docs/architecture/kernel-and-lifecycle.md) · [Leaf Autonomy &amp; Bindings](backend/docs/architecture/extension-autonomy.md) · [Datastore &amp; Integrations](backend/docs/architecture/data-and-integrations.md) |
| **Client &amp; Console** | [Frontend Docs Hub](frontend/docs/README.md) · [OKLab Optical Acrylic &amp; Motion](frontend/docs/architecture/optical-and-motion-system.md) · [Console Docs Hub](console/docs/README.md) · [Governance Design &amp; Ripple](console/docs/architecture/design-system-and-motion.md) |
| **Roadmap &amp; History** | [Backend Docs Hub](backend/docs/README.md) · [Implemented Features](backend/docs/plans/backend-features-implemented.md) · [Planned Features](backend/docs/plans/backend-features-unimplemented.md) · [Architecture Evolution &amp; ADRs](backend/docs/changelog/architecture-evolution.md) |

<!-- MARKDOWN REFERENCE SHIELDS & LINKS -->
[ci-backend-shield]: https://img.shields.io/github/actions/workflow/status/reina0721/dokidoki/backend.yml?branch=main&style=flat-square&label=Backend%20CI&logo=go&logoColor=white
[ci-backend-url]: https://github.com/reina0721/dokidoki/actions/workflows/backend.yml
[ci-frontend-shield]: https://img.shields.io/github/actions/workflow/status/reina0721/dokidoki/frontend.yml?branch=main&style=flat-square&label=Frontend%20CI&logo=react&logoColor=white
[ci-frontend-url]: https://github.com/reina0721/dokidoki/actions/workflows/frontend.yml
[ci-console-shield]: https://img.shields.io/github/actions/workflow/status/reina0721/dokidoki/console.yml?branch=main&style=flat-square&label=Console%20CI&logo=nuxt&logoColor=white
[ci-console-url]: https://github.com/reina0721/dokidoki/actions/workflows/console.yml
[openapi-shield]: https://img.shields.io/badge/Contract-OpenAPI%203.1-3EB489?style=flat-square&logo=openapiinitiative&logoColor=white
[i18n-en-shield]: https://img.shields.io/badge/i18n-zh--Hans%20%7C%20zh--Hant%20%7C%20en%20%7C%20ja%20%7C%20ko-F06E8E?style=flat-square
[go-shield]: https://img.shields.io/badge/Backend-Go%201.27%20%C2%B7%20Zero--CGO-199BB6?style=flat-square&logo=go&logoColor=white
[react-shield]: https://img.shields.io/badge/Client-React%2019%20%C2%B7%20TanStack%20Start-4581E1?style=flat-square&logo=react&logoColor=white
[nuxt-shield]: https://img.shields.io/badge/Console-Nuxt%204%20%C2%B7%20Nitro%20BFF-00DC82?style=flat-square&logo=vuedotjs&logoColor=white
[datastore-shield]: https://img.shields.io/badge/Datastore-SQLite%20%E2%87%84%20PostgreSQL%20%C2%B7%20MongoDB-9B5DE5?style=flat-square
