package bmw

import "strconv"

// THIS FILE IS THE ONLY PLACE THE FORM IV LAYOUT LIVES.
//
// Form IV is the annual report under the Bio-Medical Waste Management Rules,
// 2016. The form is cited on its own face as "Form - IV (See rule 13) ANNUAL
// REPORT", under the instruction:
//
//	[To be submitted to the prescribed authority on or before 30th June every
//	year for the period from January to December of the preceding year, by the
//	occupier of health care facility (HCF) or common bio-medical waste treatment
//	facility (CBWTF)]
//
// and rule 13(1) reads: "Every occupier or operator of common bio-medical waste
// treatment facility shall submit an annual report to the prescribed authority
// in Form-IV, on or before the 30th June of every year."
//
// The twelve items and their sub-items below are the prescribed field list, in
// the prescribed order, with the form's own numbering — including item 4's
// fifth line, "General Solid waste", which sits beside the four colour-coded
// categories of Schedule I. The field list was taken from the Rules as
// reproduced by State Pollution Control Boards, cross-checked across four
// independent copies, and it has not been amended: the 2018, 2019 and 2026
// amendment notifications left Form IV untouched (the 2018 amendment inserted a
// separate Form IVA, which a State board files with the Central Pollution
// Control Board and an occupier never fills in).
//
// WHAT THIS IS, AND IS NOT. The tool prints a worksheet that follows the
// prescribed field list. It is not a facsimile of the printed form and it is
// not a filing: the layout, spacing and page furniture are this tool's own, and
// the figures are transcribed onto the prescribed form before filing. Two
// details of the printed form could not be settled from a clean gazette scan
// and are noted where they appear — the exact column captions inside the
// item 5(ii) equipment table, and the lead-in wording of item 5(ii) itself.
//
// Nothing else in this repository knows the layout. If the form changes, this
// file is the change.

// FormIVLayoutSourced records that the field list below follows the prescribed
// form rather than being this tool's invention.
const FormIVLayoutSourced = true

// FormIVCitation is how the form cites itself.
const FormIVCitation = "Form IV (See rule 13), Bio-Medical Waste Management Rules, 2016"

// FormIVWorkingLayoutNotice is the disclosure, used verbatim everywhere the
// sheet appears. The field list is sourced; the sheet is still a worksheet.
const FormIVWorkingLayoutNotice = "This is a worksheet, not a filing and not a facsimile. Its items follow the field list of Form IV (See rule 13) of the Bio-Medical Waste Management Rules, 2016; the page layout is this tool's own. Check it against the form your State Pollution Control Board or Pollution Control Committee currently issues — a State board may ask for more on its own copy — and transcribe the figures onto that form before you file."

// formIVWorkingLayoutNotice is the unexported alias the CSV export uses.
const formIVWorkingLayoutNotice = FormIVWorkingLayoutNotice

// Source is where a line on the sheet came from.
type Source string

const (
	// FromRegister means the figure was derived by replaying the entries.
	FromRegister Source = "register"
	// FromOccupier means the occupier typed it into Settings.
	FromOccupier Source = "occupier"
	// NotHeld means the register does not hold it and the occupier answers it
	// on the prescribed form itself. Said plainly rather than left blank.
	NotHeld Source = "not-held"
	// NotApplicable means the item is for a common treatment facility operator,
	// not for the clinic, laboratory or pharmacy this tool is built for.
	NotApplicable Source = "not-applicable"
)

// FormItem is one line of the sheet.
type FormItem struct {
	Number   string `json:"number"`
	Label    string `json:"label"`
	Value    string `json:"value"`
	Note     string `json:"note"`
	Source   Source `json:"source"`
	Missing  bool   `json:"missing"` // nothing has been supplied for a field that needs one
	Category string `json:"category"`
}

// FormSection is one numbered item of the form, with its sub-items.
type FormSection struct {
	Number string     `json:"number"`
	Title  string     `json:"title"`
	Items  []FormItem `json:"items"`
}

