# Spec — Student life modules (Inter-course ranking, Annual calendar, Event schedules and Finance event tagging)

Status: accepted · Date: 2026-12-01 · Issue: #182
ADRs that apply: 0008 (Public School portal without login and strict privacy boundary), 0009 (Calendar Event as the unified parent for Budgets, Schedules, Ranking stages and Finance tags), 0007 (outgoing Board loses authority when voting ends), 0002 (several roles per School), 0001 (stack, tenant isolation, two-factor rules), 0004 (who sees Due payers).

## Problem Statement

Secondary school Student centers in Tucumán already have Elections, Finances and Formal notes on the platform, but day-to-day student life — inter-course competitions across the year, the school's annual activity calendar, live schedules during the Semana del Estudiante and event-based financial accountability — still happens across scattered spreadsheets, WhatsApp messages and paper posters.

For the people involved this looks like:

- During the school's anniversary or the Semana del Estudiante, students and families ask which Course is leading and why, but scores live in a spreadsheet or notebook where edits leave no trace and disputes erode trust.
- Students, teachers and families cannot quickly check upcoming school activities or live match schedules from a low-end phone on mobile data without creating an account or hunting through chat groups.
- When rain or delays force a match to move from the patio to the hall, Officers cannot update the schedule quickly from their phone and notify everyone in one place.
- In Finances, Officers can only link a Fund Entry to an Event budget together with a Heading; smaller Events without a formal budget (such as an anniversary game or solidarity drive) cannot be tagged to produce a per-Event balance or a public accountability summary.
- When a School year ends, the record of participating Courses, Ranking champions, Calendar Events and Schedules is lost between Boards.

## Solution

Extend the platform with four cohesive student-life modules — **Inter-course ranking**, **Annual calendar**, **Event schedules**, and **Event tagging & reporting in Finances** — exposed through a lightweight, mobile-first public **School portal** (`/escuela/<slug>`) with zero login required and strict Law 25.326 privacy guarantees, while leaving the core logic of Elections, Finances (append-only ledger) and Formal notes intact.

