# SPCB Consent (CTE/CTO) & Form V / Hazardous-Waste Returns Tracker

A single Go binary that keeps a small Indian factory's pollution-control compliance in one place: the
State Pollution Control Board consents it holds and when they lapse, the Environmental Statement in
**Form V** and the hazardous-waste annual return in **Form 4** that fall due every year, and the
**Form 10** manifest of every consignment of hazardous waste that leaves the gate.

It runs on the owner's own machine, stores everything in one plain JSON file beside it, and
**makes no outbound network connection of any kind**.

Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/) — open-source software for
micro and small businesses in India and the Philippines.

Explainer and worked example: <https://sreenivas-sadhu-prabhakara.github.io/spcb-consent-cte-cto-form/>

---

## What it does

**A consent register.** Every Consent to Establish, Consent to Operate and hazardous-waste
authorisation the unit holds, with the number, the issuing Board, the category as printed on the
order, the validity dates and the conditions. The standing of each is derived from its own dates: in
force, inside a reminder, or **lapsed with the days that have gone by** — never "0 days left", which
is how a lapsed consent gets ignored. A renewal applied for and not granted **cannot improve that
standing**, and the tool says so in those words.

**An append-only manifest register.** Every movement of hazardous waste: a dispatch to an authorised
facility, the facility's acknowledgement coming back, or a consignment rejected and returned. A
consignment split across two lorries is two dispatch lines under one consignment reference. There is
no edit and no delete anywhere — not in the interface, not in the domain package, and not in the API.
A mistake is corrected by a **new line that supersedes the original**, with a reason; both stay in
the file and in every export.

**Quantities that cannot drift.** Every quantity is an exact integer count of thousandths of its own
unit — grams, or millilitres — and is never a `float64` at any point, not even while it is being
parsed. The unit travels inside the value: kilograms and litres are never added together, and every
total is one figure per unit.

