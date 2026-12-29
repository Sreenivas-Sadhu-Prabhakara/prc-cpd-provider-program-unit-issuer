# PRC CPD Provider Program & Unit Issuer

A free, single-binary tool for PRC-accredited CPD providers in the Philippines. It drafts each program's accreditation application, takes attendance against the schedule, and issues numbered certificates carrying **only the units PRC approved**. It then prepares the post-activity report and works out its deadlines. Part of **Open MSME**, open-source software for micro and small businesses in India and the Philippines: <https://sreenivas-sadhu-prabhakara.github.io/openmsme/>.

It runs on your own machine, serves its interface from the binary, keeps everything in one local JSON file and makes no outbound network call.

## What it does

- **Application pack, one per CPD Council.**
  - The fields of PRC's program application (Annex C of Res. No. 1948 s. 2025, form CPDD-02).
  - The program of activities, with each topic's duration and resource person.
  - The resource persons and the Annex C checklist of requirements.
  - A list of what is still missing.
  - The last day to file: 30 working days before the first date, counting the holidays you enter.
- **Hours beside units.** The contact time in your topics and schedule sits next to the units you propose. The tool never converts hours into units. When PRC's notice arrives you type the accreditation number and the units it states.
- **Attendance.** A time in and time out per participant per day. Only minutes inside the scheduled times count. A participant qualifies when attended minutes × 100 ≥ scheduled minutes × the required share, in whole minutes. Corrections are appended and supersede the earlier entry.
- **Certificates.** Issued only when every check passes:
  - PRC approved this profession.
  - The provider's accreditation with that council was current through the last day.
  - Every day run was covered by the approval, and no approved day was dropped.
  - The program is over.
  - The attendance rule is confirmed and met.
  - The licence is not registered twice.

  Numbers are `PREFIX-YEAR-00001`, one sequence a year, never reused. Revocation and reissue are new entries; nothing is deleted.
- **Post-activity report.**
  - Deadlines for the attendance upload, the certificates and the completion report.
  - Counts by profession.
  - Who attended but got no certificate, and why.
  - The executive summary and proceedings asked for by the CPDAS completion report.
  - Attendance as CSV in the CPDAS upload columns.

## Who it's for

PRC-accredited CPD providers and small training outfits that run seminars, workshops, conventions and trainings for licensed professionals, without a back office to do the paperwork.

## How this tool could mislead you, and what it does about it

| Risk | What the tool does | Test |
| --- | --- | --- |
| Units on a certificate that PRC never approved: worked out from hours, taken from your proposal, or meant for another profession | Certificates take the approved units of that profession's accreditation, and only when it is approved with a number. Units are copied into the certificate at issue. A later edit is named against the certificates it affects and needs confirming | `TestUnitsComeOnlyFromThePRCApproval`, `TestIssueFlowThroughTheAPI` |
| A certificate for too little attendance | Minutes counted only inside the session window. Exact integer comparison. Issuing is blocked until you confirm the rule, and changing the figure clears the confirmation. A time corrected after issue names the certificate it affects, and whether it is now below the rule, before it is saved; the certificate stays flagged until you revoke or reissue it | `TestAttendanceThresholdIsExactAndCountsOnlyTheSession`, `TestLateAttendanceCorrectionFlagsTheCertificate` |
| A certificate for an activity outside its accreditation | Refuses when the provider's accreditation expired before the last day, a day is not among the approved dates, an approved day was dropped from the schedule, or the program has not ended | `TestScopeOfAccreditationIsEnforced`, `TestDroppedApprovedDayBlocksIssue` |
| One professional typed two ways (`0123456` and `123456`) | Profession plus licence with leading zeros removed is one person, and a second registration is refused. Same-name, different-licence pairs are flagged | `TestSameLicenceTypedTwoWaysIsOnePerson` |
| A certificate or attendance register that can be rewritten | Append-only. Revoke and reissue keep the original. A day with attendance cannot be moved. A late correction gives the same result as one in order | `TestCertificateRegisterIsAppendOnly`, `TestCorrectionOrderDoesNotChangeTheResult` |
| A deadline that looks later than it is | Working days skip the holidays you enter. A loud warning when none are entered. Every period shows its source and whether you confirmed it | `TestWorkingDaysBackFromTheFirstDate`, `TestPostActivityDeadlines`, `TestPackWarnsWhenNoHolidaysAreEntered` |

Typed numbers accept a comma only as a well-formed thousands separator. `1,5` is refused, never read as 15. Every value the tool writes into an input reads back through the same parser (`TestParseHundredthsAcceptsOnlyWellFormedGrouping`, `TestHundredthsRoundTripThroughItsOwnParser`).

## The named rules it implements

All figures live in one file, `internal/cpd/params.go`. Each can be changed in the tool and must be confirmed by you there. Read on 29 December 2026.

