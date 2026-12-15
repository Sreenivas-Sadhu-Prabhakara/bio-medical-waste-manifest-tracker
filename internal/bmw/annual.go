package bmw

import (
	"sort"
)

// Return is the annual return for one reporting period, derived in full by
// replaying the register.
//
// Nothing in this struct is stored. Every figure on it is recomputed from the
// entries each time it is asked for, which is what makes a correction entered
// in November show up correctly in the figure for March — and what makes it
// impossible for a return to say something the daily entries do not.
type Return struct {
	Year       int         `json:"year"`
	Basis      PeriodBasis `json:"basis"`
	BasisLabel string      `json:"basisLabel"`
	From       Date        `json:"from"`
	To         Date        `json:"to"`

	// DueOn is when the return has to be filed, if the occupier has told the
	// tool the date. DueKnown is false when they have not, and the interface
	// then says so rather than printing a date nobody confirmed.
	DueOn    Date `json:"dueOn"`
	DueKnown bool `json:"dueKnown"`

	// Lines carries all four colour categories, always, including the ones
	// that produced nothing.
	Lines []ReturnLine `json:"lines"`

	TotalGeneratedGrams  Grams  `json:"totalGeneratedGrams"`
	TotalGeneratedKg     string `json:"totalGeneratedKg"`
	TotalHandedOverGrams Grams  `json:"totalHandedOverGrams"`
	TotalHandedOverKg    string `json:"totalHandedOverKg"`

	// OpeningStockGrams is what the register says was still on the premises on
	// the day before the period opened, and ClosingStockGrams what was on them
	// at the end of it. Opening plus generated less handed over equals closing,
	// by construction, and the interface shows all four so the arithmetic can
	// be checked by eye.
	OpeningStockGrams Grams `json:"openingStockGrams"`
	ClosingStockGrams Grams `json:"closingStockGrams"`

	Months    []MonthLine       `json:"months"`
	Receivers []ReceiverLine    `json:"receivers"`
	Audit     ReturnAudit       `json:"audit"`
	Days      map[string]string `json:"-"`
}

// ReturnLine is one colour-coded category over the period.
type ReturnLine struct {
	Category        Category `json:"category"`
	Label           string   `json:"label"`
	Container       string   `json:"container"`
	Treatment       string   `json:"treatment"`
	GeneratedGrams  Grams    `json:"generatedGrams"`
	GeneratedKg     string   `json:"generatedKg"`
	HandedOverGrams Grams    `json:"handedOverGrams"`
	HandedOverKg    string   `json:"handedOverKg"`
	ClosingGrams    Grams    `json:"closingGrams"`
	ClosingKg       string   `json:"closingKg"`
	Entries         int      `json:"entries"`
	Days            int      `json:"days"`
}

// MonthLine is one month of the period, so a return that looks wrong can be
// traced to the month it went wrong in.
type MonthLine struct {
	Month           string             `json:"month"`
	Label           string             `json:"label"`
	GeneratedGrams  Grams              `json:"generatedGrams"`
	GeneratedKg     string             `json:"generatedKg"`
	HandedOverGrams Grams              `json:"handedOverGrams"`
	HandedOverKg    string             `json:"handedOverKg"`
	ByCategory      map[Category]Grams `json:"byCategory"`
}

// ReceiverLine is one facility the waste went to over the period, with the
// authorisation number as it was recorded against the handovers. The return
// asks who treated the waste; this is the answer, taken from the entries.
type ReceiverLine struct {
	Facility      string `json:"facility"`
	Authorisation string `json:"authorisation"`
	Handovers     int    `json:"handovers"`
	WeightGrams   Grams  `json:"weightGrams"`
	WeightKg      string `json:"weightKg"`
}

// ReturnAudit is how the figures came about: how many lines were replayed, how
// many of them are corrections, and how many earlier lines they superseded. A
// return with corrections in it is not a problem — a return that hides them is.
type ReturnAudit struct {
	EntriesReplayed  int   `json:"entriesReplayed"`
	Corrections      int   `json:"corrections"`
	Superseded       int   `json:"superseded"`
	Voided           int   `json:"voided"`
	WrittenUpLate    int   `json:"writtenUpLate"`
	CorrectedEntries []int `json:"correctedEntries"`
}

