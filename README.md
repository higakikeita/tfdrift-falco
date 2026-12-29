# TFDrift-Falco

**Proof of change for Terraform infrastructure, powered by Falco**

[![Version](https://img.shields.io/badge/version-0.14.0-blue)](https://github.com/higakikeita/tfdrift-falco/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)
[![Go Version](https://img.shields.io/badge/Go-1.25+-00ADD8?logo=go)](https://golang.org/)
[![Falco](https://img.shields.io/badge/Falco-Compatible-blue)](https://falco.org/)
[![Docker](https://img.shields.io/badge/Docker-GHCR-2496ED?logo=docker)](https://ghcr.io/higakikeita/tfdrift-falco)

> **v0.14.0** (2026-07-20) — OpenTofu support (`auto_import.tool: terraform|tofu`)
> [Release Notes](docs/release-notes/v0.14.0.md) | [CHANGELOG](CHANGELOG.md) | [Roadmap](PROJECT_ROADMAP.md)

**[English]** | [日本語](README.ja.md)

---

## What is TFDrift-Falco?

TFDrift-Falco is a **proof-of-change** tool. Terraform declares what *should* exist; the cloud shows what *actually* exists; Falco witnesses *what happened* at runtime. TFDrift-Falco binds those three together so a change can be reconstructed after the fact — not just detected, but **proven**: what changed, who changed it, when, and how the result differs from the declared state.

```
Someone modifies a security group via AWS Console
  → Falco captures the CloudTrail event in real-time (the witness)
    → TFDrift-Falco compares live state against Terraform state (the declaration)
      → A verdict with evidence: actor, time, resource, and the exact difference
```

### Detection is not proof

A periodic scan can tell you that reality and declaration disagree. It cannot tell you who moved first, or whether the difference was an approved change, an emergency fix, or an attacker. Proof needs an evidence chain:

| Link in the chain | Source |
|---|---|
| Declared state | Terraform / OpenTofu state |
| Observed state | Live cloud resource discovery |
| Runtime event | Falco (CloudTrail / Audit Log / Activity Log plugins) |
| Actor and time | IAM identity, API key, or service account on the event |
| Verdict | Unmanaged, missing, or modified — with the attribute-level difference |

Where a link is missing, TFDrift-Falco says so instead of guessing: coverage is implemented for a core set of resource types per cloud (see [Provider Capabilities](#provider-capabilities)), and Azure is event-detection only today. A verdict is only as strong as its evidence, and the limits are part of the output.

---

## Quick Start

> 🔒 **Run it on a trusted network only.** The API server has **no built-in authentication** yet and Falco gRPC defaults to plaintext, so the quickstart publishes all ports on `127.0.0.1` (localhost) by design. Do **not** bind to `0.0.0.0` or expose it to the public internet without adding authentication + TLS in front. See [SECURITY.md](SECURITY.md).

**Try the API server locally** (Go 1.25+, no cloud credentials needed to boot):

```bash
git clone https://github.com/higakikeita/tfdrift-falco.git && cd tfdrift-falco
cp config.yaml.example config.yaml   # edit with your settings
go run ./cmd/tfdrift --server --config config.yaml
# → http://localhost:8080/api/v1/health
```

**Full stack — local UI/API demo** (Docker + Docker Compose):

```bash
./quick-start.sh        # generates config, TLS certs, .env (interactive; --yes for defaults)
docker compose up -d    # backend + frontend + Falco (gRPC)
```

> ⚠️ **What the default stack does — and doesn't.** `docker compose up -d` brings up the **UI, API, and Falco's gRPC channel** for exploring the app locally. It does **not** enable real-time CloudTrail drift detection: the default Falco config ships **without** the CloudTrail plugin (`deployments/falco/falco-simple.yaml` → `plugins: []`), so no live AWS events flow in. This is intentional — the plugin needs an AWS CloudTrail source (S3/SQS) and credentials, which a local demo can't assume.

**Enable real-time CloudTrail drift detection** (opt-in; needs AWS):

Real-time detection requires the Falco CloudTrail plugin and an AWS CloudTrail→S3/SQS source. Follow [docs/complete-setup-guide.md](docs/complete-setup-guide.md) to install the plugin (via `falcoctl`) and point Falco at your trail. Until you do, the stack runs as a local UI/API demo.

> **Note**: the `falco` service captures syscalls and needs a Linux host; on macOS/Windows (Docker Desktop) it will crash-loop on `scap_init`, while the backend/frontend run fine.

> **Terraform or OpenTofu**: drift detection reads state and works with both out of the box. For auto-import/remediation, set `auto_import.tool: tofu` in `config.yaml` to emit `tofu` commands instead of `terraform` (default).

See [Getting Started Guide](docs/GETTING_STARTED.md) for detailed setup.

---

## Multi-Cloud Support

TFDrift-Falco supports all three major cloud providers through a unified Provider interface.

### AWS

```yaml
providers:
  aws:
    enabled: true
    regions: [us-east-1]
    state:
      backend: s3
      s3_bucket: "your-terraform-state-bucket"
      s3_key: "terraform.tfstate"
```

500+ CloudTrail events across 40+ services. [AWS details](docs/services/index.md)

### GCP

```yaml
providers:
  gcp:
    enabled: true
    project_id: "your-gcp-project"
    state:
      backend: gcs
      gcs_bucket: "your-terraform-state-bucket"
```

170+ Audit Log events across 27+ services. [GCP setup guide](docs/gcp-setup.md)

### Azure

```yaml
providers:
  azure:
    enabled: true
    subscription_id: "your-subscription-id"
    regions: [eastus, westus2]
    state:
      backend: azurerm
      azure_storage_account: "yourstorageaccount"
      azure_container_name: "tfstate"
      azure_blob_name: "terraform.tfstate"
```

Azure support is **event-detection only** today: Activity Log events are parsed
and mapped, but resource discovery and state comparison are **not implemented**
(there is no Azure SDK integration yet — it is on the roadmap). [Azure details](docs/release-notes/v0.9.0.md)

### Provider Capabilities

| Capability | AWS | GCP | Azure |
|---|---|---|---|
| Real-time event detection¹ | CloudTrail | Audit Logs | Activity Logs |
| Resource discovery² | Yes (core types) | Yes (core types) | **No (planned)** |
| State comparison² | Yes (core types) | Yes (core types) | **No (planned)** |
| Terraform Backend | S3 | GCS | Azure Blob |
| Falco Plugin | aws_cloudtrail | gcpaudit | azureaudit |

¹ Event detection is driven by an event-name mapping table (hundreds of events
per cloud); it flags *that* a managed resource changed. See the Falco rule for
the exact set that is inspected.
² Discovery + state comparison (finding unmanaged/missing/modified resources by
diffing live cloud state against Terraform state) is implemented for a core set
of resource types per cloud, not the full service surface. Azure has no SDK
integration yet, so its discovery/comparison is not available.

---

## Key Features

**Real-time Detection** — Event-driven via Falco gRPC, not periodic scans.

**Three-way Drift Analysis** — Detects unmanaged resources (exists in cloud but not in Terraform), missing resources (in Terraform but deleted from cloud), and modified resources (attribute differences).

**Security Context** — Correlates IAM user identity, API keys, service accounts with every change.

**REST API + WebSocket + SSE** — Full API server with real-time streaming, provider-based filtering, and structured JSON events.

**Webhook Notifications** — Slack, Microsoft Teams, PagerDuty, or custom HTTP endpoints with automatic retries.

**Production Tooling** — Rate limiting, OpenAPI 3.0 spec, and a Kubernetes Helm Chart with HPA and NetworkPolicy.

> ⚠️ **Security note:** The API server has **no built-in authentication** yet (JWT/API-Key auth is on the [security roadmap](SECURITY.md), not implemented). Run TFDrift-Falco on localhost or a trusted network only, behind your own gateway/mTLS — do **not** expose it directly to the public internet.

---

## Architecture

```
 AWS CloudTrail ─┐
 GCP Audit Logs ─┤──→ Falco (gRPC) ──→ Provider Layer ──→ Drift Engine
 Azure Activity ─┘    (plugins)        (parse/map/discover)  (compare)
                                                                  │
                              ┌────────────────┬──────────────────┤
                              ▼                ▼                  ▼
                         GraphDB          Webhook            API Server
                       (in-memory)     (Slack/Teams)     (REST + WS + SSE)
                                                               │
                                                          React UI
                                                     (Graph/Table/Split)
```

See [Architecture Documentation](docs/architecture.md) for details.

---

## API

```bash
# REST endpoints
GET  /api/v1/drifts        # Drift alerts (with filtering)
GET  /api/v1/events        # Falco events
GET  /api/v1/graph         # Causal graph (Cytoscape format)
GET  /api/v1/state         # Terraform state overview
GET  /api/v1/stats         # Statistics
GET  /api/v1/providers     # Provider capabilities
GET  /health               # Health check

# Real-time
GET  /api/v1/stream        # SSE event stream
WS   /ws                   # WebSocket (supports provider filtering)
```

Full specification: [OpenAPI 3.0](docs/api/openapi.yaml)

---

## Deployment

### Docker Compose

```bash
docker compose up -d
# Frontend: http://localhost:3000
# Backend:  http://localhost:8080/api/v1
# WebSocket: ws://localhost:8080/ws
```

### Kubernetes (Helm)

```bash
helm install tfdrift ./charts/tfdrift-falco
```

### Build from Source

```bash
make build    # Binary: ./bin/tfdrift
make test     # Run tests
make lint     # Run linter
```

---

## Documentation

| Document | Description |
|---|---|
| [Getting Started](docs/GETTING_STARTED.md) | Step-by-step setup guide |
| [Architecture](docs/architecture.md) | System design and data flow |
| [GCP Setup](docs/gcp-setup.md) | GCP-specific configuration |
| [API Reference](docs/api/openapi.yaml) | OpenAPI 3.0 specification |
| [Operations Runbook](docs/operations/runbook.md) | Incident playbooks for SRE |
| [Deployment](docs/deployment.md) | Production deployment options |
| [Contributing](CONTRIBUTING.md) | Development workflow |
| [Versioning](VERSIONING.md) | Release policy and checklist (24 items) |
| [Roadmap](PROJECT_ROADMAP.md) | v0.10.0 → v1.0.0 plan |
| [Changelog](CHANGELOG.md) | Version history |

---

## Why Falco?

> Terraform tells you **what should exist**. Falco tells you **what actually happened**.

Traditional drift detection runs periodic scans — by the time you find the change, you've lost *who* did it and *why*. Falco watches cloud audit logs in real-time through its plugin framework, capturing the actor, the action, and the intent at the moment of change.

TFDrift-Falco bridges these two worlds: the blueprint (Terraform) and the witness (Falco).

Read the full story: [Why Falco?](docs/WHY_FALCO_STORY.md)

---

## Contributing

Contributions are welcome. See [CONTRIBUTING.md](CONTRIBUTING.md) for development setup, coding standards, and PR guidelines.

## License

[MIT](LICENSE)
