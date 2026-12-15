# Bio-Medical Waste Manifest Tracker

A free, single-binary tool that keeps the daily bio-medical waste record a clinic, diagnostic laboratory or dispensing pharmacy has to keep under India's **Bio-Medical Waste Management Rules, 2016** — what went into the yellow, red, white and blue containers, what was handed to the common treatment facility and to whom — and works out the **Form IV annual return** from those daily entries and nothing else.

It runs on your own machine, serves a small web interface from the binary itself, and stores everything in one local JSON file. It makes no outbound network call of any kind.

Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/) — free tools for small businesses.

---

## What it does

Most small health care facilities keep no bio-medical waste record at all. The ones that do usually keep a notebook, and a notebook has two problems a regulator cares about: nobody can tell whether a figure was changed after the fact, and the annual return gets added up separately from the daily entries, so the two disagree.

This tool fixes both by construction.

### The register is append-only

An entry is **never edited and never deleted**. There is no `PUT` and no `DELETE` on an entry anywhere in the API, and no edit or delete function anywhere in the domain package.

A mistake is corrected by a **new entry that supersedes the original**, with a reason. The original stays in the file, in the interface and in every export, struck through and marked with the id of the entry that replaced it. Withdrawing a line entirely — booked twice, entered against the wrong clinic — is a **void**, which is also a new entry and also keeps the original.

Back-dating is not possible: the register stamps the moment a line was written itself, and refuses an entry that arrives with one already set. The day the waste was generated and the day the line was written are separate fields, both kept. Writing up Monday's bins on Tuesday is ordinary clinic practice; the register records it as exactly that and shows which lines were written up late.

### The annual return is derived, never accumulated

There is **no running total stored anywhere** in the data file. Every figure on the return — per category, per month, per facility, the opening and closing stock — is recomputed by replaying the daily entries each time it is asked for.

That is what makes a correction entered in November change the **March** figure rather than the November one, and what makes it impossible for the return to say something the daily entries do not. The arithmetic is checked on the face of the return: opening stock, plus generated, less handed over, equals closing stock.

### Weights are integer grams

Every weight is a whole number of grams, from the moment it is parsed to the moment it is printed. Never a `float64`, not even briefly: `ParseKg` splits the typed string on the decimal point and works in integers, because a weight here is a quantity a pollution control board reconciles against the facility's weighbridge, and in binary floating point 0.1 kg + 0.2 kg is not 0.3 kg. The unit is in the data model (`weightGrams`), in the API, in the CSV (two columns, kilograms and grams) and in the interface.

### The handover is a record both sides can hold to

Everything recorded against the same day, facility and vehicle becomes one handover record. The date, category, weight and the whole receiver block — facility, authorisation number, vehicle, who signed, their own document reference — round-trip exactly as typed, because the occupier's copy and the facility's copy have to agree.

---

## Who it's for

Small health care facilities in **India**: clinics, diagnostic laboratories, dispensing pharmacies, dental surgeries, small veterinary practices, polyclinics and nursing homes — the ones without a compliance officer, where whoever ties the bags is also whoever files the return.

---

## The named rules it implements

| What the tool does | The rule |
| --- | --- |
| Four colour-coded categories — Yellow, Red, White (Translucent), Blue — with the waste types, containers and treatment routes | **Schedule I**, cited on its own face as `SCHEDULE I [See rules 3 (e), 4(b), 7(1), 7(2), 7(5), 7 (6) and 8(2)]`, Part-1 |
| Blue container is a puncture-proof and leak-proof box or container with blue marking; yellow covers routine mask and gown; hypochlorite 1% to 2% | **Bio-Medical Waste Management (Amendment) Rules, 2018** (G.S.R. 234(E), 16 March 2018), which substituted these Schedule I entries |
| The annual return, its twelve items and its five quantity lines | **Form IV**, cited on its face as `Form - IV (See rule 13) ANNUAL REPORT` |
| Filed with the prescribed authority **on or before 30 June** each year | **Rule 13(1)**: "Every occupier or operator of common bio-medical waste treatment facility shall submit an annual report to the prescribed authority in Form-IV, on or before the 30th June of every year." |
| For the **calendar year** | Form IV's own instruction: "for the period from January to December of the preceding year" |
| The prescribed authority is the **State Pollution Control Board**, or the **Pollution Control Committee** for a Union territory | **Rule 3(o)** |
| Records kept for **five years** | **Rule 14(1)**: records of the generation, collection, reception, storage, transportation, treatment, disposal or any other form of handling of bio-medical waste are kept "for a period of five years" |
| A daily register is required but **no format is prescribed** for it, so this tool's register layout is its own | **Rule 4(n)**, as substituted by G.S.R. 129(E) of 19 February 2019 |
| The transport label printed with each handover | **Schedule IV Part B**, cited on its face as `SCHEDULE IV [See rule 8(3) and (5)]`, "LABEL FOR TRANSPORTING BIO-MEDICAL WASTE BAGS OR CONTAINERS" |

### Form IV: sourced, and still only a worksheet