- **School year & closing:** Each School organizes Courses, Ranking stages, Calendar Events and Schedules under an annual **School year** (Ciclo lectivo, distinct from a Board's Term). Closing a School year freezes its Courses, Ranking (recording champion Course(s)), Calendar and Schedules as read-only historical archives browseable in both the authenticated panel and the public School portal, while the Fund remains continuous across years.
- **Public School portal:** Each School gets a public URL slug configured by the Platform admin. Anyone in the school community (students, families, teachers) can view current and archived Rankings, published/cancelled Calendar Events, lightweight HTTP-refreshed Event Schedules and (when enabled by the School) published Financial accountability reports — with zero personal names of minors exposed.
- **Unified Event model:** A Calendar **Event** is the single canonical entity for school activities. It has fixed categories, a `draft → published → cancelled` lifecycle, and can optionally attach an Event budget, a Ranking stage, a day-by-day Schedule and tagged Fund Entries.
- **Audited Ranking & agile Schedules:** Courses are independent of the Roster. Points are recorded in an immutable append-only ledger of Point entries and Point reversals. Any Event can enable a Schedule with flexible Course participants, mobile-first in-place rescheduling, and a quick `"Cargar puntos"` shortcut when a block is marked `Finalizado`.
- **Finances extension without duplication:** Fund Entries can optionally tag any Calendar Event at creation time (without requiring a budget or Heading; Heading becomes optional when the Event has a budget). Financial accountability reports remain frozen snapshots, now including per-Event totals and a configurable public visibility switch.

## User Stories

### Public School portal and privacy

1. As a Platform admin, I want to assign and update a unique URL slug for a School, so that its community has a stable public link (`/escuela/<slug>`).
2. As a Student, parent or teacher, I want to open my School's public portal without logging in or needing an Access code, so that I can check rankings, upcoming events and schedules immediately from any phone.
3. As a School, I want the public portal to show only my School's data, so that strict multi-tenant isolation holds for public traffic as well as authenticated traffic.
4. As a School authority, I want the public portal to never display personal names of minors (neither Roster members nor the Officers who recorded points or published reports), so that we comply with Argentine Law 25.326.
5. As a Student on a low-end phone with slow mobile data, I want the public portal pages to be lightweight and mobile-first with no heavy assets or persistent WebSocket connections, so that they load reliably at school.
6. As a community member visiting an unknown or non-existent School slug, I want a clean not-found response without leaking information about other Schools, so that tenant enumeration is avoided.
7. As a community member, I want to switch between the active School year and closed past School years in the public portal, so that I can browse previous champions, rankings, calendars and schedules.

### Roles, two-factor authentication and School year lifecycle

8. As an Officer with 2FA enabled, I want to manage School years, Courses, Ranking stages, Disciplines, Point entries, Calendar Events and Schedules, so that the Board runs student-life activities autonomously.
9. As a School admin with 2FA enabled, I want to manage Courses and act as a fallback manager for these modules when the Student center has no active Board, so that school activities are never blocked by a headless center.
10. As an Officer or School admin without 2FA completed, I want write actions on all four new modules to be refused with `mfa_required`, so that security matches Elections, Finances and Notes.
11. As an outgoing Officer whose Election voting has ended, I want write actions on all four new modules to be refused with `forbidden` (ADR 0007), so that an outgoing Board cannot alter rankings, schedules or calendars after losing office.
12. As a Student without Officer or School admin roles, I want write endpoints on all four new modules to answer `forbidden`, so that only authorized people can modify school data.
13. As an Officer, I want to create a School year (for example `2026`) independently of the current Board Term, so that a mid-year Election does not reset the annual inter-course competition.
14. As an Officer (or School admin fallback), I want to close a School year once it finishes, so that its Courses, Ranking (including the champion Course or tied champions), Calendar and Schedules become read-only historical records.
15. As an Officer, I want any attempt to modify Courses, Ranking stages, Point entries, Calendar Events or Schedules belonging to a closed School year to be refused, so that historical records remain trustworthy across Terms.

### Inter-course ranking

16. As an Officer or School admin, I want to create and edit Courses for a School year with a name and an optional color or badge, so that every participating division (such as `1° A` through `6° B`) is clearly identified without touching the Roster.
17. As an Officer or School admin, I want to archive a Course in an active School year, so that it is hidden from the active leaderboard while preserving its historical Point entries.
18. As an Officer, I want to create, reorder and edit Ranking stages for a School year (such as `Cumpleaños del Colegio`, `Actividades Intermedias`, `Semana del Estudiante`), optionally linking each stage to a Calendar Event, so that the competition mirrors our school's annual milestones.
19. As an Officer, I want to create and edit Disciplines (games or activities) inside a Ranking stage, so that points are broken down per game.
20. As an Officer, I want to record a positive Point entry (award) or negative Point entry (penalty) for a Course in a Ranking stage — either under a specific Discipline or directly at stage level for general bonuses or penalties — with date, reason and detail, so that every score change is transparent.
21. As an Officer, I want Point entries to be strictly immutable (append-only, never edited or deleted), so that no one can silently alter the leaderboard.
22. As an Officer, I want to correct a mistaken Point entry by recording a Point reversal referencing the original entry with a reason, so that errors are fixed transparently just like in Finances.
23. As an Officer, I want to prevent reversing the same Point entry twice, so that double-reversals cannot corrupt totals.
24. As an Officer or School admin in the authenticated panel, I want to see the full audit trail of Point entries including which Officer or School admin recorded each one, so that internal accountability is complete.
25. As a community member on the public portal, I want to see the active Courses ranked by cumulative points with top positions highlighted, so that I immediately know who is leading.
26. As a community member, I want tied Courses to share the same rank number (for example two 1st places followed by 3rd place) with no arbitrary automatic tiebreaker, so that standings are fair and clear.
27. As a community member, I want a Course's cumulative score to reflect penalties faithfully even if the total goes below zero, so that the leaderboard always matches the sum of the immutable ledger.
28. As a community member, I want to expand or open a Course's breakdown by Ranking stage, Discipline and individual Point entries (showing date, points, reason and detail, without exposing any minor's personal name), so that I can verify how every Course's score was earned.

### Annual calendar

