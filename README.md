# VentoryGo

**Self-hosted invoicing for freelancers and small businesses, without worrying about tax rules, number sequences, or PDF layout.** Write an invoice, watch the DIN 5008 PDF update live as you type, issue it, and download the finished file.

VentoryGo runs on your own server. The Go backend is engineered around the invariants of an invoice that must never break: every cent adds up, no invoice number is skipped or reused, and no user ever sees another user's data.

[![CI](https://github.com/Mirac61/VentoryGo/actions/workflows/ci.yml/badge.svg)](https://github.com/Mirac61/VentoryGo/actions/workflows/ci.yml)
[![Security](https://github.com/Mirac61/VentoryGo/actions/workflows/security.yml/badge.svg)](https://github.com/Mirac61/VentoryGo/actions/workflows/security.yml)
[![Go 1.27+](https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![License: AGPL-3.0](https://img.shields.io/badge/License-AGPL--3.0-blue.svg)](LICENSE)

<p align="center">
  <img src="docs/screenshots/editor.png" alt="VentoryGo split-screen invoice editor with live DIN 5008 PDF preview" width="900">
</p>

## Highlights

- **Live editor.** Edit sender, customer, and line items on the left and watch the PDF update on the right, with debounced autosave.
- **Exact money.** Amounts are `int64` cents and VAT rates are basis points (`1900` = 19 %), never floats.
- **Gap-free invoice numbers.** Assigned atomically per user and year on `issue` (`INV-2026-0001`). Issued invoices are immutable.
- **German tax rules.** Per-line-item VAT and small-business exemption (§ 19 UStG) with the required legal notice.
- **In-process PDFs.** DIN 5008 Form B rendered directly in Go with embedded fonts — no headless browser required.
- **Sessions & tenant isolation.** Foreign resource IDs return `404`, not `403`. Sessions use `HttpOnly` cookies, SHA-256 token hashes in Postgres, rate limiting, and concurrency-capped Argon2id.

<p align="center">
  <img src="docs/screenshots/dashboard.png" alt="VentoryGo dashboard showing invoices, status badges, and totals" width="900">
</p>

## Architecture

The backend is split by domain (`internal/auth`, `internal/customer`, `internal/invoice`), each structured into handler, service, and repository interfaces (PostgreSQL via `pgx` for production/integration tests, in-memory fakes for fast unit tests). Pending SQL migrations run automatically on startup.

```mermaid
flowchart LR
  Browser["Browser"] --> SPA["React 19 + Vite (:5173)"]
  SPA -->|"/api/*"| API["Go / Gin API (:8080)"]
  API --> Auth["internal/auth"]
  API --> Customer["internal/customer"]
  API --> Invoice["internal/invoice + PDF"]
  Auth --> DB[("PostgreSQL 16")]
  Customer --> DB
  Invoice --> DB
```

## Prerequisites

- **Docker** with Docker Compose
- **Go 1.27+** ([go.dev/dl](https://go.dev/dl/))
- **Node.js 24+** and **npm** ([nodejs.org](https://nodejs.org/))

## Getting Started

Create both `.env` files from their templates (use the same Postgres password in both and uncomment `COOKIE_SECURE=false` in `backend/.env` for local HTTP), then start the stack with one command:

```bash
cp .env.example .env
cp backend/.env.example backend/.env

./scripts/dev.sh      # Linux, macOS
.\scripts\dev.ps1     # Windows (PowerShell 7+)
```

Or run PostgreSQL, migrations, and the backend completely in Docker:

```bash
docker compose --profile docker up -d
```

## Usage

Open [http://localhost:5173](http://localhost:5173), register an account, create a draft in the editor, and click **Rechnung ausstellen** (*Issue invoice*) to assign its invoice number and download the PDF.

## Development & Tests

The `Makefile` wraps the common local workflows (run `make help` for all targets):

```bash
make watch    # start Postgres + live-reloading backend (air), frontend, and dev proxy
make dev      # start the stack via mprocs without backend reload
make tests    # run full backend (against isolated invoice_test DB) & frontend tests
make lint     # gofmt, go vet, oxlint, and TypeScript type-check
make fmt      # format Go and frontend code
make stop     # stop Postgres (keeps data)
```

For quick checks without a running database:

```bash
(cd backend  && test -z "$(gofmt -l .)" && go vet ./... && go test -short -race ./...)
(cd frontend && npm run lint && npm test && npm run build)
```

CI (`.github/workflows/ci.yml`) runs the full `go test -race ./...` suite against PostgreSQL 16; see [`CONTRIBUTING.md`](CONTRIBUTING.md#tests) for `TEST_DATABASE_URL` details.

## Documentation

| Document | Contents |
|---|---|
| [`docs/architecture.md`](docs/architecture.md) | System overview, backend layers, DB ER diagram, atomic numbering, and autosave flow |
| [`docs/self-hosting.md`](docs/self-hosting.md) | Production deployment with Docker Compose, Caddy TLS proxy, and Postgres backups |
| [`CONTRIBUTING.md`](CONTRIBUTING.md) | Setup details, branch & commit conventions, migrations, and Postgres test DB |
| [`backend/README.md`](backend/README.md) | REST API endpoints, error format, cent/quantity math, and Argon2id load-test numbers |
| [`frontend/README.md`](frontend/README.md) | React routes, auth state, autosave queue, and `pdfjs-dist` canvas mechanics |
| [`scripts/README.md`](scripts/README.md) | Step-by-step dev script behavior, `mprocs` support, and common error messages |
| [`docs/adr/README.md`](docs/adr/README.md) | Architecture Decision Records (server-side sessions, Maroto v2, rate limiting) |
| [`SECURITY.md`](SECURITY.md) | How to report security vulnerabilities privately |

## License

[AGPL-3.0](LICENSE)