The twelve items of the return, their sub-items and the form's own numbering are **the prescribed field list**, in the prescribed order, taken from the Rules as reproduced by State Pollution Control Boards and cross-checked across four independent copies. Form IV has **not** been amended: the 2018, 2019 and 2026 amendment notifications left it untouched. (The 2018 amendment inserted a separate **Form IVA**, which a State board files with the Central Pollution Control Board; an occupier never fills it in.)

**What the tool prints is a worksheet, not a filing and not a facsimile.** The page layout, spacing and page furniture are the tool's own. Transcribe the figures onto the form your own State board currently issues — a State board may ask for more on its own copy — before you file. The interface, the docs site and the CSV export all say so, in those words.

Two details of the printed form could not be settled from a clean gazette scan and are flagged where they appear: the exact column captions inside the item 5(ii) equipment table, and the lead-in wording of item 5(ii) itself.

The whole layout lives in **one file**, [`internal/bmw/formiv.go`](internal/bmw/formiv.go). Nothing else in the repository knows it.

### Why item 4 has five lines and Schedule I has four colours

Because the form asks for five. Item 4 — "Quantity of waste generated or disposed in Kg per annum (on monthly average basis)" — lists Yellow, Red, White, Blue **and General Solid waste**. General solid waste is not bio-medical waste and is not a colour-coded category; the register carries it so the return can be completed, and labels it as what it is everywhere it appears.

### What this tool has no figure for

**No penalty amount, anywhere.** Rule 18(2) makes the occupier liable "for action under section 5 and section 15 of the Act" — the Environment (Protection) Act, 1986 — rather than stating an amount. Section 15 as substituted by the Jan Vishwas (Amendment of Provisions) Act, 2023, in force for the Environment (Protection) Act from 1 April 2024, sets a **range** that an adjudicating officer decides within, and section 3 of that Act escalates the floor every three years. Any number printed in a tool would be wrong for most cases, so there is none.

**No manifest form**, because none is prescribed. The Rules require bar-coding and a global positioning system (rules 4(i), 5(c) and 8(4)) without prescribing a document. So the tool prints two things for a handover: the **Schedule IV Part B label**, whose fields are the Rules' own, and its own itemised handover note beside it, labelled as the tool's own.

**No forms the Rules do not have.** The prescribed forms are I, II, III, IV, IVA and V, and the tool mentions only those.

---

## Install and run

One binary, nothing outside the Go standard library. With Go 1.25 or later:

```sh
# build it once, then run the binary anywhere
go build -o bio-medical-waste-manifest-tracker .
./bio-medical-waste-manifest-tracker

# or run it straight from the source directory
go run .

# choose a different port or data file
./bio-medical-waste-manifest-tracker -addr 127.0.0.1:8137 -data ~/clinic-waste.json

# the checks
gofmt -l .
go vet ./...
go test ./...
```

Then open `http://127.0.0.1:8080/`. It binds to the loopback address, so it is not reachable from your network unless you deliberately change `-addr`.

Start under **Occupier & settings** — those fields are the top of Form IV, so filling them in once fills in the top of every return — then record waste as it is generated.

## What it stores

One JSON file, at the path given by `-data`, printed when the tool starts and shown in the interface. It holds the occupier's particulars, the settings and the ledger of entries — and nothing else, no totals and no cached reports. It is written with owner-only permissions (`0600`) and written atomically: a temporary file in the same directory, flushed, then renamed into place, so an interrupted write cannot corrupt what you already had. Back it up by copying that one file.

A data file the tool cannot parse **stops it starting** rather than being quietly replaced by a fresh empty register, and a save that fails rolls the entry back out of memory — an entry that is in memory and not in the file is an entry you would believe you had recorded.

Nothing leaves your machine. The interface is embedded in the binary, the tool binds to loopback, and it makes **no outbound network call of any kind** — no account, no telemetry, no analytics, no update check, no third-party script or font, and no connection to any pollution control board.

## Exports

| Export | What is in it |
| --- | --- |
| `waste-ledger.csv` | Every line ever written, oldest first, superseded lines included and marked, with the reason for each correction, and weights in both kilograms and whole grams |
| `annual-return-YYYY.csv` | The derived return: per-category figures, the month-by-month breakdown they came from, the facilities the waste went to, and how the figures were derived |
| `handover-YYYY-MM-DD.csv` | One handover record: the receiver block, the per-category weights and the register entries behind them |

## Scope and accuracy — what it does **not** do

- **It is not a filing service.** It submits nothing, is connected to no government system, and files nothing on your behalf.
- **It verifies nothing.** It cannot confirm that a facility's authorisation number is real or current. It records what the collector's papers said.
- **It does not hold equipment, trainings, accidents or committee minutes.** Items 5(ii) and 6 to 11 of Form IV ask for those. The worksheet lists every one of them, in order, so nothing is forgotten, and says plainly that this register does not hold them. An accident is separately reportable in **Form I**.
- **It does not treat waste and does not check that anyone did.** The treatment routes shown against each category are Schedule I's, for reference.
- **It knows only what you typed in.** A bag that was never weighed cannot appear, and a weight typed wrongly stays wrong until it is superseded.
- **It is not legal advice.** Confirm every requirement, period and deadline with your own State Pollution Control Board or Pollution Control Committee before you act on anything here.

## Licence

MIT. See [LICENSE](LICENSE).
