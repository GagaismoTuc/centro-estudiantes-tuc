# Spec — Notas: Templates, issued Notes and the Note register

Status: accepted · Date: 2026-11-28 · Umbrella: #30
ADRs: 0001 (stack, tenant isolation, two-factor), 0002 (several roles per School), 0003 (Students run the Student center), 0004 (read-only visibility for School admin and Veedor), 0006 (Templates belong to the Student center), 0007 (the outgoing Board loses its authority when voting ends)

## Problem Statement

A Board writes formal letters to School authorities and officials: requests, invitations, reports. Today the platform only shows "Notas" as an upcoming module in the menu and on the home screen, badged "Próximamente". Officers write each letter by hand in Word, copy the letterhead from an old file, keep the numbering in their heads, and lose the trail when the Board changes. Nobody can later prove which Note the Student center sent, with which number, on which date, or who sent it. The School admin and the Veedor, who oversee the Student center, have no way to see what it sent in its name.

## Solution

The Board gets a "Notas" screen. Officers upload the Student center's own Templates (Word documents with its letterhead in the header and `{{campo}}` fields), or use one of three generic Templates the platform ships without letterhead: "Solicitud", "Invitación" and "Informe". To issue a Note, an Officer picks a Template, types the recipient, the subject and any free field the Template asks for; the platform fills the system fields (School, Student center, date, number, the Officers by Position) and stores the filled DOCX in the Note register with the next number of the year, such as "Nota N° 12/2026". Any issued Note can be downloaded again as DOCX or PDF, and never changes. The Note register belongs to the Student center and outlives every Term; the School admin and the Veedor read it and download Notes, but never issue them. Students do not see it.

## User Stories

### Templates

1. As an Officer, I want to upload a Template as a .docx file, so that Notes carry my Student center's letterhead and format.
2. As an Officer, I want the letterhead to come from the Template's header, so that I do not configure a logo or address anywhere else.
3. As an Officer, I want my upload rejected when the file is a .doc, .docm or .odt, so that only Word documents the filler supports are stored.
4. As an Officer, I want the file type detected by its content and not its name, so that a renamed file cannot pass as a Template.
5. As an Officer, I want an upload above 10 MiB rejected with `413 file_too_large` and nothing stored, so that the database holds no oversized files.
6. As an Officer, I want an empty upload rejected with nothing stored, so that a failed browser upload leaves no broken Template.
7. As an Officer, I want an upload whose uncompressed content or entry count exceeds the zip-bomb limits rejected with nothing stored, so that a crafted file cannot exhaust the server.
8. As an Officer, I want an upload with an unclosed repeated row rejected with nothing stored, so that I learn the Template cannot be filled before anyone tries to issue a Note from it.
9. As an Officer, I want to see, after uploading, the fields the platform found, separated into system fields and free fields, so that I can check my Template before using it.
10. As an Officer, I want a field I misspelled (for example `{{fehca}}`) to appear as a free field, so that I notice the typo from the list of found fields.
11. As an Officer, I want to replace a Template with a new file, so that I can fix it without losing its place in the list.
12. As an Officer, I want to withdraw a Template, so that it is no longer offered for new Notes.
13. As an Officer, I want replacing or withdrawing a Template to leave every issued Note unchanged, so that the register keeps what was actually sent.
14. As an Officer, I want my Student center's Templates to stay after the Board changes, so that the next Board keeps using our letterhead.
15. As an Officer, I want Templates of other Schools to be invisible to me and mine invisible to them, so that each letterhead stays private.

### Generic Templates

16. As an Officer, I want the generic Templates "Solicitud", "Invitación" and "Informe" available from day one, so that my Student center can issue Notes before it has its own letterhead.
17. As an Officer, I want to issue a Note straight from a generic Template, so that I do not need to design one.
18. As an Officer, I want to download a generic Template, so that I can add my letterhead in Word and upload it as my own.
19. As an Officer, I want the generic Templates to have no letterhead, so that they never show another School's identity.
20. As an Officer, I want the generic Templates to be the same in every School and not editable or withdrawable by any Student center, so that one center cannot break them for another.

### Fields