// AnnualReturn derives the return for a year by replaying every entry in the
// register. It takes no running total from anywhere and keeps none.
func (l *Ledger) AnnualReturn(year int, params Params) Return {
	params.Normalise()
	from, to := params.ReturnPeriod.Window(year)
	due, dueKnown := params.DueOn(year)

	out := Return{
		Year:       year,
		Basis:      params.ReturnPeriod,
		BasisLabel: params.ReturnPeriod.Label(year),
		From:       from,
		To:         to,
		DueOn:      due,
		DueKnown:   dueKnown,
	}

	generated := map[Category]Grams{}
	handedOver := map[Category]Grams{}
	entryCount := map[Category]int{}
	activeDays := map[Category]map[string]bool{}
	for _, c := range Categories() {
		generated[c], handedOver[c] = 0, 0
		activeDays[c] = map[string]bool{}
	}

	months := map[string]*MonthLine{}
	receivers := map[string]*ReceiverLine{}
	manifestKeys := map[string]bool{}

	// Opening stock is everything that happened before the period opened. It is
	// the same replay over an earlier window, so a register that starts
	// mid-year opens at nought and one that has been running for years opens
	// wherever it actually stood.
	for _, g := range l.Stock(AddDays(from, -1)) {
		out.OpeningStockGrams += g
	}

	for _, e := range l.Effective() {
		if e.On.Before(from) || e.On.After(to) {
			continue
		}
		out.Audit.EntriesReplayed++
		if e.Correction() {
			out.Audit.Corrections++
			out.Audit.CorrectedEntries = append(out.Audit.CorrectedEntries, e.Supersedes)
		}
		if e.WrittenUpLate() {
			out.Audit.WrittenUpLate++
		}

		key := e.On.MonthKey()
		if months[key] == nil {
			months[key] = &MonthLine{
				Month:      key,
				Label:      e.On.Time().Format("January 2006"),
				ByCategory: map[Category]Grams{},
			}
			for _, c := range Categories() {
				months[key].ByCategory[c] = 0
			}
		}

		switch e.Kind {
		case Generated:
			generated[e.Category] += e.WeightGrams
			entryCount[e.Category]++
			activeDays[e.Category][e.On.String()] = true
			out.TotalGeneratedGrams += e.WeightGrams
			months[key].GeneratedGrams += e.WeightGrams
			months[key].ByCategory[e.Category] += e.WeightGrams
		case HandedOver:
			handedOver[e.Category] += e.WeightGrams
			out.TotalHandedOverGrams += e.WeightGrams
			months[key].HandedOverGrams += e.WeightGrams
			name := e.Receiver.Facility
			if receivers[name] == nil {
				receivers[name] = &ReceiverLine{
					Facility:      name,
					Authorisation: e.Receiver.Authorisation,
				}
			}
			receivers[name].WeightGrams += e.WeightGrams
			// One handover is one visit by one vehicle, not one bag, so the
			// count is of distinct day-and-vehicle combinations.
			visit := e.On.String() + "\x00" + name + "\x00" + e.Receiver.Vehicle
			if !manifestKeys[visit] {
				manifestKeys[visit] = true
				receivers[name].Handovers++
			}
		}
	}

	// Superseded and voided lines are counted from the whole file rather than
	// from the effective set, because by definition they are not in it.
	for _, e := range l.Entries {
		if e.On.Before(from) || e.On.After(to) {
			continue
		}
		if e.Void {
			out.Audit.Voided++
		}
		if l.SupersededBy(e.ID) != 0 {
			out.Audit.Superseded++
		}
	}

	closing := l.Stock(to)
	for _, c := range Categories() {
		line := ReturnLine{
			Category:        c,
			Label:           c.Label(),
			Container:       c.Container(),
			Treatment:       c.Treatment(),
			GeneratedGrams:  generated[c],
			GeneratedKg:     generated[c].Kg(),
			HandedOverGrams: handedOver[c],
			HandedOverKg:    handedOver[c].Kg(),
			ClosingGrams:    closing[c],
			ClosingKg:       closing[c].Kg(),
			Entries:         entryCount[c],
			Days:            len(activeDays[c]),
		}
		out.Lines = append(out.Lines, line)
		out.ClosingStockGrams += closing[c]
	}

	out.TotalGeneratedKg = out.TotalGeneratedGrams.Kg()
	out.TotalHandedOverKg = out.TotalHandedOverGrams.Kg()

	for _, m := range months {
		m.GeneratedKg = m.GeneratedGrams.Kg()
		m.HandedOverKg = m.HandedOverGrams.Kg()
		out.Months = append(out.Months, *m)
	}
	sort.Slice(out.Months, func(i, j int) bool { return out.Months[i].Month < out.Months[j].Month })

	for _, r := range receivers {
		r.WeightKg = r.WeightGrams.Kg()
		out.Receivers = append(out.Receivers, *r)
	}
	sort.Slice(out.Receivers, func(i, j int) bool {
		if out.Receivers[i].WeightGrams != out.Receivers[j].WeightGrams {
			return out.Receivers[i].WeightGrams > out.Receivers[j].WeightGrams
		}
		return out.Receivers[i].Facility < out.Receivers[j].Facility
	})
	if out.Receivers == nil {
		out.Receivers = []ReceiverLine{}
	}
	if out.Months == nil {
		out.Months = []MonthLine{}
	}
	if out.Audit.CorrectedEntries == nil {
		out.Audit.CorrectedEntries = []int{}
	}
	return out
}

// Balances reports whether the period's arithmetic closes: opening stock plus
// what was generated, less what was handed over, is the closing stock. It is
// true by construction and the test asserts it anyway — if it ever stops being
// true, a total has crept in somewhere that is not a replay.
func (r Return) Balances() bool {
	return r.OpeningStockGrams+r.TotalGeneratedGrams-r.TotalHandedOverGrams == r.ClosingStockGrams
}

// Years lists every year the register has entries in, newest first, so the
// interface can offer them rather than asking the user to remember.
func (l *Ledger) Years(basis PeriodBasis) []int {
	seen := map[int]bool{}
	for _, e := range l.Effective() {
		if e.On.Zero() {
			continue
		}
		year := e.On.Year
		if basis == FinancialYear && e.On.Month < 4 {
			year--
		}
		seen[year] = true
	}
	out := make([]int, 0, len(seen))
	for y := range seen {
		out = append(out, y)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(out)))
	return out
}