**A hash-chained register.** Each entry's SHA-256 covers the previous entry's hash and its own
content, under the canonical form named **on that entry**. Verify re-walks the chain and names the
line that breaks. See [Tamper-evidence: what it proves](#tamper-evidence-what-it-proves) for what
that is and is not.

**A returns calendar.** Form V and Form 4, per financial year, each line naming its deadline, the
parameter the deadline came from, and whether that parameter has been confirmed.

**Three worksheets.** Form V, Form 4 and Form 10, with the figures filled in from the register. They
are worksheets, not filings — see [The three forms](#the-three-forms).

**A document vault and a renewal pack.** The vault holds *references* — a folder, a drawer, a path —
never the papers themselves. The renewal pack lists the operator's own file back to them against the
consent being renewed, so the gaps show up before the application rather than after it.

## Who it's for

Red and Orange category MSME factories in **India** under State Pollution Control Board oversight —
engineering works, foundries, electroplating shops, treatment units — the ones without a compliance
officer, where whoever signs the manifest is also whoever files the return.

## The named rules it implements

| Rule or form | What this tool does with it | Sourcing |
|---|---|---|
| **Water (Prevention and Control of Pollution) Act, 1974**, s. 25 and **Air (Prevention and Control of Pollution) Act, 1981**, s. 21 | Named as the statutes a consent is granted under. The tool records which apply to each consent, as printed on the order. | Statute names only; no section is interpreted. |
| **Rule 14, Environment (Protection) Rules, 1986** — Environmental Statement in Form V, for the financial year ending 31 March, to the State Pollution Control Board on or before 30 September | The Form V due date ships as this, **unconfirmed and blocking**. The Form V worksheet follows the published field list. | Rule text and Form V read from the Delhi Pollution Control Committee's compilation of the Rules as amended, cross-checked against the Government of Puducherry's copy of the form and against the rule text published by MoEF&CC and FAOLEX. **The compilation is current to 2009 and was not swept for later amendments.** |
| **Hazardous and Other Wastes (Management and Transboundary Movement) Rules, 2016** (G.S.R. 395(E), 4 April 2016) — **rule 20(2)** requires the annual return in Form 4; for a generator the deadline is in **rule 6(5)**: on or before the 30th day of June following the financial year | The Form 4 due date ships as this, **unconfirmed and blocking**. The Form 4 worksheet follows the published field list. | Read from the gazette notification, cross-checked against the Government of Puducherry's forms copy. Form 4 was amended by **G.S.R. 798(E) of 12 November 2021** (item 4a inserted; Part A heading now "generators or importers"), applied here from the amending notification. **The 2022 and 2024 amendments were not read.** |
| **Rule 19(1)** of the same Rules — the manifest in Form 10, seven copies, colour-coded | The Form 10 worksheet reproduces the sixteen numbered items. The seven coloured copies are reproduced **from rule 19, labelled as the rule's and not the form's**. | Same two sources. |
| Pollution-control categories **Red, Orange, Green, White** | The names are used as the Boards' own. **No criterion for any of them ships with this tool** — the criteria are the operator's to copy in from the directions in force and from their own consent order. The tool never works out which category a unit falls in. | Names only. |

**Nothing else is asserted.** There is no fee, no penalty, no default consent validity period and no
category criterion anywhere in this repository. Where this build had no source for a figure, the
figure ships empty and the tool says it does not know.

## Parameters: unconfirmed is blocking

Every statutory figure is a parameter the operator owns, and every one ships **unconfirmed**.
Unconfirmed is structurally blocking, not advisory: a return, a worksheet or an alert derived from an
unconfirmed figure is stamped **DRAFT** on its face, names the parameter it is waiting on, and says
why. Confirming is a deliberate act — the operator records who checked it and against what.

| Parameter | Ships as | Why |
|---|---|---|
| `formVDue` | 30 September, with the rule 14 citation | Sourced, but not swept for amendments after 2009. Check and confirm. |
| `form4Due` | 30 June, with the rule 6(5) citation | Sourced, but not swept for amendments after 2021. Check and confirm. |
| `renewalLeadDays` | **empty** | How far ahead of expiry a renewal has to be applied for is set by the rules and by the conditions of the operator's own order. This build has no sourced figure, so it says nothing until one is entered. |
| category criteria | **empty**, all four | See above. |

A due date that falls on a weekend is **named and not moved**: whether a Board accepts a filing on
the next working day is its own practice, which this tool has no source for.

## "No manifest recorded" is not "no waste generated"

On an annual return these are completely different statements, and the second is a declaration to a
regulator.

- *"No manifest has been recorded in this register"* is a fact about the file. It is consistent with
  a unit that generated nothing, and equally consistent with a unit that generated eleven tonnes and
  wrote none of it down. A period with no manifests prints that sentence, in those words, and the
  worksheet is **not** a nil return.
- *"No hazardous waste was generated"* appears only where a person has recorded the declaration,
  naming themselves and the day. It is refused outright for a period whose manifests contradict it,
  and a file carrying both is reported as a contradiction on the face of the return.

The same distinction holds for a consent whose conditions nobody has captured: that is
**"conditions not recorded"**, never "no conditions apply".

## The three forms

The tool prints **worksheets**. Every one of them carries this notice, verbatim, in the interface, in
the CSV export, in the docs and here:

> **WORKSHEET, NOT A FILING AND NOT A FACSIMILE.** The items and their numbering follow the field
> list of the prescribed form as published; the page layout is this tool's own working layout. Check
> it against the form your own State Pollution Control Board currently issues — a Board may ask for
> more on its own copy and the Rules are amended — and transcribe the figures onto that form before
> you file.

The **field lists** are sourced (see the table above). The **layout** is this tool's own. All three
layouts live in exactly one file, [`internal/consent/forms.go`](internal/consent/forms.go); nothing
else in the repository knows what is on any form.

One mismatch is disclosed on every manifest rather than papered over: **item 11 of Form 10 asks for
cubic metres or metric tonnes**, and this register keeps kilograms or litres. It will not convert —
converting a weight to a volume needs a density nobody has recorded. The operator converts item 11
themselves.

## Tamper-evidence: what it proves

**What it proves.** The entries in the file have not been altered, reordered, removed from the middle
or inserted into the middle since this tool wrote them: changing any byte of any entry changes its
hash, and every later entry commits to it. A test proves this by mutating a serialised entry and
checking that verify names the line.

**What it does not prove.** It is not a signature. Anyone holding the file can delete entries from
the *end* and re-walk cleanly, or rewrite the whole file and compute a consistent chain. It says
nothing about whether the quantity typed in was the quantity on the weighbridge, or whether a
facility's authorisation was current.

Each entry stores the canonical form it was hashed under (`omsme-spcb-manifest-entry/1`). An entry
written under a version this build does not know reports **"cannot be verified by this build"** —
never "broken". A register from a later release is unreadable by this one, not forged.

**The consent register is not covered by this.** It is the operator's transcription of certificates
in their own drawer, a typed number has to be correctable, and it has an ordinary edit path. Only the
manifest register carries the guarantee.

## Install and run

Go 1.25 or later. No dependencies outside the standard library.

```sh
git clone https://github.com/Sreenivas-Sadhu-Prabhakara/spcb-consent-cte-cto-form.git
cd spcb-consent-cte-cto-form
go build -o spcb-consent-cte-cto-form .
./spcb-consent-cte-cto-form
```

Then open <http://127.0.0.1:20605>.

```
-addr   address to listen on       (default 127.0.0.1:20605, loopback only)
-data   path to the local data file (default ./spcb-consent-cte-cto-form-data.json)
```

Point `-data` at a folder that is already backed up, or at a pen drive. The file is written
atomically — a temporary file in the same directory, flushed, then renamed — and created mode `0600`.

Checks:

```sh
gofmt -l .      # no output
go vet ./...
go test ./...
```

## Scope and accuracy — what it does NOT do

- **It does not make anyone compliant, certified or eligible**, and it does not file anything.
- **It makes no outbound network call of any kind.** No telemetry, no update check, no portal
  connection. It cannot confirm that a consent number, an authorisation number or a treatment
  facility's authorisation is real or current — it records what the papers said.
- **It stores no documents.** The vault holds references to where papers are kept. Nothing is ever
  uploaded.
- **It states no fee, penalty, default validity period or category criterion.** It never derives a
  category.
- **It does not know what arose, only what moved.** The manifest register records what left on a
  manifest. A unit that generated waste and has not yet dispatched it will show less here than it
  generated, and the Form 4 worksheet says so on the line.
- **It keeps no water, air, raw-material or solid-waste readings.** Parts B, C and E of Form V, and
  Parts B and C of Form 4, are shown as not held or not applicable rather than left off the sheet.
- **It sets no deadline for a facility's signed copy coming back.** It has no sourced figure for one,
  so an outstanding consignment is reported as a fact, not a countdown.
- **It does not move a weekend deadline** to the next working day.

### Who can read the data file

Whoever can read that file on that machine, and nobody else. It holds the unit's consent numbers,
every waste movement, and the names of the people who signed for them. It is written mode `0600`,
never committed (see `.gitignore`), and no identifier appears in any log line or export filename.

## Not this tool's regime

Bio-medical waste is governed by the **Bio-Medical Waste Management Rules, 2016**, with its own
colour-coded categories, its own Form IV annual report and its own prescribed authority. That is a
different regime and a different tool:
[bio-medical-waste-manifest-tracker](https://sreenivas-sadhu-prabhakara.github.io/bio-medical-waste-manifest-tracker/).
This tool covers SPCB consents, the Environmental Statement under rule 14, and hazardous waste under
the Hazardous and Other Wastes (Management and Transboundary Movement) Rules, 2016.

## Licence

MIT — see [LICENSE](LICENSE).