21. As an Officer, I want `{{escuela}}` filled with the School's name, so that I never type it.
22. As an Officer, I want `{{centro}}` filled with the Student center's name, so that I never type it.
23. As an Officer, I want `{{centro}}` to read "Centro de Estudiantes de <School name>" while no Student center name is set, so that Notes are correct before anyone configures it.
24. As an Officer, I want `{{fecha}}` filled with the issue date written long, such as "28 de noviembre de 2026", so that the Note reads like a formal letter and its date matches the register.
25. As an Officer, I want the issue date taken in Argentina time, so that a Note issued late at night does not carry tomorrow's date.
26. As an Officer, I want `{{numero}}` filled with the Note's number, so that the document and the register always agree.
27. As an Officer, I want one field per Position (for example `{{presidente}}`) filled with the Officer who holds it when the Note is issued, so that signatures match the current Board.
28. As an Officer of a Board with custom Positions, I want each Position to give a field named from it in lowercase, without accents and with spaces replaced by "_" (for example "Vocal 1" gives `{{vocal_1}}`), so that every signature of my Board can go in a Template.
29. As an Officer, I want the field of a vacant Position filled empty, so that a Note can be issued while a seat is unfilled.
30. As an Officer, I want `{{destinatario}}` and `{{asunto}}` filled with the recipient and subject I typed, so that I type them once for the register and the document.
31. As an Officer, I want every other `{{campo}}` in the Template shown to me as a form input, so that I type only what the Template needs.
32. As an Officer, I want a free field that appears several times in the Template to be asked once, so that I do not type the same value twice.
33. As an Officer, I want a free field to accept up to 2000 characters, so that a long paragraph fits.
34. As an Officer, I want a free field above 2000 characters rejected with 422 and nothing issued, so that limits are clear and no number is spent.
35. As an Officer, I want to leave a free field empty, so that optional parts of a Template can stay blank.
36. As an Officer, I want system fields never offered as inputs, so that nobody can type a fake number or date.

### Student center name

37. As an Officer, I want to set my Student center's name, so that `{{centro}}` shows the name we actually use.
38. As an Officer, I want to change the Student center's name later, so that a new Board can correct or update it.
39. As an Officer, I want an empty name or one above its maximum length rejected with 422 and the stored name unchanged, so that `{{centro}}` never fills with a broken value.
40. As an Officer, I want the Student center's name to stay after the Board changes, so that the next Board does not set it again.
41. As a School admin or Veedor, I want to read the Student center's name but be refused when I try to change it, so that the Student center names itself (ADR 0003).
42. As an outgoing Officer, I want to be refused when I change the name after the voting of the Election that replaces my Board has closed, as for every other Board write (ADR 0007).

### Issuing Notes

43. As an Officer, I want to issue a Note by choosing a Template and typing the recipient, the subject and the free fields, so that the formal letter is produced in one step.
44. As an Officer, I want the recipient and the subject required, so that every register row says to whom and about what the Note was sent.
45. As an Officer, I want an empty recipient or subject rejected with 422 (`recipient_required`, `subject_required`) and nothing issued, so that no number is spent on an incomplete Note.
46. As an Officer, I want a recipient or subject above 200 characters rejected with 422 (`recipient_too_long`, `subject_too_long`) and nothing issued, so that the limit is clear and no number is spent.
47. As an Officer, I want the Note numbered on issue, correlative per Student center and calendar year, starting at 1 each January, so that numbering follows the usual practice for formal notes.
48. As an Officer, I want the calendar year of a Note decided in Argentina time, so that a Note issued on 31 December at 23:30 in Tucumán is numbered in that year and not in the next one.
49. As an Officer, I want a number never reused, so that "Nota N° 12/2026" always means one Note.
50. As two Officers issuing at the same time, we want different numbers, so that two Notes never share one.
51. As an Officer, I want a rejected issue (invalid field, filling failure, a limit exceeded) to store nothing and consume no number, so that the register has no phantom entries.
52. As an Officer, I want the filled DOCX of each Note stored with it, so that downloading it later returns exactly what was issued.
53. As an Officer, I want an issued Note never edited, so that the register is trustworthy.
54. As an Officer, I want the filled document subject to the same zip-bomb limits as uploads, so that filling cannot blow up the server.
55. As an Officer, I want issuing to require my two-factor session, so that a stolen password cannot send Notes in the Student center's name.
56. As an outgoing Officer, I want to be refused (403, nothing written) once the voting of the Election that replaces my Board has closed, even if nobody published the result, so that only the current Board speaks for the Student center (ADR 0007).
57. As an Officer of an Election with no winner or an annulled one, I want to keep issuing Notes, so that the Student center is never left without a voice (ADR 0003).
58. As a member of the Electoral commission who is not an Officer, I want to be refused, so that only the Board issues Notes.