29. As an Officer, I want to create Calendar Events for a School year with title, start/end date, optional time, location, description, fixed category (`Deportiva`, `Cultural`, `Solidaria`, `Institucional`, `Recreativa`) and whether it awards ranking points, so that all student-center activities live in one calendar.
30. As an Officer, I want newly created Events to start in `Borrador` (draft) status and only appear on the public School portal once I explicitly publish them, so that we can prepare events and schedules in advance without exposing work in progress.
31. As an Officer, I want to edit a draft or published Event's details, so that dates, places or descriptions stay accurate.
32. As an Officer, I want to cancel a published Event with an optional cancellation reason, so that it remains visible on the public Calendar marked as `"Cancelado"` instead of disappearing silently.
33. As a community member on the public portal, I want to view upcoming and past published (and cancelled) Events for a School year and filter them by category, so that I can plan my participation easily.
34. As a community member, I want each Calendar Event to indicate whether it awards ranking points and link directly to its Ranking stage or Schedule when present, so that I can navigate seamlessly between calendar, schedule and standings.

#### Featured Calendar Event on Inicio (target behavior for #216)

- **Selection:** An authorized Calendar organizer can feature one Event per School and active School year or clear the choice. Only published, ongoing or upcoming Events visible to the viewer in that School and year qualify. A valid choice takes precedence. Clearing it, ending, cancellation, removal or loss of visibility restores automatic selection for that viewer without exposing restricted details.
- **Automatic order:** Prefer the ongoing Event that started most recently; otherwise choose the next to start. Break equal starts by title, then ID. Use Tucumán local time. Without an end time, an Event remains eligible through its last day.
- **Presentation:** Update the illustration, background accents, title, date, time, venue and action together. Use original, locally bundled category vectors: books for `Feria del libro`, generic sports art for `Deportiva` unless the organizer selects the optional `Fútbol` sport (pitch and ball), and neutral School art for an unknown category. Keep the logo, typography, navigation, permissions and shortcut positions unchanged.
- **Action:** `Ver fixture` opens the Event's Schedule only if it exists and the viewer can see it. Otherwise `Ver calendario` opens the Calendar. With no eligible Event, show neutral School art and `Ver calendario` without stale dates or invented activities. Keep essential information readable without artwork or color cues and actions keyboard-accessible on mobile and desktop in both themes.

### Event schedules (Semana del Estudiante and other events)

35. As an Officer, I want to enable a Schedule on any Calendar Event (single-day or multi-day, such as the Semana del Estudiante or school anniversary), so that the schedule capability works for every major event without special-casing one name.
36. As an Officer, I want to create Schedule blocks organized by day, start time, optional end time and optional shift (`Mañana` / `Tarde`), so that students can browse the day's timeline cleanly.
37. As an Officer, I want each Schedule block to specify its title/Discipline (optionally linked to a Ranking stage and Discipline), participating Courses (a 1 vs 1 matchup, a chosen subset of Courses, or `"Todos los cursos"`), physical space (free text with autocomplete suggestions from spaces previously used in the School), status (`Programado`, `En curso`, `Finalizado`, `Reprogramado`) and optional points at stake, so that every competition card is self-explanatory.
38. As an Officer running the Semana del Estudiante from my phone, I want to update a block's status, time or physical space in place and attach a short visible note (such as `"Movido al salón por lluvia"`), so that unexpected delays or weather changes are communicated in seconds.
39. As an Officer, when I mark a Schedule block as `Finalizado`, I want a quick `"Cargar puntos"` shortcut that prefills the linked Ranking stage, Discipline and participating Courses into the Point entry form, so that I can confirm and record the immutable points quickly without auto-crediting unverified scores.
40. As a community member on the public portal, I want to browse an Event's Schedule day by day (and optionally by shift), see each block's status badge, matchup/participants, space, points at stake and any rescheduling note, and tap an `"Actualizar"` button to fetch the latest state over lightweight HTTP, so that I can follow the event live on any phone.

### Event tagging and accountability reports in Finances

