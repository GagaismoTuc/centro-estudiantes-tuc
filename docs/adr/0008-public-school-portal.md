# ADR 0008 — Public School portal without login and strict Law 25.326 privacy boundary

Status: accepted · Date: 2026-12-01 · Issue: #182

## Context

Students, families and teachers need to check inter-course rankings, upcoming calendar events, live match schedules and (optionally) published financial accountability summaries on low-end phones over mobile data without creating an account or holding an Access code. At the same time, the platform stores personal data of minors in `roster_members`, `point_entries` (`recorded_by_name`) and `finance_accountability_reports` (`published_by_name`, `report` JSON), and enforces strict multi-tenant isolation under PostgreSQL Row-Level Security (ADR 0001) and Argentine Law 25.326 (`AGENTS.md`).

## Decision

- **Platform-level School slug managed by Platform admin only:** `organizations` gains a unique, lowercase, URL-safe `slug` column (`text`, nullable until assigned). Only the Platform admin assigns or updates a School's `slug` through `api/cmd/admin` using `MIGRATE_DATABASE_URL` (the same operator pattern used for `shared-contacts`). The runtime role `ce_app` retains `SELECT`-only access on `organizations` and never updates slugs at runtime.
- **Unauthenticated read-only tenant resolution:** Public endpoints live under `/public/schools/{slug}/...` (served at `/api/public/schools/{slug}/...`). Every handler validates slug syntax, looks up `SELECT id, name FROM organizations WHERE kind = 'school' AND slug = $1` (returning `404 {"error": "not_found"}` without tenant enumeration when absent or unconfigured), and executes all tenant-owned reads inside `db.WithTenantOptions(ctx, pool, orgID, pgx.TxOptions{AccessMode: pgx.ReadOnly}, ...)`. This preserves ADR 0001 rule 6 (no new `set_config` helpers) while enforcing PostgreSQL read-only transactions.
- **Strict public DTO boundary:** Public HTTP serializers are distinct Go types from authenticated admin serializers and structurally omit `recorded_by`, `recorded_by_name`, `published_by`, `published_by_name`, Roster fields (`full_name`, `document_number`) and any personal names of minors. Draft Calendar Events and non-public Financial accountability reports are filtered out in SQL queries.
- **Configurable public accountability without breaking snapshot immutability:** A tenant-scoped RLS table `school_portal_settings` stores `public_accountability_enabled` (default `false`), and `finance_accountability_reports` adds `public_visible` (default `false`). `ce_app` receives column-level `GRANT UPDATE (public_visible)` only on `finance_accountability_reports` (matching the pattern in migration `00005`), leaving frozen `report` JSON, `term`, period dates and publisher metadata strictly immutable.
- **Lightweight mobile-first public Web UI:** Routes under `/escuela/:slug` render outside `SessionProvider`, make zero `/auth/me` calls, establish zero WebSockets or SSE connections, and update schedules via explicit lightweight HTTP refreshes (`"Actualizar"`).

## Considered Options

- **Sharing authenticated DTOs and redacting sensitive fields in handlers.** Rejected: fragile when future fields are added to authenticated models; separate public DTO structs fail closed by construction.
- **Exposing an authenticated HTTP admin API for Platform admins.** Rejected: no Platform admin HTTP surface exists today; `api/cmd/admin` already owns cross-tenant platform operations under `MIGRATE_DATABASE_URL`.
- **Granting general `UPDATE` on `finance_accountability_reports`.** Rejected: breaks the invariant that a published Financial accountability report is a frozen snapshot.
- **WebSockets or SSE for live schedules.** Rejected: unnecessary battery/data cost on low-end phones at school; explicit HTTP refresh meets the need cleanly.

## Consequences

- `organizations.slug` migrations, `api/cmd/admin`, `api/internal/db/**`, new RLS tables/policies and `openapi/openapi.yaml` changes touch `riesgo` paths and require `risk` review plus cross-tenant and zero-PII integration tests (CS-5, CS-7).
- Public portal responses must be tested directly through HTTP handlers against real PostgreSQL to verify 404 non-enumeration, draft exclusion, accountability visibility gating and absence of `recorded_by_name`, `published_by_name` and `roster_members` data.
