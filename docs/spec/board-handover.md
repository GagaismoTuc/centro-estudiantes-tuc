# Spec — Board handover takes effect when voting ends

Status: accepted · Date: 2026-11-28 · Umbrella: #30 · Issue: #137
ADRs that apply: 0007 (the outgoing Board loses its authority when voting ends), 0003 (Elections are run by students), 0002 (several roles per School), 0001 (stack, tenant isolation, two-factor rules, shutdown), 0004 (who sees Due payers).

## Problem Statement

When an Election's voting ends, the winning List is supposed to become the Board. Today that only happens when someone reads the result: the first operation that reads it publishes it, and "there is no background process". Meanwhile most modules decide who is an Officer on their own, from the current Officer positions, without publishing first. So between `ends_at` and the first read of the result, the outgoing Board can still record Entries in the Fund and publish a Financial accountability report, while other screens already treat it as out of office.

For the people involved this looks like:

- A Student center whose voting closed on Friday evening and whose result nobody opened until Monday kept an outgoing Treasurer able to record expenses all weekend.
- An outgoing Officer opens the Elección screen, sees the button to designate the Electoral commission (`canDesignate: true`), presses it and gets "No tenés permiso para hacer esto.".
- After a forbidden answer the menu keeps showing options the user no longer has, until they reload the page.

## Solution

The outgoing Board's authority ends at the Election's `ends_at`, whether or not anyone has looked at the result. Two mechanisms make this hold:

- A background ticker, every 30 seconds, publishes every Election whose voting has closed, so the handover normally happens within half a minute without anyone reading anything.
- One shared Officer check, used by every module that needs an Officer, publishes a due unpublished Election before it decides. So even in the seconds before the next tick, the decision is made with the Board that results from the Election.

From then on, a write by an outgoing Officer is refused with 403 and nothing is written. The outgoing Board must publish its Financial accountability report before voting closes; afterwards the incoming Board can publish one for any period, including the previous Term. An Election with no winner, or an annulled one, hands nothing over and the outgoing Board stays. `/auth/me` and the Electoral commission screen agree with what the server will allow, and when the server says forbidden the web client reloads the user and the menu updates.

## User Stories

### Handover timing

1. As a Student, I want the winning List to become the Board when voting ends, so that the result of my vote takes effect without anyone having to open the result first.
2. As a Student center, I want the handover to happen within about 30 seconds of `ends_at` even if nobody uses the platform, so that the Board shown everywhere matches the vote.
3. As an incoming Officer, I want to act as an Officer right after voting ends, even if the ticker has not run yet, so that I am not blocked waiting for a background process.
4. As an outgoing Officer, I want my authority to end exactly when voting closes, so that nobody can accuse me of acting after the Students chose someone else.
5. As the School admin, I want the handover to happen once, even if the ticker and a request try to publish the same Election at the same time, so that the Board is never replaced twice nor left half replaced.
6. As the School admin, I want a failure while publishing to leave the Board exactly as it was, so that a server error never leaves the Student center without Officers or with a mixed Board.
7. As a Student center, I want the ticker to publish only Elections whose `ends_at` has passed, so that an Election still in voting is never closed early.
8. As a Student center, I want the ticker to touch only Elections that are due, published nowhere else and not annulled, so that already published or annulled Elections never change.
9. As a School, I want the ticker to publish another School's Election without reading or changing anything of mine, so that tenant isolation still holds.

### Rejecting the outgoing Board

10. As a Student, I want a write by an outgoing Officer after `ends_at` to be refused with 403, so that the Fund is only moved by the Board we elected.
11. As an outgoing Officer, I want `POST /finance/entries` after `ends_at` to answer 403 even when nobody has read the result, so that the rule does not depend on someone opening a screen.
12. As a Student, I want a refused write to leave nothing stored (no Entry, no Receipt, no Due payment), so that the ledger shows only authorized operations.
13. As an auditor of the Fund, I want what counts to be when the operation is recorded, not the date typed on the Entry, so that an outgoing Officer cannot backdate an Entry to before `ends_at`.
14. As an outgoing Officer, I want every Officer-only operation (Entries, Reversals, Categories, Dues, Due payments, Exemptions, Receipts, Financial accountability reports, Contacts, Event budgets, designating the Electoral commission) to follow the same rule, so that no module is a back door.
15. As an outgoing Officer, I want to keep my Student membership and keep voting and reading as a Student after the handover, so that losing the Position does not lock me out of my School (ADR 0002).
16. As an outgoing Officer who is also School admin or Veedor, I want to keep those roles after the handover, so that only the Officer role changes.

### Financial accountability report

17. As an outgoing Board, I want to publish our Financial accountability report before voting closes, so that we account for our Term while we still hold office.
18. As an outgoing Officer, I want an attempt to publish a report after `ends_at` to answer 403 and store nothing, so that there is no special permission over the money for someone who is no longer an authority.
19. As an incoming Board, I want to publish a Financial accountability report for any period, including the whole previous Term, so that the Students get an account even if the outgoing Board did not publish one.
20. As a Student, I want no grace period for former Officers, so that the rule is simple and the same for every School.