41. As an Officer, I want to optionally tag a new Fund Entry with any Calendar Event of the School even when that Event has no Event budget, so that income and expenses from smaller events can be tracked without creating a budget first.
42. As an Officer, when I tag a Fund Entry with a Calendar Event that does have an Event budget, I want choosing a Heading to be optional, so that I can cross-check against budgeted lines when relevant without being blocked when an expense does not map to a specific Heading.
43. As an Officer, I want existing Fund Entries linked to Event budgets and Headings to remain valid and preserved after unifying Event budgets under Calendar Events, so that no historical financial data is lost.
44. As an auditor of the Fund, I want Event tags on Fund Entries to obey the same strict append-only immutability as Category and amount (corrected only via a Reversal plus a new Entry), so that the financial ledger's integrity is never weakened.
45. As an Officer, I want to filter the on-demand Fund report by a specific Calendar Event (and by School year / date range), seeing its income, expenses and net balance, so that I can present event results to school authorities and delegates.
46. As an Officer, I want newly published Financial accountability reports to include a per-Event breakdown of income, expenses and net balance in their frozen snapshot, so that accountability per event is permanently preserved.
47. As an Officer, I want a configurable visibility switch (at School level and/or per published Financial accountability report) to decide whether published Financial accountability reports appear on the public School portal or remain restricted to the authenticated panel, so that each School controls its public transparency policy.
48. As a community member on the public portal of a School that enabled public accountability, I want to view the published Financial accountability summary (including per-Event totals) without seeing any Roster member names or the publishing Officer's personal name, so that financial transparency coexists with minor privacy.

## Implementation Decisions

### Domain & schema evolution

- **Organizations slug:** Add a unique, URL-safe, lowercase `slug` column to the platform-level organizations table (nullable until assigned, or set by the Platform admin) to resolve public School portal requests.
- **School years:** New tenant-scoped `school_years` entity with `year` / `name`, `status` (`active` | `closed`), optional `closed_at`, and snapshot of champion Course ID(s) recorded at close time. Enforced with PostgreSQL Row-Level Security (`app.tenant_id`). Closing a School year rejects subsequent mutations to its Courses, Ranking stages, Disciplines, Point entries, Calendar Events and Schedules.
- **Inter-course ranking:** New tenant-scoped tables under RLS:
  - `courses` (per School year, independent of `roster_members`: name, optional color/badge, `archived_at`).
  - `ranking_stages` (per School year: name, sort order, optional `event_id` link).
  - `ranking_disciplines` (per Ranking stage: name, optional description).
  - `point_entries` (append-only — `ce_app` granted `SELECT, INSERT` only, matching `finance_entries`: `school_year_id`, `stage_id`, optional `discipline_id`, `course_id`, signed non-zero integer `points`, `occurred_on` date, `reason`, optional `detail`, `recorded_by` user ID, `recorded_by_name`, `reverses_entry_id` with unique partial index preventing double reversal, `created_at`).
- **Unified Calendar Events and Schedules (ADR 0009):**
  - New tenant-scoped `events` table under RLS belonging to a School year: title, `starts_on`, `ends_on`, optional start/end time, optional location, description, fixed `category` check constraint (`deportiva`, `cultural`, `solidaria`, `institucional`, `recreativa`), `awards_points` boolean, `status` (`draft`, `published`, `cancelled`), optional `cancellation_reason`, `schedule_enabled` boolean.
  - Link `event_budgets` to `events` via a composite tenant-safe foreign key (`event_id`). Migration backfills a corresponding Calendar Event for any pre-existing `event_budgets` rows so existing budgets and linked Fund Entries keep working seamlessly.
  - New tenant-scoped `schedule_blocks` table under RLS belonging to an Event: `day`, `start_time`, optional `end_time`, optional `shift` (`morning` | `afternoon`), title, optional `stage_id` and `discipline_id`, `participant_mode` (`all` | `courses`), participating Course IDs (junction table or validated tenant-scoped references), `space` free text, `status` (`scheduled` | `in_progress` | `finished` | `rescheduled`), optional `points_at_stake`, optional `status_note`.
- **Finances extension (ADR 0009):**
  - Evolve `finance_entries` so an Entry carries an optional `event_id` (referencing `events` with composite FK and `ON DELETE RESTRICT`) and an optional `heading_id` (referencing `contact_headings` with composite FK and `ON DELETE RESTRICT`).
  - Relax the old constraint that forced `(event_budget_id IS NULL) = (heading_id IS NULL)`: now `event_id` may be set without `heading_id`, while `heading_id` requires an `event_id` whose Event has an Event budget. `finance_entries` keeps `SELECT, INSERT` grants only (strict append-only).
  - Extend on-demand Fund report queries to accept an optional `event_id` filter returning income, expenses and net balance for that Event.
  - Extend `finance_accountability_reports` frozen JSON snapshot to include per-Event totals (Event ID, Event title at publication, income, expenses, net balance) and add a `public_visible` boolean (plus a School-level setting for public accountability visibility) so Schools control public exposure without mutating existing published report payloads.