// AnnualReportSheet renders the annual report worksheet for a period.
//
// Every quantity in item 4 is derived by replaying the register. Nothing in it
// is typed in and nothing in it is stored: supersede an entry and the sheet
// changes with it.
func AnnualReportSheet(r Return, o Occupier, p Params) []FormSection {
	// supplied renders something the occupier typed, and says so when they have
	// not typed it, rather than printing an empty line somebody will file.
	supplied := func(number, label, value, hint string) FormItem {
		item := FormItem{Number: number, Label: label, Value: value, Note: hint, Source: FromOccupier}
		if value == "" {
			item.Missing = true
			item.Value = "— not supplied —"
		}
		return item
	}
	derived := func(number, label, value, hint string) FormItem {
		return FormItem{Number: number, Label: label, Value: value, Note: hint, Source: FromRegister}
	}
	notHeld := func(number, label, hint string) FormItem {
		return FormItem{Number: number, Label: label, Value: "— answer on the prescribed form —", Note: hint, Source: NotHeld}
	}
	notApplicable := func(number, label, hint string) FormItem {
		return FormItem{Number: number, Label: label, Value: "— for a CBWTF operator, not a health care facility —", Note: hint, Source: NotApplicable}
	}

	sections := []FormSection{
		{
			Number: "1",
			Title:  "Particulars of the Occupier",
			Items: []FormItem{
				supplied("1(i)", "Name of the authorised person (occupier or operator of facility)", o.AuthorisedPerson, ""),
				supplied("1(ii)", "Name of HCF or CBMWTF", o.Name, ""),
				supplied("1(iii)", "Address for Correspondence", o.Address, ""),
				supplied("1(iv)", "Address of Facility", o.FacilityAddress, "leave the correspondence address if they are the same"),
				supplied("1(v)", "Tel. No, Fax. No", joinNonEmpty(o.Telephone, o.Fax), ""),
				supplied("1(vi)", "E-mail ID", o.Email, ""),
				supplied("1(vii)", "URL of Website", o.Website, "rule 4(n) and rule 4(p) require bedded health care units to put the monthly record and the annual report on their website"),
				supplied("1(viii)", "GPS coordinates of HCF or CBMWTF", o.GPS, "as decimal degrees, from any map on your own device; this tool makes no network call and cannot look them up"),
				supplied("1(ix)", "Ownership of HCF or CBMWTF", o.Ownership, "State Government or Private or Semi Govt. or any other"),
				supplied("1(x)", "Status of Authorisation under the Bio-Medical Waste (Management and Handling) Rules",
					authorisationLine(o), "the number on your own authorisation and the date it runs to"),
				supplied("1(xi)", "Status of Consents under Water Act and Air Act", consentLine(o), "valid up to"),
			},
		},
		{
			Number: "2",
			Title:  "Type of Health Care Facility",
			Items: []FormItem{
				{Number: "2(i)", Label: "Bedded Hospital — No. of Beds", Value: bedsLine(o), Source: FromOccupier,
					Note: "rule 4(n) as substituted in 2019 states the day-to-day register for bedded health care units; a non-bedded clinic keeps this register as good practice and needs the figures for this return either way"},
				supplied("2(ii)", "Non-bedded hospital", o.Category,
					"Clinic or Blood Bank or Clinical Laboratory or Research Institute or Veterinary Hospital or any other"),
				supplied("2(iii)", "License number and its date of expiry", licenceLine(o), ""),
			},
		},
		{
			Number: "3",
			Title:  "Details of CBMWTF",
			Items: []FormItem{
				notApplicable("3(i)", "Number healthcare facilities covered by CBMWTF", ""),
				notApplicable("3(ii)", "No of beds covered by CBMWTF", ""),
				notApplicable("3(iii)", "Installed treatment and disposal capacity of CBMWTF (Kg per day)", ""),
				notApplicable("3(iv)", "Quantity of biomedical waste treated or disposed by CBMWTF (Kg/day)", ""),
			},
		},
	}

	// Item 4 — the quantities. This is what the register is for.
	quantities := FormSection{
		Number: "4",
		Title:  "Quantity of waste generated or disposed in Kg per annum (on monthly average basis)",
	}
	for _, line := range r.Lines {
		note := "derived by replaying the register for " + r.BasisLabel
		if !line.Category.Colour() {
			note = "not a colour-coded category of Schedule I; item 4 of the form asks for it beside the four colours"
		}
		quantities.Items = append(quantities.Items, FormItem{
			Number:   "4 · " + line.Label,
			Label:    line.Label + " Category",
			Value:    line.GeneratedKg + " kg generated",
			Note:     note,
			Source:   FromRegister,
			Category: string(line.Category),
		})
	}
	quantities.Items = append(quantities.Items,
		derived("4 · total", "All categories generated", r.TotalGeneratedKg+" kg",
			"the sum of the lines above, to the gram; weights are kept as whole grams and never as a binary float"),
		derived("4 · handed over", "Of which handed over for treatment and disposal", r.TotalHandedOverKg+" kg",
			"what the register records as given to a common facility or collector in the period"),
		derived("4 · monthly average", "Monthly average generated", monthlyAverage(r),
			"the form asks for the annual figure on a monthly average basis; this is the annual figure divided by the twelve months of the period, to the gram"),
	)
	sections = append(sections, quantities)

	// Item 5 — storage, treatment, transport, processing and disposal.
	disposal := FormSection{
		Number: "5",
		Title:  "Details of the Storage, treatment, transportation, processing and Disposal Facility",
		Items: []FormItem{
			supplied("5(i)", "Details of the on-site storage facility", o.OnSiteStorage,
				"size, capacity, and the provision made — cold storage or any other provision"),
			notHeld("5(ii)", "Details of the treatment or disposal facilities",
				"the form carries a table of equipment — incinerator, plasma pyrolysis, autoclave, microwave, hydroclave, shredder, needle-tip cutter or destroyer, sharps encapsulation or concrete pit, deep burial pit, chemical disinfection, any other — against units, capacity and quantity treated. A clinic that pre-treats nothing on site answers nil. This register does not hold equipment; the column captions inside that table are also the one part of the printed form we could not read from a clean scan"),
			notApplicable("5(iii)", "Quantity of recyclable wastes sold to authorized recyclers after treatment in kg per annum (Red Category)",
				"rule 7(10) puts this record on whoever auctions or sells the treated recyclables, which for a clinic handing everything to a common facility is the facility"),
			supplied("5(iv)", "No of vehicles used for collection and transportation of biomedical waste", vehicleCount(o),
				"a clinic that is collected from by a common facility has none of its own"),
			notApplicable("5(v)", "Details of incineration ash and ETP sludge generated and disposed during the treatment of wastes in Kg per annum", ""),
		},
	}
	if len(r.Receivers) == 0 {
		disposal.Items = append(disposal.Items, FormItem{
			Number: "5(vi)", Label: "Name of the Common Bio-Medical Waste Treatment Facility Operator through which wastes are disposed of",
			Value: "— no handover recorded in this period —", Missing: true, Source: FromRegister,
		})
	}
	for i, rc := range r.Receivers {
		disposal.Items = append(disposal.Items, FormItem{
			Number: "5(vi)" + suffix(i, len(r.Receivers)),
			Label:  "Name of the Common Bio-Medical Waste Treatment Facility Operator through which wastes are disposed of",
			Value:  rc.Facility,
			Note: rc.WeightKg + " kg over " + itoa(rc.Handovers) + " " + plural(rc.Handovers, "handover", "handovers") +
				"; " + authorisationNote(rc.Authorisation),
			Source: FromRegister,
		})
	}
	disposal.Items = append(disposal.Items,
		notHeld("5(vii)", "List of member HCF not handed over bio-medical waste",
			"for a common facility reporting on the units it serves"))
	sections = append(sections, disposal)

	sections = append(sections,
		FormSection{
			Number: "6",
			Title:  "Do you have bio-medical waste management committee? If yes, attach minutes of the meetings held during the reporting period",
			Items: []FormItem{
				notHeld("6", "Bio-medical waste management committee and its minutes",
					"rule 4(r) requires the minutes to go with the annual report; this register does not hold them"),
			},
		},
		FormSection{
			Number: "7",
			Title:  "Details trainings conducted on BMW",
			Items: []FormItem{
				notHeld("7(i)", "Number of trainings conducted on BMW Management", ""),
				notHeld("7(ii)", "Number of personnel trained", ""),
				notHeld("7(iii)", "Number of personnel trained at the time of induction", ""),
				notHeld("7(iv)", "Number of personnel not undergone any training so far", ""),
				notHeld("7(v)", "Whether standard manual for training is available", ""),
				notHeld("7(vi)", "Any other information", ""),
			},
		},
		FormSection{
			Number: "8",
			Title:  "Details of the accident occurred during the year",
			Items: []FormItem{
				notHeld("8(i)", "Number of Accidents occurred",
					"an accident is separately reportable in Form I, cited on its face as [(See rule 4(o), 5(i) and 15 (2)]; this register does not hold accidents"),
				notHeld("8(ii)", "Number of the persons affected", ""),
				notHeld("8(iii)", "Remedial Action taken", ""),
				notHeld("8(iv)", "Any Fatality occurred, details", ""),
			},
		},
		FormSection{
			Number: "9",
			Title:  "Are you meeting the standards of air Pollution from the incinerator? How many times in last year could not met the standards? Details of Continuous online emission monitoring systems installed",
			Items: []FormItem{
				notApplicable("9", "Incinerator emission standards and online monitoring",
					"a clinic with no incinerator of its own answers not applicable"),
			},
		},
		FormSection{
			Number: "10",
			Title:  "Liquid waste generated and treatment methods in place. How many times you have not met the standards in a year?",
			Items: []FormItem{
				notHeld("10", "Liquid waste and treatment methods",
					"chemical liquid waste goes to a separate collection system leading to the effluent treatment system under Schedule I; this register weighs solids"),
			},
		},
		FormSection{
			Number: "11",
			Title:  "Is the disinfection method or sterilization meeting the log 4 standards? How many times you have not met the standards in a year?",
			Items: []FormItem{
				notHeld("11", "Disinfection or sterilisation against the log 4 standard", ""),
			},
		},
		FormSection{
			Number: "12",
			Title:  "Any other relevant information (Air Pollution Control Devices attached with the Incinerator)",
			Items: []FormItem{
				supplied("12", "Any other relevant information", p.ReportingNote,
					"anything you want on the return about how these figures were arrived at — which scale, who weighed"),
			},
		},
	)

	// The certificate and signature block the form closes with.
	sections = append(sections, FormSection{
		Number: "—",
		Title:  "Certified that the above report is for the period from",
		Items: []FormItem{
			derived("period", "Period certified", r.From.String()+" to "+r.To.String(), r.BasisLabel+"; "+PeriodRule),
			supplied("signature", "Name and Signature of the Head of the Institution",
				joinNonEmpty(o.AuthorisedPerson, o.Designation), "signed on the prescribed form, not here"),
			{Number: "filing", Label: "Due with the prescribed authority by", Value: dueText(r),
				Note: DueDateRule, Source: FromOccupier},
			supplied("authority", "Prescribed authority the return is filed with", o.Authority, AuthorityRule),
		},
	})

	// How the figures came about. Not part of Form IV — this tool's own, and
	// labelled so — but the thing an inspector asks about a corrected figure.
	sections = append(sections, FormSection{
		Number: "audit",
		Title:  "How these figures were derived (this tool's own working, not part of Form IV)",
		Items: []FormItem{
			derived("a.1", "Register entries replayed for this period", itoa(r.Audit.EntriesReplayed),
				"every quantity above is recomputed from these; the tool keeps no running total anywhere"),
			derived("a.2", "Of which corrections of an earlier entry", itoa(r.Audit.Corrections),
				"a correction is a new entry that supersedes the original, with a reason; both stay in the register"),
			derived("a.3", "Earlier entries superseded", itoa(r.Audit.Superseded), ""),
			derived("a.4", "Entries withdrawn as void", itoa(r.Audit.Voided), ""),
			derived("a.5", "Entries written up after the day they record", itoa(r.Audit.WrittenUpLate),
				"ordinary practice in a clinic; shown so the delay is visible"),
			derived("a.6", "On the premises at the start of the period", r.OpeningStockGrams.Kg()+" kg",
				"carried in from the register's earlier entries"),
			derived("a.7", "On the premises at the end of the period", r.ClosingStockGrams.Kg()+" kg", ""),
			derived("a.8", "Opening + generated − handed over = closing", yesNo(r.Balances()),
				"the arithmetic above, checked"),
			{Number: "a.9", Label: "Records kept for", Value: retentionText(p), Note: RetentionRule, Source: FromOccupier},
		},
	})

	return sections
}

