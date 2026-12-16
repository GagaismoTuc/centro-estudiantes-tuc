# ADR 0007 — The outgoing Board loses its authority when voting ends

Status: accepted · Date: 2026-11-28

## Context

The result of an Election, and with it the Board handover, is published by the first operation that reads the
result (`api/internal/elections/publish.go`: "there is no background process"). Several modules derive the Officer
role from `officer_positions` without publishing first, so between `ends_at` and that first read the outgoing Board
can still record Entries and publish Financial accountability reports, and the UI contradicts itself (#137, guided
test of 2026-11-20). The owner decided this in the #137 grilling (Q9, Q10, Q11).

## Decision

- The outgoing Board's authority ends at the Election's `ends_at`, whether or not anyone has read the result. An
  operation that needs an Officer after that is decided with the Board that results from the Election; for the
  outgoing Officers that is 403 and nothing is written. What counts is when the operation is made, not the date of
  the Entry (Q10).
- Two mechanisms work together: a background ticker publishes closed Elections periodically (like the
  expired-session cleanup), and one shared Officer check, used by every module, publishes a due Election before it
  decides (Q9). No queue or Redis: PostgreSQL and Go only.
- The outgoing Board publishes its Financial accountability report before voting ends. Afterwards the incoming
  Board can publish one for any period, including the previous Term; former Officers get no grace period (Q11).
- An Election with no winner, or an annulled one, hands nothing over: the outgoing Board stays (ADR 0003).

## Considered Options

- **Publish only on each role check.** Rejected on its own: the first request after `ends_at` pays the count under
  the Election's lock, and the other requests of that School queue behind it.
- **A periodic ticker only.** Rejected on its own: until the next tick the outgoing Board keeps acting on the money.
- **A grace period for the outgoing Board to publish its report.** Rejected (Q11): a special permission over the
  money for someone who is no longer an authority.

## Consequences

- It touches authorization: every Officer check in `api/` moves to the shared check.
- The count under the lock is measured with about 5,000 Ballots in the ticket that implements this.
