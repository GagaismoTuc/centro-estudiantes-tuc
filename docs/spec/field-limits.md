# Spec — Declared field limits for contacts, headings, categories, budgets and entries

Status: accepted · Date: 2026-11-28 · Umbrella: #30 · Issue: #136
ADRs that apply: ADR 0001 (OpenAPI-first contract, `goose` migrations, real PostgreSQL in tests, RLS), ADR 0005 (the Contact fields shared through the Shared directory).

## Problem Statement

An Officer filling in the Contact directory, the Fund's Categories or an Event budget gets no clear guidance on how long a field may be or what a phone number has to look like. In the guided test of 2026-11-20 the Contact directory stored the phones "abc" and "12"; a Contact with 5000 characters of notes failed with the generic "No pudimos procesar el pedido…" instead of an error on the field, because every JSON body shares one 4 KiB cap that answers 400; a Category of 318 characters was accepted and made the Fund screen 2977 px wide at 360 px; and "Fotografía" and "fotografia" lived side by side as two Headings, because uniqueness ignores case but not accents. The Officer cannot tell what went wrong, and the lists fill with near-duplicates that split reports and Budget lines.

## Solution

Every free-text field the Officer types in these screens has a declared maximum, shown next to the field before the Officer types. A value over the maximum is rejected with an error on that field that says the maximum. A phone is accepted when it has 6 to 15 digits and no letters, and is kept exactly as typed. Two Headings, or two Categories, whose names differ only in accents, case or surrounding spaces are the same name, so the second one is rejected as a duplicate. A request that is too large as a whole is answered as too large, not as a broken request. A long Category name wraps instead of widening the screen. The Contact form field that today says "Notas" says "Observaciones", so it is not confused with the Notes module.

## User Stories