### No winner and annulment

21. As a Student center, I want an Election with no winner (a tie or no approved List with votes) to hand nothing over, so that the outgoing Board stays in office (ADR 0003).
22. As a Student center, I want an annulled Election to hand nothing over, so that an Annulment never leaves the center headless.
23. As an outgoing Officer whose Election had no winner or was annulled, I want to keep acting as an Officer after `ends_at`, so that the Student center keeps working until a valid Election.
24. As the School admin, I want the ticker to publish a no-winner Election (ending its commission's mandate) without changing the Board, so that the next Election can be prepared.

### Consistent permissions in the UI

25. As any user, I want `GET /auth/me` to decide my roles with the same shared Officer check as every other module, so that the menu never offers what the server will refuse.
26. As an outgoing Officer, I want `GET /auth/me` after `ends_at` to no longer list me as Officer, even if nobody read the result, so that my menu reflects the handover.
27. As an incoming Officer, I want `GET /auth/me` after `ends_at` to list me as Officer and ask for the second factor if I have not proven it, so that I can start working safely.
28. As an outgoing Officer, I want `GET /electoral-commission` to never answer `canDesignate: true` when `POST` designation would then answer 403, so that I do not see a button I cannot use.
29. As any user, when an operation answers `forbidden`, I want the web client to reload my user (`/auth/me`) and update the menu, so that I stop seeing options I no longer have without reloading the page.
30. As any user, I want that refresh to happen in the shared call path and not per screen, so that every screen behaves the same and no new screen forgets it.
31. As any user, I want the refused operation to still show its usual message ("No tenés permiso para hacer esto."), so that I know why nothing happened.

### Performance and operation

32. As the platform operator, I want to know how long counting about 5,000 Ballots under the Election's lock takes, so that we know how long other requests of that School wait behind the publication.
33. As the platform operator, I want that measurement recorded in the PR of the ticket, so that the decision can be revisited with a number.
34. As the platform operator, I want the ticker to stop cleanly on shutdown within the existing grace period, like the expired-session cleanup, so that a deploy never cuts a publication in half.
35. As the platform operator, I want a failed tick to be logged without personal data and retried on the next tick, so that one error does not stop handovers.
36. As the platform operator, I want no queue, Redis or extra service, so that installs stay PostgreSQL and Go only (ADR 0007).

## Implementation Decisions

### Shared Officer check (modified: auth, finance, contacts, budgets, elections, roster)

- One shared Officer check replaces every separate derivation of the Officer role that exists today: the user's roles behind `/auth/me`, the finance store and its Categories, Dues, Receipts and the report's payer visibility, the Contact directory, Event budgets, and the elections read access (who may designate the Electoral commission).
- Before it decides, the check publishes the School's due unpublished Election, if any (an Election not published, not annulled, whose `ends_at` has passed), in the same transaction as the operation it guards. The decision is then made with the Board that results from that publication.
- The publication reuses the existing publication of an Election (count under the Election's row lock, winner, end of the commission's mandate, handover when a List won). It is not reimplemented: the shared check and the ticker call the same function.
- Order inside a guarded transaction: publish if due, then decide Officer, then the existing two-factor check (`mfa_required`, ADR 0001), then the operation. A refused operation writes nothing.
- Legacy Officer memberships and Officer positions keep their current meaning; the handover already removes both for the outgoing Board.
- Manual Board changes by the School admin keep publishing first, as today.

### Publishing due Elections (new small seam, elections)

- A function that publishes every due Election and returns when done is the seam the ticker calls; tests invoke it directly.
- It publishes each due Election in its own School's transaction, through the tenant isolation of ADR 0001.
- It is idempotent: an Election already published or annulled is skipped; two concurrent publications of the same Election hand over once (the existing row lock).

### Ticker (modified: server startup)

- Runs every 30 seconds and calls the publishing function.
- Wired like the expired-session cleanup: started with the server, stopped by the same background shutdown, within the existing 25 s shutdown budget.
- A failure is logged with ids and counts only (CS-8) and retried at the next tick.

### API contract

- No new endpoints and no new error codes are decided.
- After `ends_at`, an Officer-only operation by an outgoing Officer answers 403 with the existing `{"error": "forbidden"}` and stores nothing. Example: `POST /finance/entries` by the outgoing Officer with `ends_at` past and nobody having read the result → 403, no Entry written.
- `POST /finance/accountability-reports` follows the same rule: the outgoing Board before `ends_at` → 201; the outgoing Board after → 403; the incoming Board after → 201 for any period, including the previous Term.
- `GET /auth/me` reports roles through the shared check, so it may publish a due Election as a side effect, as reading a result already does.
- `GET /electoral-commission` computes `canDesignate` through the shared check, publishing first, so it never answers `canDesignate: true` to someone the designation endpoints would refuse with 403.
- The OpenAPI descriptions of these endpoints are updated to state that a due Election is published before deciding (CS-1).

### Web (modified: shared call path, session)

- When any call answers `forbidden`, the shared call path asks the session to reload `/auth/me`; the menu and role-dependent screens follow the reloaded user. Screens keep showing the existing message for `forbidden`.
- No per-screen refresh logic.

### Schema

- No migration is decided for this issue.

## Testing Decisions

A good test checks external behaviour only, through the public interface: it asserts the status, the error code, and, for a rejected operation, that stored data is unchanged (no Entry, report or row added; the Board as before). It never asserts internal storage directly when a public read can show it. One test per rule (CS-2), with real PostgreSQL and `-race` (CS-7).

Seams agreed with the owner:

1. **HTTP handlers against real PostgreSQL (testcontainers)**, the main seam. Prior art: the board handover tests (winning List becomes the Board, outgoing Officers stay Students, no winner leaves the Board, handover happens once, new Officers need the second factor, handover touches only its School), the Contact directory tests, and the accountability PDF tests with PDF text extraction. Cases:
   - With `ends_at` past and nobody having read the result, the outgoing Officer's `POST /finance/entries` → 403 `forbidden`, and the ledger read afterwards has no new Entry.
   - An Entry dated before `ends_at` but recorded after it by the outgoing Officer → 403, nothing written.
   - The incoming Officer, before any tick, → 201 on `POST /finance/entries` (the shared check publishes).
   - Every Officer-only module named above refuses the outgoing Officer after `ends_at` (one test per module through its endpoint).
   - Financial accountability report: outgoing before `ends_at` → 201; outgoing after → 403 and the report list unchanged; incoming after → 201 for the previous Term's period.
   - No-winner and annulled Elections: the outgoing Officer still gets 201 after `ends_at`; the Board read as the School admin is unchanged.
   - `GET /auth/me` after `ends_at`: the outgoing Officer has no `officer` role; the incoming one has it and its two-factor state.
   - `GET /electoral-commission` never answers `canDesignate: true` to a user whose designation then answers 403 (after `ends_at`, with no prior read).
2. **Publishing function**, invoked directly: publishes a due Election, skips one still in voting, skips published and annulled ones, publishes in two Schools without crossing tenants, and hands over once when run concurrently with a request. The ~5k-Ballot measurement lives here: it times the count under the lock with about 5,000 Ballots and its result goes in the PR (no pass/fail threshold was decided).
3. **Vitest in web**: the shared call path, on a `forbidden` answer, reloads `/auth/me`, and a screen's menu drops the Officer options afterwards; the screen still shows "No tenés permiso para hacer esto.". Prior art: the existing session and screen tests.
The ticker's graceful shutdown is not an agreed seam of its own: it rides the server's existing background shutdown, already covered by the server's graceful-shutdown test; whether that test needs a case for the ticker is left to the ticket. Seam 5 (running a migration on duplicate data) does not apply: no migration is planned.

## Out of Scope

- A grace period for the outgoing Board.
- Queues, Redis or any external scheduler.
- Changing how a result is counted, what a winner is, or how the Ballot box is flushed.
- Changing who may annul an Election or designate the Electoral commission beyond computing it through the shared check.
- Notifying anyone (mail or UI banner) when the handover happens.
- Notes, Templates and field limits (separate specs of #30 and #136).

## Further Notes

- **Riesgo / one-way doors.** This changes authorization in every module (ADR 0007 Consequences) and the contract descriptions in the OpenAPI file; both are `riesgo` paths, so the ticket needs RDD with the `risk` lens or a pi review. No migration is planned; if the ticket finds one is needed, it is also `riesgo`.
- **Left to the ticket: how the ticker finds due Elections across Schools.** Elections are tenant-isolated with RLS and policies fail closed without a tenant (ADR 0001). The record does not decide how the ticker enumerates them; iterating Schools from the platform-level organizations table and publishing each inside its own tenant transaction stays inside ADR 0001, while any new cross-tenant policy would be a new isolation exception needing its own ADR.
- **Left to the ticket: where the shared check lives.** Today the Membership read behind `/auth/me` lives in the auth package, which the elections package already imports; calling the publication from there would create an import cycle. The roster module already receives the publisher by injection; the ticket chooses the shape.
- **Left to the ticket: lock order.** Designating the commission takes the commission lock before publishing; the shared check must keep one lock order across modules to avoid deadlocks, and the publication must work inside the finance report's repeatable-read transaction (a concurrent publication there may raise a serialization error).
- **Left to the ticket: clock skew.** "Due" is decided with the application clock, but the Ballot box flush only runs once the database clock reaches `ends_at`. If the application clock is ahead, the publication returns "not available yet" and the check would decide with the outgoing Board for those seconds. The ticket states which clock defines "after `ends_at`" for authority.
- **Left to the ticket: the ~5k-Ballot measurement's acceptance.** The record asks for the measurement and its result in the PR, not a threshold.
- **Left to the ticket:** whether the web refresh on `forbidden` also applies to `mfa_required` (the record names only forbidden), and how the refresh avoids repeated reloads when several calls fail at once.
- **Side effect to document:** `GET /auth/me` and `GET /electoral-commission` become operations that may write (a publication), as reading a result already is.
- **Contract note:** the record names 403 but no error code; this spec keeps the existing `forbidden` code and adds none.
