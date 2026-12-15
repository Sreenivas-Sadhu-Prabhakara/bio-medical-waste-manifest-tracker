package bmw

import (
	"fmt"
	"strings"
	"time"
)

// Occupier is the institution keeping the register — "occupier" being the word
// the Bio-Medical Waste Management Rules, 2016 use for whoever has
// administrative control over the premises where bio-medical waste is
// generated.
//
// None of it is validated and none of it is checked against anything. This tool
// makes no outbound network call of any kind and has no connection to any
// pollution control board.
// The field names follow item 1 and item 2 of Form IV, so that filling in
// Settings once fills in the top of every return.
type Occupier struct {
	Name             string `json:"name"`             // 1(ii) name of HCF
	AuthorisedPerson string `json:"authorisedPerson"` // 1(i) the authorised person
	Designation      string `json:"designation"`      // for the signature block
	Address          string `json:"address"`          // 1(iii) address for correspondence
	FacilityAddress  string `json:"facilityAddress"`  // 1(iv) address of the facility
	Telephone        string `json:"telephone"`        // 1(v)
	Fax              string `json:"fax"`              // 1(v)
	Email            string `json:"email"`            // 1(vi)
	Website          string `json:"website"`          // 1(vii)
	GPS              string `json:"gps"`              // 1(viii) decimal degrees, typed in by hand

	Ownership     string `json:"ownership"`     // 1(ix) State Government or Private or Semi Govt. or any other
	Authorisation string `json:"authorisation"` // 1(x) the occupier's own authorisation number, as printed on it
	ValidUntil    Date   `json:"validUntil"`    // 1(x) the date printed on that authorisation

	ConsentValidUntil Date `json:"consentValidUntil"` // 1(xi) consents under the Water Act and the Air Act

	Beds          int    `json:"beds"`          // 2(i) 0 for a non-bedded clinic or laboratory
	Category      string `json:"category"`      // 2(ii) Clinic or Blood Bank or Clinical Laboratory or Research Institute or Veterinary Hospital or any other
	LicenceNumber string `json:"licenceNumber"` // 2(iii)
	LicenceExpiry Date   `json:"licenceExpiry"` // 2(iii)

	OnSiteStorage string `json:"onSiteStorage"` // 5(i) size, capacity and the provision made
	Vehicles      int    `json:"vehicles"`      // 5(iv) vehicles of the occupier's own

	Authority string `json:"authority"` // the State Pollution Control Board or Pollution Control Committee the return goes to
	State     string `json:"state"`     // 1, for the board that applies

	// Emergency is the line Schedule IV Part B asks for on a transport label:
	// "In case of emergency please contact: Name and Address / Phone No."
	Emergency string `json:"emergency"`
}

// Params are the few figures the occupier can change.
//
// Three of them are sourced and ship with the sourced value, cited where they
// appear: the reporting period, the filing deadline and the retention period.
// They are editable all the same, for two reasons. A State Pollution Control
// Board or Pollution Control Committee may ask for its own figures on its own
// copy of the form, and the Rules have been amended four times since 2016 —
// G.S.R. 234(E) of 2018, G.S.R. 129(E) and G.S.R. 360(E) of 2019 and
// G.S.R. 293(E) of 2026 — so an occupier who finds the position has moved can
// move the tool with it without waiting for a new release.
//
// Nothing that could not be sourced is asserted anywhere. There is no penalty
// figure in this tool at all: rule 18(2) refers a contravention to sections 5
// and 15 of the Environment (Protection) Act, 1986, and section 15 as it now
// stands sets a range an adjudicating officer decides within, so a number
// printed here would be wrong for most cases.
type Params struct {
	// ReturnPeriod is whether the annual return covers a calendar year or a
	// financial year. Form IV asks for "the period from January to December of
	// the preceding year", so the calendar year is the prescribed basis and the
	// default. The financial-year option is here for a state board that asks
	// for its own financial-year figures, and the interface says which is which.
	ReturnPeriod PeriodBasis `json:"returnPeriod"`

	// ReturnDueDay and ReturnDueMonth are when the return has to be with the
	// prescribed authority: 30 June, from rule 13(1). Zero for either means the
	// occupier has cleared it, and the tool then says it does not know rather
	// than printing a date.
	ReturnDueDay   int        `json:"returnDueDay"`
	ReturnDueMonth time.Month `json:"returnDueMonth"`

	// RetentionYears is how long the records have to be kept: five, from
	// rule 14(1). This tool never deletes an entry whatever it is set to — the
	// figure is shown so the person can see how far back their own obligation
	// runs.
	RetentionYears int `json:"retentionYears"`

	// ReportingNote carries anything the occupier wants printed on the return
	// about the basis of these figures — which scale was used, who weighed.
	ReportingNote string `json:"reportingNote"`
}