### The Note register

59. As an Officer, I want the Note register to list each Note with its number, date, recipient, subject and who issued it, so that I can find any Note.
60. As an Officer, I want to see the Notes issued by previous Boards, so that the register outlives every Term.
61. As an Officer, I want to download any Note again as DOCX, so that I can print or resend it.
62. As an Officer, I want to download any Note as PDF, generated from its stored DOCX, so that I can send a document that cannot be edited.
63. As an Officer, I want a PDF failure to answer `503 pdf_unavailable` while the DOCX download keeps working, so that the converter being down never blocks me.
64. As a School admin, I want to read the Note register and download Notes as DOCX or PDF, so that I know what the Student center sends in the School's name.
65. As a Veedor, I want the same read-only access as the School admin, so that I can oversee the Student center.
66. As a School admin or Veedor, I want every attempt to issue a Note or manage a Template refused, so that the Student center stays independent (ADR 0003, ADR 0006).
67. As a School admin or Veedor, I want my reads to require my two-factor session, as for every privileged role (ADR 0002).
68. As a Student, I want no access to the Note register or Templates, so that Notes that may name minors stay with the Board and the School.
69. As a person who stops being an Officer, I want to lose access to the register, so that former Boards do not keep reading it.
70. As a user of another School, I want a Note id from this School to answer 404, so that nothing reveals its existence.

### Screen

71. As an Officer, I want "Notas" in the menu and on the home screen as a working module instead of the "Próximamente" placeholder, so that I can reach it.
72. As a Student, I want the "Notas" entry hidden from my menu and home, so that I am not shown a screen I cannot use.
73. As a School admin or Veedor, I want the "Notas" screen to show only the "Registro de notas", the Student center's name and downloads, so that I am not offered actions I cannot do.
74. As an Officer, I want upload, validation and issue errors shown in Spanish next to the field that caused them, announced and focused, so that I can fix them on a phone (CS-9, CS-10).
75. As an Officer, I want each free field to show its maximum of 2000 characters, and the recipient and subject their maximum of 200 and that they are required, so that I know the limits before I submit.
76. As an Officer on a 360 px phone, I want the screen with no horizontal scroll, in light and dark mode, so that I can work from my phone (CS-11).

## Implementation Decisions

**Modules**
- *DOCX filler* (existing, our own library, ADR 0001). Gains: listing the field names of a Template (the same `{{campo}}` parsing it already uses for filling, across Word runs, in the document body, headers and footers); validating a Template as fillable (today it already fails on an unclosed repeated row while filling; that check also runs on upload); zip-bomb limits on reading any DOCX: a cap on total uncompressed size and on entry count, applied to uploads and to filling. Today it has none.
- *PDF converter client* (existing, Gotenberg). Gains a cap on the size of the converter's response; today it reads it unbounded. The accountability and Fund report PDFs share the client and get the cap too.
- *Notes store* (new domain module, same shape as the finance and contacts stores): Templates, issuing, the Note register, numbering, the Student center name. All queries run inside the tenant-scoped transaction helper (CS-5); every write is decided by the shared Officer check of #137 (ADR 0007), which publishes a due Election first. Readers: Officers, School admins and Veedors, each with two-factor (`mfa_required` otherwise), like the Receipt readers. Logs carry only ids, codes and counts, never Note content (CS-8, AGENTS.md: the register can name minors).
- *Generic Templates*: three DOCX files without letterhead, "Solicitud", "Invitación" and "Informe", embedded in the binary like the accountability report template; listed next to the center's own Templates, never stored per tenant, never replaced or withdrawn.
- *HTTP handlers* (new, contract first, CS-1) and *web screen* (new "Notas" screen; the menu and home placeholders move from "upcoming" to a working module).