| Rule | Figure in the tool | Source | Read |
| --- | --- | --- | --- |
| Program application filed at least 30 working days before the date of offering, through CPDAS | 30 working days | PRC Res. No. 1948 s. 2025, sec. 1(3)–(4), effective 1 March 2025: <https://www.prc.gov.ph/sites/default/files/2025-1948%20%20published%20Revised%20Guidelines%20On%20The%20Processing%20Of%20Applications%20For%20Accreditation_merged.pdf> | 2026-12-29 |
| Activity types: conference, convention, forum, seminar, training, workshop, educational tour; face-to-face or online | list | Res. No. 1948 s. 2025, sec. 3 (same URL) | 2026-12-29 |
| Video-on-demand no longer accepted for program accreditation | not offered | Res. No. 1948 s. 2025, sec. 9 (same URL) | 2026-12-29 |
| Council action: approve, provisionally approve, disapprove | statuses | Res. No. 1948 s. 2025, sec. 4 (same URL) | 2026-12-29 |
| Program application fields and checklist of requirements | the pack | Res. No. 1948 s. 2025, Annex C, form CPDD-02 (same URL) | 2026-12-29 |
| Provider accreditation is per CPD Council; renewal filed within 90 days before expiry | per-profession accreditation | Res. No. 1948 s. 2025, sec. 1(2) and Annex A (same URL) | 2026-12-29 |
| Certificates of attendance issued within 15 working days after the program | 15 working days | PRC Res. No. 1553 s. 2022, effective 14 November 2022: <https://www.pap.ph/file/documents/prc-2022-1553.pdf> | 2026-12-29 |
| Attendance sheet uploaded within 10 calendar days (face-to-face and online) | 10 calendar days | Res. No. 1553 s. 2022 (same URL) | 2026-12-29 |
| Completion report within 30 calendar days | 30 calendar days | Res. No. 1553 s. 2022 (same URL); CPDAS provider manual | 2026-12-29 |
| Change of date or venue without the CPD Council's approval causes revocation | certificate refused for a day not approved | Res. No. 1553 s. 2022 (same URL) | 2026-12-29 |
| Attendance upload columns, profession codes, completion report fields | `AttendanceHeader`, `Professions` | CPDAS provider manual, deck dated 22 March 2024: <https://cpdas.prc.gov.ph/documents/manual.provider.pdf> | 2026-12-29 |
| CPD undertaking accepted for renewal until 31 December 2026 | not handled (a professional's route, not a provider's) | PRC Res. No. 2200 s. 2026: <https://www.prc.gov.ph/sites/default/files/2026-2200%20Extension%20Of%20The%20Acceptance%20Of%20CPD%20Undertaking%20For%20The%20Renewal%20Of%20Professional%20Identification%20Card%20Un%20%281%29.pdf> | 2026-12-22 (catalog law check) |
| Share of the program a participant must attend | **100%, unconfirmed, blocks issuing** | **No published figure found.** Your CPD Council's rule: check current rules and set it | — |
| Hours-to-units table; units each profession needs | **none shipped** | Not confirmed; PRC lists Res. Nos. 2041 s. 2025 and 2165 s. 2026, whose texts this tool did not read | — |

The Continuing Professional Development Act of 2016 (Republic Act No. 10912) is the statute behind all of the above.

## Install and run

```sh
go build -o prc-cpd-provider-program-unit-issuer .
./prc-cpd-provider-program-unit-issuer                     # http://127.0.0.1:8080/
./prc-cpd-provider-program-unit-issuer -addr 127.0.0.1:8137 -data ~/cpd-register.json
go test ./...
```

Go 1.25 or later, standard library only. Start under **Provider**. Then go to **Rules & holidays**: set and confirm the attendance rule and enter the year's holidays. Then create the program.

## Data and privacy

One JSON file (`-data`, default `./prc-cpd-provider-program-unit-issuer-data.json`), written atomically with `0600` permissions. Only the operating-system account that runs the tool can read it, plus anyone with administrator rights on that machine and anyone holding a copy. It holds participants' names and PRC licence numbers. Download file names carry a date only, never a name or a licence number. An empty, cut-off or unreadable data file is refused at start-up, never opened as a new register. There is no outbound network call, no account, no telemetry, and no connection to PRC or CPDAS. There is no login either: the tool answers only on `localhost` or an IP address, and takes changes only as JSON, so a page on another website cannot reach it or change the register through your browser.

## Scope and accuracy: what it does not do

- **It does not file anything.** Applications, attendance and completion reports are filed in CPDAS by you. The pack, certificate and report are **this tool's own working layouts**, not PRC forms. The pack follows Annex C's fields, but the Instructional Design, Financial Plan and resume are on PRC's own templates, which the tool does not have. Check against the current forms in CPDAS.
- **It does not set units.** No hours-to-units table, no proration: a participant gets the approved units or none.
- **It ships no attendance rule and no holidays.** Both are yours to enter. Issuing is blocked until the rule is confirmed.
- **Multi-day uploads.** The attendance CSV is one file per day, with the participant's whole approved units on every day's file. How CPDAS expects units on a multi-day program was not confirmed. CPDAS asks for `.xls`, so open the CSV in a spreadsheet and save it in that format. Keep the licence column as text so leading zeros survive.
- **Not covered:** program evaluation (Res. No. 2041 s. 2025), self-directed and informal learning (Res. No. 2165 s. 2026), monitoring reports, and the CPD undertaking. Use the **Verifiable Skill Certificate Issuer** (MSME-042) if you need certificates anyone can verify offline. Use **Audit-Grade Attendance** (MSME-283) for QR and selfie attendance.
- It does not make any program accredited or any certificate valid. It is not legal advice.

## Licence

MIT. See `LICENSE`.