### Authorization & public access boundaries

- **Shared Officer check & School admin fallback:** All authenticated writes in the four new modules reuse the shared Officer authorization check (ADR 0007, publishing any due Election before deciding) plus mandatory 2FA (ADR 0001 / ADR 0002). School admins are permitted to manage Courses at any time and to manage the four modules as a fallback whenever the School has no active Board (zero current Officers).
- **Public tenant resolution (ADR 0008):** Public endpoints live under a dedicated unauthenticated namespace keyed by School `slug`. The handler looks up the School ID from the platform-level organizations table by `slug`, opens a tenant-scoped transaction setting `app.tenant_id`, and runs read-only queries under RLS.
- **Strict public DTO boundary:** Public serializers are distinct types from authenticated admin serializers and structurally exclude `recorded_by`, `recorded_by_name`, `published_by`, `published_by_name` and any Roster fields. Draft Events and un-enabled Financial accountability reports are filtered out at the query level.

### API contracts

- **Platform admin:** Configure/update School `slug`.
- **Authenticated management (2FA required):**
  - School years: list, create, close (computes and freezes champion Course(s)).
  - Courses: list, create, update, archive/unarchive within an active School year.
  - Ranking: CRUD for stages and disciplines; `POST` for Point entries and Point reversals; `GET` leaderboard and full audit ledger (including responsible person).
  - Calendar: list (all statuses), create (defaults to `draft`), update, publish, cancel (with optional reason).
  - Schedules: enable/disable on an Event; list/create/update/delete Schedule blocks; quick status/reschedule patch; endpoint returning distinct previously used `space` strings for autocomplete suggestions.
  - Finances extension: `POST /finance/entries` accepts optional `event_id` and optional `heading_id`; `GET /finance/report` accepts optional `event_id`; `POST /finance/accountability-reports` snapshots per-Event totals and supports public visibility toggle (plus School-level public accountability setting).
- **Public School portal (no auth, read-only, keyed by `slug`):**
  - School portal overview & School year list (active + closed years).
  - Ranking leaderboard (with tied rank numbers, active courses, negative totals allowed) and Course point breakdown (without responsible person names).
  - Calendar Events (published and cancelled only; never drafts) with category filter.
  - Event Schedule (day-by-day blocks with status, participants, space, points at stake and rescheduling note) fetched via lightweight HTTP.
  - Published Financial accountability reports (only when enabled by the School and report; without personal names).

### Web UI

- **Public School portal (`/escuela/:slug`):** Lightweight, mobile-first navigation (Ranking, Calendario, Cronogramas, and Rendición when enabled) with a School year switcher for historical archives. All UI copy in Rioplatense Spanish (`voseo`). Schedule view includes a prominent `"Actualizar"` button for lightweight HTTP refresh without WebSockets.
- **Authenticated panel:**
  - Dedicated management views for School years, Courses, Ranking (stages, disciplines, immutable Point entry & Reversal forms, audit log), Calendar Events (draft/publish/cancel) and Schedules (mobile-first quick status & reschedule sheet).
  - Marking a Schedule block as `Finalizado` surfaces a `"Cargar puntos"` action that opens the Point entry form prefilled with the block's Stage, Discipline and participating Courses for explicit confirmation.
  - Existing Finance entry form adds the optional Calendar Event selector (and optional Heading selector when the chosen Event has a budget), and Fund report adds the Event filter. Existing Elections and Formal notes screens remain untouched.

## Testing Decisions

A good test asserts external behavior only through the public interface (HTTP status, error codes, response payloads, and observable state after subsequent reads), never asserting private internals when a public read proves the invariant. One test per rule, against real PostgreSQL with `-race`.