**System fields** (Spanish names, ADR 0006): `{{escuela}}` the School's name; `{{centro}}` the Student center's name, or "Centro de Estudiantes de <School name>" while none is set; `{{fecha}}` the issue date written long in Spanish, such as "28 de noviembre de 2026"; `{{numero}}` the Note's number; `{{destinatario}}` and `{{asunto}}` the recipient and subject typed on issue; one field per Position of the current Board, named from the Position name in lowercase, without accents and with spaces replaced by "_" ("Vocal 1" gives `{{vocal_1}}`; the four default Positions give `{{presidente}}`, `{{vicepresidente}}`, `{{secretario}}`, `{{tesorero}}`), each filled with the full name of the Officer holding it at issue, or empty when the Position is vacant. Any other name is a free field. Free fields: one input per distinct name, up to 2000 characters, empty allowed.

**Time zone**: the issue date is taken in Argentina time (America/Argentina/Tucuman). It fills `{{fecha}}` and decides the calendar year a Note's number belongs to, so a Note issued on 31 December 2026 at 23:30 Argentina time (already 1 January 2027 in UTC) is numbered in 2026.

**Student center name**: a new setting of the Student center, owned by the Student center and kept across Terms. Unset until an Officer sets it; Officers set and later change it; School admins and Veedors read it; Students do not see it. Writes go through the shared Officer check of #137 (ADR 0007) and require two-factor, like every other Board write.

**Schema** (new migration, RLS per ADR 0001: `tenant_id`, `ENABLE` + `FORCE ROW LEVEL SECURITY`, fail-closed policy, composite foreign keys, a `Down` and a test that applies it, CS-7):
- *Templates* of a Student center: the DOCX bytes in the database with a size check like Receipts (1 to 10485760 bytes), who uploaded it and when, and whether it is withdrawn. The app role gets only the grants the operations need.
- *Student center name*: one optional row per tenant with the name, who last set it and when; the app role gets SELECT, INSERT and UPDATE only. Its maximum length follows #136's `maxLength` rule.
- *Issued Notes*: number, year, issue date, recipient, subject (both required, 1 to 200 characters), who issued it, the filled DOCX bytes, and which Template it came from (an own or a generic one). Unique per tenant on (year, number). The app role gets SELECT and INSERT only, so a Note can never be updated or deleted.
- *Numbering*: the next number per tenant and calendar year is assigned inside the issuing transaction, serialized so concurrent issues get distinct numbers; a rolled-back issue consumes none.