1. As an Officer, I want the Contact name to accept up to 120 characters, so that real business names fit.
2. As an Officer, I want a Contact name of 121 characters to be rejected with an error on the name field, so that I know which field to shorten.
3. As an Officer, I want the Contact zone to accept up to 120 characters, so that a city and neighbourhood fit.
4. As an Officer, I want a zone over 120 characters to be rejected on the zone field, so that the directory stays readable.
5. As an Officer, I want the Contact phone to accept up to 30 characters, so that a number with a prefix and separators fits.
6. As an Officer, I want a phone over 30 characters to be rejected on the phone field, so that nothing unbounded is stored.
7. As an Officer, I want the Contact "Observaciones" to accept up to 2000 characters, so that I can note how a provider works.
8. As an Officer, I want "Observaciones" of 5000 characters to be rejected with a 422 on the field "notes" and the maximum visible, so that I am not shown a generic failure.
9. As an Officer, I want a Heading name to accept up to 60 characters, so that Headings stay short labels.
10. As an Officer, I want a Heading name over 60 characters to be rejected on the name field, both when creating and when renaming.
11. As an Officer, I want a Category name to accept up to 60 characters, so that the Fund screen and reports stay readable.
12. As an Officer, I want a Category of 318 characters to be rejected with a 422, both when creating and when renaming, so that the Fund screen never breaks.
13. As an Officer, I want an Event budget name to accept up to 120 characters, and a longer one to be rejected on the name field.
14. As an Officer, I want a Budget line description to accept up to 200 characters, and a longer one to be rejected on the description field.
15. As an Officer, I want the Entry description to keep its maximum of 500 characters and its `description_too_long` error, so that recording Entries works as it does today.
16. As an Officer, I want each of these fields to show its maximum before I type, so that I do not discover it only through an error.
17. As an Officer, I want the error on a field to say its maximum in Spanish, so that I know how much to cut.
18. As an Officer, I want the screen to move focus to the invalid field and mark it invalid, so that I find it with a screen reader or on a phone (CS-9).
19. As an Officer, I want a value at exactly the maximum to be accepted, so that the limit means what it says.
20. As an Officer, I want accented letters and "ñ" to count as one character each, so that Spanish text is not penalised.
21. As an Officer, I want a phone such as "+54 381 555-1234" to be accepted (201), so that I can type it the way it is written.
22. As an Officer, I want the phone "abc" to be rejected with 422 `invalid_phone`, so that letters are never stored as a phone.
23. As an Officer, I want the phone "12" to be rejected with 422 `invalid_phone`, so that an incomplete number is not stored.
24. As an Officer, I want a phone to count only digits, ignoring spaces, dashes, dots and parentheses, so that "(0381) 555.1234" is judged by its digits.
25. As an Officer, I want a single leading "+" to be allowed, so that international numbers fit.
26. As an Officer, I want a phone with more than 15 digits to be rejected with `invalid_phone`, so that two numbers pasted together are caught.
27. As an Officer, I want any number of 6 to 15 digits accepted, not only Argentine ones, so that providers from other provinces or countries fit.
28. As an Officer, I want the phone stored exactly as I typed it (only trimmed), so that the directory shows it the way I wrote it.
29. As an Officer, I want the same phone rules when I edit a Contact as when I create one.
30. As an Officer, I want "Fotografía" and "fotografia" to be the same Heading, so that I cannot create a second one by mistake.
31. As an Officer, I want "Útiles" and "utiles" to be the same Category, so that the Fund's reports are not split.
32. As an Officer, I want names that differ only in case or surrounding spaces to be the same, as today, so that nothing that is rejected today becomes accepted.
33. As an Officer, I want creating or renaming a Heading to a name that matches another one ignoring accents, case and spaces to answer 409 `heading_exists`, so that I learn the Heading already exists.
34. As an Officer, I want creating or renaming a Category to such a name to answer 409 `category_exists`, so that I learn the Category already exists.
35. As an Officer, I want a Heading or Category to keep the spelling I typed, accents included, so that the comparison never rewrites what I see.
36. As an Officer, I want a rejected request to leave every stored Contact, Heading, Category, Event budget, Budget line and Entry unchanged, so that a failed save never half-writes.
37. As an Officer, I want a request with every field at its maximum to be accepted, so that the whole-body limit never rejects a valid form.
38. As an Officer, I want a request body above its endpoint's cap to answer 413 `body_too_large`, so that the screen can say the request was too large instead of "No pudimos procesar el pedido…".
39. As an Officer on a 360 px phone, I want a long Category name to wrap, so that the Fund screen has no horizontal scroll.
40. As an Officer, I want the Contact form field relabelled "Observaciones", so that it is not confused with the Notes module ("Notas").
41. As an Officer, I want the Contact directory to keep showing my existing observaciones after the relabel, so that nothing is lost.
42. As a School admin or Veedor reading the Contact directory, I want the same Contacts as before, so that the limits change what can be written, not what I can read.
43. As a School admin, Veedor or Student, I want these write endpoints to keep answering 403 to me as today, so that the limits change no permission.
44. As an Officer without a verified second factor, I want these write endpoints to keep answering 403 `mfa_required` before any length check, so that validation never leaks past authorization.
45. As an Officer of another School, I want these limits and uniqueness to apply only within my own Student center, so that a Heading named "Fotografía" elsewhere never blocks mine.
46. As the owner, I want the uniqueness migration to stop with a clear message when it finds duplicates, instead of merging them, so that no Heading or Category is silently combined.
47. As the owner, I want the uniqueness migration to have a working Down, so that it can be rolled back as every migration in the repo (CS-7).
48. As a web developer, I want every maximum declared with `maxLength` in the OpenAPI contract, so that the client and the server read the same limits (CS-1).
49. As a web developer, I want the new error codes listed in the contract and mapped to Spanish text in the client, so that the UI never matches English text (CS-3).
50. As an Officer, I want a Contact shared to the Shared directory to carry name, phone and zone within these same limits, so that other Schools see readable data (ADR 0005).
51. As an Officer, I want Category uniqueness to stay per direction, so that "Útiles" as an expense Category and "utiles" as an income Category may coexist, while "Útiles" and "utiles" in the same direction collide with 409 `category_exists`.

## Implementation Decisions

**Limits (characters counted as Unicode code points after trimming, as the Entry description does today).**