Agreed testing seams (reusing the codebase's existing highest-level seams, with zero new seams):

1. **HTTP handlers against real PostgreSQL (testcontainers + `-race`) — primary backend seam.** Prior art: the existing finance, accountability, event budget, contacts and board handover HTTP integration test suites. Coverage:
   - **Public portal & tenant isolation (ADR 0008):** slug resolution returns only that School's data; unknown slug returns 404; draft Events never appear publicly; public Ranking, Point breakdown, Schedule and Financial accountability responses contain zero personal names (`recorded_by_name`, `published_by_name`, Roster names/DNIs).
   - **Roles, 2FA & handover (ADR 0002 / 0007):** Officer with 2FA succeeds; Officer without 2FA gets `mfa_required`; outgoing Officer after Election `ends_at` gets `forbidden` and writes nothing; School admin manages Courses and acts as fallback when no Board exists; Student without privileged role gets `forbidden`.
   - **Ranking & School year closing:** append-only Point entries and Reversals (no double reversal); negative cumulative totals preserved; tied Courses share rank (`1, 1, 3`); archived Courses disappear from active leaderboard while keeping breakdown history; closing a School year records champion(s) and rejects further mutations to that year's Courses, Ranking, Calendar and Schedules.
   - **Calendar & Schedule:** `draft → published → cancelled` lifecycle; cancelled Event stays visible publicly with reason; Schedule blocks support 1 vs 1, subset and `"Todos los cursos"`; space autocomplete returns only that School's spaces; in-place rescheduling updates time/space/note.
   - **Finances unification (ADR 0009):** Entry tagged to Calendar Event without budget or Heading succeeds; Entry tagged to budgeted Event with optional Heading succeeds (with and without Heading); Entry with Heading but no budgeted Event is rejected; existing budgeted Entries survive migration; Entry Event tag remains immutable; Fund report filters accurately by Event; published Financial accountability report freezes per-Event totals and respects the public visibility switch.

2. **Vitest screen tests in `web/` — frontend seam.** Prior art: existing finance, accountability report, budget actual and forbidden-refresh screen tests (mocking the HTTP client at the boundary). Coverage:
   - **Public School portal:** leaderboard rendering with ties, negative scores and expandable breakdown without PII; Calendar with category filter, cancelled badge and School year archive switcher; Schedule day-by-day view with `"Actualizar"` refresh trigger; conditional Rendición tab when enabled.
   - **Authenticated panel:** Course create/archive; Point entry & Reversal flow; Calendar draft/publish/cancel; mobile-first Schedule quick-reschedule and `"Cargar puntos"` shortcut prefilling Stage, Discipline and Courses upon `Finalizado`; Finance entry form with Event selector and optional Heading.

## Out of Scope

- Modifying the core logic of Elections, Formal notes or the append-only core of Finances.
- Linking Courses to Roster members or tracking individual student participation/attendance.
- WebSockets, SSE, push notifications or offline sync for live schedules.
- Automatic point crediting when a Schedule block finishes without explicit Officer confirmation.
- Editing or deleting Point entries or retroactively changing Event tags on existing Fund Entries.
- Automatic tiebreakers for equal Course scores.
- Custom per-School Calendar Event categories (categories are fixed in this version).
- Municipal-level aggregation across Schools (future vertical).

## Further Notes

- **One-way doors / `riesgo` paths:** This spec introduces public unauthenticated tenant resolution (`organizations.slug`, ADR 0008), new migrations under RLS, changes to `finance_entries` and `event_budgets` foreign keys (ADR 0009), authorization checks across new modules, and OpenAPI contract changes. Implementation tickets touching those paths require `risk` review per repo policy.
- **Backfill of existing Event budgets:** The migration unifying `event_budgets` under `events` must backfill a School year and Calendar Event for any existing `event_budgets` rows in production/dev databases (marking them `draft` so previously internal budgets do not suddenly appear on a public School portal unannounced).
- **Ticket slicing hint (for `/to-tickets`):** This spec naturally splits into vertical, independently shippable slices: (1) School slug + public portal foundation + School years lifecycle, (2) Unified Calendar Events + Finance Event tagging/reporting & `event_budgets` unification, (3) Inter-course Ranking (Courses, Stages, Disciplines, append-only Point entries & public leaderboard), (4) Event Schedules + mobile-first rescheduling + `"Cargar puntos"` shortcut, and (5) Public Financial accountability visibility & year-end archive views.