**API contract** (OpenAPI first; paths indicative, final names fixed in the contract-first ticket):
- List Templates (own and generic, with their found fields split into system and free) · upload a Template · replace a Template · withdraw a Template · download a Template (own or generic) as DOCX.
- Issue a Note (Template, recipient, subject, free field values) → `201` with the Note's number, year and register row.
- List the Note register · download a Note as DOCX · download a Note as PDF.
- Read the Student center name (Officers, School admins, Veedors; `null` while unset) · set the Student center name (Officers only). Setting it answers `422 name_required` when empty and `422 name_too_long` above its maximum, and leaves the stored name unchanged.
- Error codes follow the `<field>_required` and `<field>_too_long` convention of #136, with the field as named in the request body: `recipient_required`, `recipient_too_long`, `subject_required`, `subject_too_long`, `name_required`, `name_too_long`.
- Upload and replace: `413 file_too_large` above 10 MiB (read through a body cap, after the Officer and two-factor check, as Receipts do); `415 unsupported_media_type` when the content is not DOCX (including .doc, .docm and .odt); `422 empty_file`; a 4xx with a new stable code when the zip-bomb limits are exceeded or the Template is not fillable. Nothing is written on any of them.
- Issue: `422` in the existing `{"error": code}` shape for a free field above 2000 characters (code following the `<field>_too_long` convention of #136); `422 recipient_required` or `422 subject_required` when either is missing or empty; `422 recipient_too_long` or `422 subject_too_long` above 200 characters, declared as `maxLength: 200` in the contract; nothing is written and no number is used.
- Every write (including setting the Student center name): `403 forbidden` for School admins, Veedors, Students, Electoral commission members who are not Officers and outgoing Officers after `ends_at`; `403 mfa_required` without two-factor. Reads: `403` for Students and non-members. `404 not_found` for an id of another tenant or a non-UUID id.
- PDF download: generated on request from the stored DOCX; `503 pdf_unavailable` when the converter fails, times out or exceeds the response cap; the DOCX download is unaffected.
- Downloads answer `Content-Disposition: attachment` and `X-Content-Type-Options: nosniff`, like Receipts.

## Testing Decisions

A good test checks external behaviour through the public interface only: it asserts every observable effect (status code, error code, body) and, for a rejected request, that stored data is unchanged (no Template row, no Note row, next number unchanged). It never reads internal storage to prove a behaviour the API can show, except to prove that nothing was written.

- **HTTP handlers against real PostgreSQL (testcontainers, `-race`)**, the main seam: upload/replace/withdraw rules, every rejection (size, type by content including a renamed .odt, empty, zip-bomb, unclosed row), issue and numbering (correlative, per calendar year, restart in January, distinct numbers under concurrent issues, no number spent on a rejected issue), the year boundary in Argentina time (with a controlled clock, a Note issued on 31 December 2026 at 23:30 Argentina time is numbered in 2026 and the next one after midnight Argentina time starts 2027 at 1), recipient and subject rules (missing, empty, exactly 200 and 201 characters, each code, nothing written and next number unchanged), system field filling (`{{fecha}}` written long, `{{centro}}` with and without a set name, `{{destinatario}}` and `{{asunto}}`, a custom Position such as "Vocal 1" filling `{{vocal_1}}`, a vacant Position filling empty), the Student center name (set, change, empty and too long rejected with the stored name unchanged, read by School admin and Veedor, writes refused to them, to Students and to the outgoing Board after `ends_at`), register visibility per actor (Officer, School admin, Veedor, Student, commission member, former Officer, another tenant), two-factor, the outgoing Board refused after `ends_at`, and DOCX/PDF downloads with `503 pdf_unavailable` while DOCX still works. Prior art: the contacts handler tests, the board handover tests, the accountability PDF tests and the PDF text extraction helper (to assert the PDF carries the Note's number and filled fields).
- **DOCX filler with real Word-made templates** (ADR 0001): field listing across split runs and in headers, system versus free classification, the unclosed-row rejection, the zip-bomb limits. Prior art: the filler's tests over the Word-generated test template.
- **Vitest screen tests in web**: the menu and home show "Notas" as a working module for Officers, School admins and Veedors and hide it from Students; the read-only view; the Student center name form for Officers and read-only for School admins and Veedors; field errors focused and announced (`document.activeElement`, `aria-invalid`); the 2000-character maximum shown, and the recipient and subject shown as required with their 200-character maximum. Prior art: the accountability reports and contacts screen tests, and the app shell test that today expects the "Próximamente" placeholder.
- A cross-tenant isolation test for each new table (CS-5).

## Out of Scope

- Relabelling the Contact field "Notas" to "Observaciones" (#136, field limits).
- Notes issued by the Electoral commission (later version, Q13).
- Editing, deleting or annulling an issued Note.
- A logo, address or letterhead stored on the School (the letterhead lives in the Template header).
- Template formats other than .docx; a visual Template editor.
- Sending Notes by email or any other channel.
- Student access to the register.

## Further Notes

**Left to the ticket**
- The rendering of `{{numero}}` (for example "12/2026" so that the Template writes "Nota N° {{numero}}").
- The maximum length of the Student center name, under #136's `maxLength` rule.
- What happens when two Positions of one Board give the same field name, or a Position name has characters other than letters, digits and spaces.
- How a Template is named in the list, and the upload body shape (raw bytes like Receipts, or multipart with a name).
- The numeric zip-bomb limits (total uncompressed size, entry count), the converter response cap, and the error codes for exceeding them and for a non-fillable Template.
- Whether closed repeated rows are allowed in a Note Template (they have no data source on issue), and how submitted values for names the Template does not contain are handled.
- Whether School admins and Veedors may list or download Templates (the record grants them the register and Notes only).
- The exact wording of the three generic Templates and of the screen copy; register pagination, year filter and download file names.
- Whether to split the work into several tickets (filler limits, store and API, web).

**Risks and one-way doors**
- New migration (`api/migrations/**`, riesgo): new tenant-owned tables; the no-update/no-delete grant on Notes and the numbering uniqueness are one-way doors once real Notes exist.
- OpenAPI contract (`openapi/openapi.yaml`, riesgo): new public endpoints and error codes.
- Authorization: Notes rely on the shared Officer check of #137. If #137 has not landed when Notas is built, the ticket must not add another separate Officer derivation (ADR 0007).
- Untrusted files written by minors reach our filler and LibreOffice; the zip-bomb and response caps are the only protection against resource exhaustion (ADR 0006).
- The register can name minors: its content never goes to logs, error messages, committed fixtures or published screenshots (AGENTS.md).
