# ADR 0006 — Templates belong to the Student center, with generic ones built in

Status: accepted · Date: 2026-11-28

## Context

`docs/spec/mvp.md` (section 2) gives the School admin the job of configuring templates, and section 4.3 lets each
school use its own letterhead through a DOCX template. In the Notas grilling (#30) the owner gave that job to the
Officers, verbatim:

> "opcion a pero podemos dejar modelos genericos armados." (Q1)

This follows ADR 0003: students run their Student center without depending on school bureaucracy.

## Decision

- Officers upload, replace and withdraw the Templates of their Student center, and only Officers issue Notes (Q13).
  The School admin and the Veedor read the Note register and download issued Notes; they never issue them (Q12).
- The platform ships generic Templates without letterhead (Solicitud, Invitación, Informe) built into the binary.
  A Student center uses them as they are or downloads one as the base of its own (Q2).
- The letterhead lives in the Template's header; the School stores no logo or address.
- A Template mixes system fields, which the platform fills (School, Student center, date, number, one per
  Position), with free fields that whoever issues the Note types (Q3).
- Every issued Note keeps its own filled DOCX and a number per Student center and calendar year. Changing or
  withdrawing a Template never changes an issued Note, and the Note register outlives every Term (Q4).

This supersedes "configure ... templates" for School admins in `docs/spec/mvp.md` section 2.

## Considered Options

- **The School admin uploads Templates and Officers use them** (the MVP spec). Rejected by the owner (Q1).
- **Both upload Templates.** Rejected (Q1): two owners for one letterhead.
- **Generate and download without keeping anything.** Rejected (Q4): formal notes are numbered and must be
  traceable.

## Consequences

- Templates are files written by minors and opened by our own DOCX filler and by LibreOffice (Gotenberg), so
  upload and filling need size and zip-bomb limits, and only DOCX is accepted, detected by content.
- The Note register can name minors; the handling rules in `AGENTS.md` apply to its content.
