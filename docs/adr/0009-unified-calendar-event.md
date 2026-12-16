# ADR 0009 — Calendar Event as the unified parent for Budgets, Schedules, Ranking stages and Finance tags

Status: accepted · Date: 2026-12-01 · Issue: #182

## Context

`event_budgets` currently live as a standalone entity (`00023_event_budgets.sql`), and `finance_entries` enforces `CHECK ((event_budget_id IS NULL) = (heading_id IS NULL))` (`00037_finance_entry_event_budget.sql`). Introducing an Annual calendar, Event schedules, Inter-course ranking stages and Finance event tagging without a single canonical parent entity would duplicate events across four modules and prevent Officers from tagging Fund Entries to small events that do not have a formal Event budget.

## Decision

- **Annual School year (`school_years`) separate from Board `Term`:** Each School organizes Courses, Ranking stages, Disciplines, Point entries, Calendar Events and Schedules under a tenant-scoped `school_years` table (`status IN ('active', 'closed')`, at most one `active` row per School via a partial unique index, optional `closed_at`, and frozen champion Course IDs captured at close time). Closing a School year rejects subsequent writes to its Courses, Ranking stages, Disciplines, Point entries, Calendar Events and Schedules; the Fund and Note register remain continuous across School years.
- **Unified `events` entity:** A tenant-scoped `events` table under `school_years` is the canonical Calendar Event for all Student center activities (`category IN ('deportiva', 'cultural', 'solidaria', 'institucional', 'recreativa')`, `status IN ('draft', 'published', 'cancelled')`, optional `cancellation_reason`, `awards_points`, `schedule_enabled`). Ranking stages (`ranking_stages.event_id`), Schedules (`schedule_blocks.event_id`), Event budgets (`event_budgets.event_id`) and Finance tags (`finance_entries.event_id`) all reference this single entity via composite `(tenant_id, id)` foreign keys (ADR 0001 rule 10).
- **Backfill of pre-existing `event_budgets`:** Linking `event_budgets` to `events` via `(tenant_id, event_id)` includes a deterministic backfill creating a School year (if absent) and a `draft` Calendar Event for every pre-existing `event_budgets` row so previously internal budgets and their linked Fund Entries keep working seamlessly without exposing them unannounced on the public School portal.
- **Finances Event tagging without weakening append-only invariants:** `finance_entries` gains an optional `event_id` composite FK (`ON DELETE RESTRICT`, backfilled from `event_budgets.event_id`), and replaces `(event_budget_id IS NULL) = (heading_id IS NULL)` with rules allowing:
  1. `event_id` set with no Event budget and no `heading_id` (small/unbudgeted events);
  2. `event_id` set on a budgeted Event with or without `heading_id` (`heading_id` still requires that the Event has an Event budget and a matching line Heading, and `event_budget_id` stays aligned);
  3. `heading_id` never set without a budgeted `event_id`.
  `finance_entries` retains `SELECT, INSERT` grants only: Event tags are immutable and corrected only via Reversal + new Entry.
- **Per-Event totals in frozen accountability snapshots:** Newly published `finance_accountability_reports` snapshots include per-Event income, expenses and net balance (preserving Event ID and title at publication) while remaining backward-compatible when reading previously published reports.
- **Shared Officer check + School admin fallback:** All authenticated writes across the four new modules reuse the shared Officer authorization check (ADR 0007) and mandatory 2FA (ADR 0001 / ADR 0002). School admins may manage Courses at any time and act as fallback managers for all four modules when the School has zero active Officers.

## Considered Options

- **Keeping `event_budgets` separate from Calendar Events.** Rejected: forces Officers to create and maintain duplicate events across Finances and Calendar and fragments Event reporting.
- **Requiring an Event budget before tagging any Fund Entry.** Rejected: creates friction for small solidarity drives or anniversary games that only need a tagged income/expense summary.
- **Allowing retroactive edits to `event_id` on existing Fund Entries.** Rejected: weakens the append-only guarantee of the Fund ledger.

## Consequences

- Schema migrations on `event_budgets` and `finance_entries` are one-way doors (`riesgo`) requiring reversible `Down` migrations and real-PostgreSQL backfill tests covering pre-existing budgeted Entries (CS-7).
- Authenticated handlers for School years, Calendar Events, Ranking and Schedules depend on the shared Officer check of `#160` (ADR 0007).