// PeriodBasis is a calendar year or an Indian financial year.
type PeriodBasis string

const (
	CalendarYear  PeriodBasis = "calendar"
	FinancialYear PeriodBasis = "financial"
)

// ParsePeriodBasis reads the basis from a form.
func ParsePeriodBasis(raw string) (PeriodBasis, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "calendar", "calendar-year":
		return CalendarYear, nil
	case "financial", "financial-year", "fy":
		return FinancialYear, nil
	}
	return "", fmt.Errorf("%q is not a reporting period: use calendar or financial", raw)
}

// Window is the first and last day of the reporting period for a year. For a
// financial year, the year given is the one the period starts in: 2027 is
// 1 April 2027 to 31 March 2028.
func (p PeriodBasis) Window(year int) (from, to Date) {
	if p == FinancialYear {
		return NewDate(year, time.April, 1), NewDate(year+1, time.March, 31)
	}
	return NewDate(year, time.January, 1), NewDate(year, time.December, 31)
}

// Label names the period for a heading.
func (p PeriodBasis) Label(year int) string {
	if p == FinancialYear {
		return fmt.Sprintf("financial year %d–%02d", year, (year+1)%100)
	}
	return fmt.Sprintf("calendar year %d", year)
}

// DefaultParams ships the sourced values.
//
//   - Calendar year, because Form IV is headed "for the period from January to
//     December of the preceding year".
//   - 30 June, from rule 13(1): "Every occupier or operator of common
//     bio-medical waste treatment facility shall submit an annual report to the
//     prescribed authority in Form-IV, on or before the 30th June of every
//     year."
//   - Five years, from rule 14(1): records related to the generation,
//     collection, reception, storage, transportation, treatment, disposal or
//     any other form of handling of bio-medical waste are kept "for a period of
//     five years".
func DefaultParams() Params {
	return Params{
		ReturnPeriod:   CalendarYear,
		ReturnDueDay:   30,
		ReturnDueMonth: time.June,
		RetentionYears: 5,
	}
}

// Citations for the three sourced parameters, shown beside each one in the
// interface and printed on the return.
const (
	DueDateRule   = "rule 13(1) of the Bio-Medical Waste Management Rules, 2016 — the annual report goes to the prescribed authority in Form IV on or before the 30th June of every year"
	PeriodRule    = "Form IV, which is headed \"for the period from January to December of the preceding year\""
	RetentionRule = "rule 14(1) of the Bio-Medical Waste Management Rules, 2016 — records of the handling of bio-medical waste are kept for a period of five years"
	AuthorityRule = "rule 3(o) — the prescribed authority is the State Pollution Control Board in respect of a State and the Pollution Control Committee in respect of a Union territory"
	RegisterRule  = "rule 4(n) requires the register but prescribes no format for it; as substituted by G.S.R. 129(E) of 19 February 2019 the day-to-day register and the monthly website display are stated for bedded health care units"
)

// Normalise fills in anything a hand-edited data file left out.
func (p *Params) Normalise() {
	if p.ReturnPeriod != FinancialYear {
		p.ReturnPeriod = CalendarYear
	}
	if p.ReturnDueDay < 0 || p.ReturnDueDay > 31 {
		p.ReturnDueDay = 0
	}
	if p.ReturnDueMonth < 0 || p.ReturnDueMonth > 12 {
		p.ReturnDueMonth = 0
	}
	if p.RetentionYears < 0 || p.RetentionYears > 100 {
		p.RetentionYears = 0
	}
}

// DueOn is the date the return for a year has to be filed, and whether the
// occupier has told the tool when that is. It is deliberately not a default:
// an unset due date shows as "not set — check current rules", which is honest,
// where a plausible-looking 30 June would not be.
func (p Params) DueOn(year int) (Date, bool) {
	if p.ReturnDueDay == 0 || p.ReturnDueMonth == 0 {
		return Date{}, false
	}
	_, to := p.ReturnPeriod.Window(year)
	// The return is filed after the period it reports, so the due date falls in
	// the year the period ends in, or the one after it when the month has
	// already gone by.
	dueYear := to.Year
	if p.ReturnDueMonth < to.Month {
		dueYear = to.Year + 1
	}
	if p.ReturnDueDay > DaysInMonth(dueYear, p.ReturnDueMonth) {
		return Date{}, false
	}
	return NewDate(dueYear, p.ReturnDueMonth, p.ReturnDueDay), true
}

// DaysInMonth is the length of one month, 29 for February in a leap year.
func DaysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}