| Field | Maximum | Error code |
|---|---|---|
| Contact name | 120 | `name_too_long` |
| Contact zone | 120 | `zone_too_long` |
| Contact phone | 30 | `phone_too_long` |
| Contact notes ("Observaciones") | 2000 | `notes_too_long` |
| Heading name | 60 | `name_too_long` |
| Category name | 60 | `name_too_long` |
| Event budget name | 120 | `name_too_long` |
| Budget line description | 200 | `description_too_long` |
| Entry description | 500 (unchanged) | `description_too_long` (unchanged) |

**Error shape.** Field errors answer 422 in the existing shape `{"error": "<code>"}`; codes follow `<field>_too_long`, plus `invalid_phone`. No new error envelope or per-field list is introduced. Duplicate names keep 409 `heading_exists` and 409 `category_exists`.

**Phone rule.** A phone is valid when, after removing spaces, dashes, dots and parentheses, it is an optional single leading `+` followed by 6 to 15 digits; letters are rejected. Decided examples: "abc" → 422 `invalid_phone`; "12" → 422 `invalid_phone`; "+54 381 555-1234" → 201. The stored value is the trimmed text as typed; no normalization is stored.

**Contract (OpenAPI first, CS-1).** Every field above gets `maxLength` in its request schemas: create and update Contact, the Heading name request, new and rename Category, the Event budget input, the Budget line input and the new Entry (500, matching today's behaviour). Each affected operation lists its new 422 codes in its enum or description, a 409 where it already exists, and a 413 `body_too_large` response. The generated server interface and web client types are regenerated.

**Body cap per endpoint.** Today one strict JSON decoder caps every JSON body at 4 KiB and answers 400 `bad_request` on overflow. Each endpoint in scope gets a cap sized so that a request with every field at its maximum, in multi-byte characters, fits; a body above its cap answers 413 `body_too_large` instead of 400. Malformed JSON, unknown fields and trailing data keep answering 400 `bad_request`. The exact byte value of each cap is left to the ticket.

**Validation order.** Authorization and the second-factor check run before any length or phone validation, as today; nothing is read or written on a rejected request, and the whole write runs in its existing single transaction under `db.WithTenant`.

**Uniqueness of Headings and Categories (one-way door).** Names compare ignoring accents, case and surrounding spaces. Headings stay unique per Student center; Categories stay unique per Student center and per direction (income or expense), as today: "Útiles" as an expense and "utiles" as an income may coexist, while "Útiles" and "utiles" in the same direction collide. A new migration replaces the unique index of Headings (today on lower-cased name) and of Categories (today on lower-cased trimmed name per direction) with the accent-insensitive form. Before building the new index, the migration looks for names that collide under the new rule; if any exist it stops with a clear message and merges nothing; the exact wording of the message is left to the ticket. Its Down restores the previous indexes. Whether the comparison uses PostgreSQL `unaccent` or a column normalized in Go is left to the ticket. The stored name keeps the Officer's spelling. Prior art for accent folding exists in the Shared directory's zone search.

**Modules modified.** The contacts store (create, update, Heading create and rename), the finance categories store (add and rename) and the Entry validation (unchanged limit, declared in the contract), the budgets store (Event budget create and edit, Budget line create and edit), the HTTP handlers that decode these bodies and map store errors to codes, the strict JSON decoder (per-endpoint cap and 413), the migrations, and the OpenAPI contract.

**Web.** The Contacts, Contact Headings, Finance Categories, Event budgets and Finance (Entry) screens show each field's maximum as a hint and set the input's maximum length; the client maps `name_too_long`, `zone_too_long`, `phone_too_long`, `notes_too_long`, `description_too_long`, `invalid_phone` and the JSON `body_too_large` to Spanish text on the matching field, with `aria-invalid`, `aria-describedby` and focus on the first invalid field (CS-9, CS-10). The Contact form label "Notas" becomes "Observaciones"; the API field stays `notes`. A Category name wraps wherever it is shown on the Fund screen, so at 360 px there is no horizontal scroll (CS-11).

## Testing Decisions

A good test checks external behaviour through the public interface only: it sends a real HTTP request and asserts the status, the exact error code, and, for every rejected input, that the stored Contacts, Headings, Categories, Event budgets, Budget lines and Entries are unchanged when read back through the API. Each limit is tested at its maximum (accepted) and at maximum plus one (rejected), using multi-byte characters so that characters, not bytes, are counted. No test reads internal storage or private helpers.

- **HTTP handlers against real PostgreSQL (testcontainers), the main seam.** One test per rule: each field cap and its code; the three phone examples plus the separator, leading "+" and over-15-digit cases; "Fotografía"/"fotografia" → 409 `heading_exists` on create and rename; "Útiles"/"utiles" → 409 `category_exists` on create and rename in the same direction; "Útiles" as expense and "utiles" as income → both 201; a body with every field at its maximum → 201; a body over the cap → 413 `body_too_large`; malformed JSON still → 400 `bad_request`; an Officer without a second factor still → 403 `mfa_required` with an over-long field; another School's Heading of the same name does not block. Preservation: the Entry description at 500 and 501 behaves as today. Prior art: the contacts handler tests, the Heading CRUD validation and reserved-Heading test, the category management tests, the Entry description tests and the roster CSV import test that answers 413 `body_too_large`.
- **Migration.** Prior art exists for migration tests that apply a migration and roll it back with a pinned target on a real database. The new migration is tested that way, plus one case seeding two Headings (and two Categories) that collide only by accent, asserting the migration fails with the clear message and leaves both rows intact.
- **Vitest screen tests in web.** Each screen shows each field's maximum; a 422 `<field>_too_long` or `invalid_phone` marks the matching field invalid, shows the Spanish message with the maximum and moves focus to it; a 413 shows its message; the Contact form shows "Observaciones". Prior art: the contacts, finance and event-budgets screen tests.
- **Browser check at 360 px** by `gentle-ai-verify` (ego-browser): a 60-character Category name on the Fund screen leaves no horizontal scroll, light and dark (CS-11).

## Out of Scope

- Limits on any field not listed in the table (Reference price description, Due name, Exemption reasons, Election fields, Roster names, emails), which keep their current rules.
- Normalizing or reformatting stored phones, or validating Argentine area codes.
- Merging existing duplicate Headings or Categories.
- Changing which Contact fields are shared through the Shared directory (ADR 0005).
- Renaming the API field `notes`.
- The Notes module itself (Templates, Note register) and the Board handover (#137), specified separately.

## Further Notes

- **Riesgo paths and one-way door.** The change touches `openapi/openapi.yaml` and `api/migrations/**`. Replacing the unique indexes is a one-way door once real data exists; today there is none. The PR needs RDD or pi review with the `risk` lens (CS-5) and the migration ships with its Down and a test (CS-7). No auth code changes.
- **Left to the ticket:** the exact byte cap of each endpoint; `unaccent` versus a Go-normalized column; which code wins when a phone is both over 30 characters and has a wrong digit count; which code is returned when several fields are invalid at once (the shape carries one code); whether characters other than spaces, dashes, dots and parentheses (for example "/") are rejected or ignored, since Q7 lists the allowed separators and A14 says only digit count and letters are validated; the exact Spanish wording of each hint and message; whether an empty phone stays accepted as today (the field is optional in the contract and the record does not address it).
- **Left to the ticket, shared code:** the strict JSON decoder is shared by every JSON endpoint, and A13 says "each endpoint"; whether endpoints outside this spec (for example the Annulment reason, whose contract documents 4 KiB and `bad_request`) also switch to 413 must be decided there, with their contract descriptions updated if they do.
- **Left to the ticket, Shared directory copy:** copying a shared Contact looks up the receiving School's Heading by lower-cased name; whether that lookup follows the new accent-insensitive rule is not decided.
- **Client message:** `body_too_large` is mapped today to a file message ("El archivo es demasiado grande. El máximo es 1 MB."), used by the roster import; a JSON 413 needs its own wording without breaking that screen.
