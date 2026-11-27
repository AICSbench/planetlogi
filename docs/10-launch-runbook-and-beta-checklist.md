# PlanetLogi — Staged Beta Rollout & Production Launch Runbook

> **Task**: `P5-OPS-01` • **Architecture**: Cloudflare Pages (Static Web + PWA) + Multi-VPS Stateless Go API (`GET /healthz`, `GET /readyz`, `GET /metrics`) + Managed PostgreSQL 16 + Redis 7 + Cloudflare R2.

## 1. Pre-Launch Gates (All Green Required)
- [x] **Code & Tests**: `go vet ./...`, `go test -race ./...` (all packages), `pnpm i18n:check`, `pnpm -r typecheck`, `pnpm -r lint`, `pnpm -r test`, `pnpm -r build` (PWA + prerendered `/en/index.html` & `/id/index.html`).
- [x] **Security & Privacy Audit (`P5-QA-01`)**: Zero Critical/High issues; CSP/XSS/CSRF headers active; UU PDP & COPPA data export + erasure verified.
- [x] **Feature-First Policy**: `BILLING_ENABLED=false` during Closed Beta & initial pilot so all Grades 1–6 features remain 100% unlocked; toggle `BILLING_ENABLED=true` only when payment gateway keys (Midtrans/Xendit + Stripe) are live.
- [x] **HA Failover & Load Balancing**: At least 2 stateless Go API nodes behind Cloudflare Load Balancer / Caddy health checks (`/readyz` every 10s, automatic drain on `503` or node outage).
- [x] **Encrypted Backups & DR (`P5-INFRA-01`)**: Daily `scripts/ops/backup-postgres.sh` tested against staging restore via `scripts/ops/restore-postgres.sh` within RPO `<24h` and RTO `<30m`.

## 2. Staged Beta Rollout Plan
1. **Stage 1 — Staging Soak (48h)**: Run `tests/load/peak-daily-orbit.k6.js` targeting P95 `<250ms` and `<1%` error rate; inspect Grafana dashboard (`docker/monitoring/grafana-dashboard.json`).
2. **Stage 2 — Closed Pilot Beta (G1–G6 Families & 2 Pilot Schools)**: Onboard 100–300 elementary students (`en` & `id`). Track D1 retention (`>=45%`), D7 retention (`>=25%`), Daily Orbit completion rate (`>=60%`), and crash-free sessions (`>=99.5%`).
3. **Stage 3 — Public Launch Cutover**:
   - Promote static build to Cloudflare Pages production (`planetlogi.com`).
   - Run zero-downtime rolling deploy across Go API VPS nodes (`api-node-1`, `api-node-2`) verifying `/readyz` returns `200` on each node before draining the next.
   - Verify Prometheus `/metrics` scraping and uptime alerts active.

## 3. Instant Rollback Procedure
- **Frontend (Cloudflare Pages)**: One-click rollback to previous deployment hash in Cloudflare Pages Dashboard (`<15s` global edge propagation).
- **Backend (Go API on Coolify / VPS)**: Redeploy previous immutable Docker image tag; because all `goose` SQL migrations are strictly additive, rollback never requires destructive schema down-migrations.
- **Database**: Restore latest verified encrypted snapshot via `scripts/ops/restore-postgres.sh`.