func authorisationLine(o Occupier) string {
	if o.Authorisation == "" {
		return ""
	}
	if o.ValidUntil.Zero() {
		return "Authorisation No.: " + o.Authorisation
	}
	return "Authorisation No.: " + o.Authorisation + ", valid up to " + o.ValidUntil.String()
}

func consentLine(o Occupier) string {
	if o.ConsentValidUntil.Zero() {
		return ""
	}
	return "valid up to " + o.ConsentValidUntil.String()
}

func licenceLine(o Occupier) string {
	if o.LicenceNumber == "" {
		return ""
	}
	if o.LicenceExpiry.Zero() {
		return o.LicenceNumber
	}
	return o.LicenceNumber + ", expires " + o.LicenceExpiry.String()
}

func bedsLine(o Occupier) string {
	if o.Beds > 0 {
		return itoa(o.Beds)
	}
	return "none — non-bedded"
}

func vehicleCount(o Occupier) string {
	if o.Vehicles < 0 {
		return ""
	}
	return itoa(o.Vehicles)
}

// monthlyAverage divides the period's generated total by its months, in grams,
// so the figure the form asks for on a monthly average basis is exact rather
// than a rounded kilogram.
func monthlyAverage(r Return) string {
	months := 12
	if !r.From.Zero() && !r.To.Zero() {
		months = (r.To.Year-r.From.Year)*12 + int(r.To.Month) - int(r.From.Month) + 1
	}
	if months < 1 {
		months = 1
	}
	return (r.TotalGeneratedGrams / Grams(months)).Kg() + " kg per month over " + itoa(months) + " " + plural(months, "month", "months")
}

func retentionText(p Params) string {
	if p.RetentionYears <= 0 {
		return "— not set —"
	}
	return itoa(p.RetentionYears) + " " + plural(p.RetentionYears, "year", "years")
}

func authorisationNote(authorisation string) string {
	if authorisation == "" {
		return "no authorisation number was recorded against these handovers"
	}
	return "authorisation " + authorisation + " as recorded on the handover, not verified by this tool"
}

func joinNonEmpty(parts ...string) string {
	out := ""
	for _, p := range parts {
		if p == "" {
			continue
		}
		if out != "" {
			out += ", "
		}
		out += p
	}
	return out
}

func suffix(i, n int) string {
	if n <= 1 {
		return ""
	}
	return " (" + itoa(i+1) + " of " + itoa(n) + ")"
}

func itoa(n int) string { return strconv.Itoa(n) }

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
