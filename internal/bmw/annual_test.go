package bmw

import (
	"strings"
	"testing"
	"time"
)

// The derivation tests all work on the same shape of register: a small clinic
// that generates waste through the year and hands it to one common facility.
// Each case builds the register from a script of entries, derives the return,
// and checks every category — including the ones that never produced anything.

type scriptStep struct {
	// One of: an entry to append, or a correction of an earlier one.
	entry      Entry
	supersedes int    // the 1-based position in the script, not an entry id
	reason     string //
	void       bool   //
}

func step(e Entry) scriptStep { return scriptStep{entry: e} }

func correct(position int, reason string, e Entry) scriptStep {
	return scriptStep{entry: e, supersedes: position, reason: reason}
}

func voidStep(position int, reason string, e Entry) scriptStep {
	return scriptStep{entry: e, supersedes: position, reason: reason, void: true}
}

// build replays a script into a ledger, resolving the script positions into the
// entry ids the ledger assigned. The indirection is what lets a table say
// "correct the third thing I did" without knowing the ids.
func build(t *testing.T, script []scriptStep) *Ledger {
	t.Helper()
	l := &Ledger{}
	ids := make([]int, 0, len(script))
	for i, s := range script {
		e := s.entry
		if s.supersedes != 0 {
			if s.supersedes > len(ids) {
				t.Fatalf("script step %d corrects step %d, which has not happened yet", i+1, s.supersedes)
			}
			e.Supersedes = ids[s.supersedes-1]
			e.Reason = s.reason
			e.Void = s.void
		}
		saved, err := l.Append(e)
		if err != nil {
			t.Fatalf("script step %d: %v", i+1, err)
		}
		ids = append(ids, saved.ID)
	}
	return l
}

// want is the expected per-category outcome of a derivation.
type want struct {
	generatedKg  string
	handedOverKg string
	closingKg    string
	entries      int
	days         int
}

func TestAnnualReturnDerivation(t *testing.T) {
	cases := []struct {
		name   string
		year   int
		basis  PeriodBasis
		script []scriptStep
		want   map[Category]want
		// Totals across all categories.
		totalGeneratedKg  string
		totalHandedOverKg string
		corrections       int
		superseded        int
		voided            int
	}{
		{
			name:  "a quiet year in one category, four empty",
			year:  2025,
			basis: CalendarYear,
			script: []scriptStep{
				step(gen("2025-02-03", Yellow, "1.250")),
				step(gen("2025-02-04", Yellow, "0.750")),
				step(hand("2025-02-05", Yellow, "2.000", cbwtf)),
			},
			want: map[Category]want{
				Yellow: {generatedKg: "2.000", handedOverKg: "2.000", closingKg: "0.000", entries: 2, days: 2},
				// A category with no waste at all is a nought on the return,
				// never a missing line.
				Red:     {generatedKg: "0.000", handedOverKg: "0.000", closingKg: "0.000"},
				White:   {generatedKg: "0.000", handedOverKg: "0.000", closingKg: "0.000"},
				Blue:    {generatedKg: "0.000", handedOverKg: "0.000", closingKg: "0.000"},
				General: {generatedKg: "0.000", handedOverKg: "0.000", closingKg: "0.000"},
			},
			totalGeneratedKg:  "2.000",
			totalHandedOverKg: "2.000",
		},
		{
			name:  "all four categories, waste still on the premises at year end",
			year:  2025,
			basis: CalendarYear,
			script: []scriptStep{
				step(gen("2025-01-06", Yellow, "2.400")),
				step(gen("2025-01-06", Red, "0.900")),
				step(gen("2025-01-06", White, "0.065")),
				step(gen("2025-01-06", Blue, "0.300")),
				step(hand("2025-01-08", Yellow, "2.400", cbwtf)),
				step(hand("2025-01-08", Red, "0.900", cbwtf)),
				// The sharps container and the glass box were not full, so they
				// stayed in the store over the year end.
			},
			want: map[Category]want{
				Yellow:  {generatedKg: "2.400", handedOverKg: "2.400", closingKg: "0.000", entries: 1, days: 1},
				Red:     {generatedKg: "0.900", handedOverKg: "0.900", closingKg: "0.000", entries: 1, days: 1},
				White:   {generatedKg: "0.065", handedOverKg: "0.000", closingKg: "0.065", entries: 1, days: 1},
				Blue:    {generatedKg: "0.300", handedOverKg: "0.000", closingKg: "0.300", entries: 1, days: 1},
				General: {generatedKg: "0.000", handedOverKg: "0.000", closingKg: "0.000"},
			},
			totalGeneratedKg:  "3.665",
			totalHandedOverKg: "3.300",
		},
		{
			name:  "a mid-year correction moves the year total, not a second set of books",
			year:  2025,
			basis: CalendarYear,
			script: []scriptStep{
				step(gen("2025-03-11", Yellow, "1.000")),
				step(gen("2025-06-02", Yellow, "4.000")),
				step(gen("2025-09-14", Yellow, "2.000")),
				// In November somebody notices the June bag was weighed with
				// the trolley on the scale. The June figure is corrected, in
				// November, and the year total has to move with it.
				correct(2, "weighed with the trolley on the scale; re-weighed from the log", gen("2025-06-02", Yellow, "3.250")),
			},
			want: map[Category]want{
				Yellow:  {generatedKg: "6.250", handedOverKg: "0.000", closingKg: "6.250", entries: 3, days: 3},
				Red:     {generatedKg: "0.000", handedOverKg: "0.000", closingKg: "0.000"},
				White:   {generatedKg: "0.000", handedOverKg: "0.000", closingKg: "0.000"},
				Blue:    {generatedKg: "0.000", handedOverKg: "0.000", closingKg: "0.000"},
				General: {generatedKg: "0.000", handedOverKg: "0.000", closingKg: "0.000"},
			},
			totalGeneratedKg:  "6.250",
			totalHandedOverKg: "0.000",
			corrections:       1,
			superseded:        1,
		},
		{
			name:  "a mid-year handover booked twice, withdrawn as void",
			year:  2025,
			basis: CalendarYear,
			script: []scriptStep{
				step(gen("2025-05-04", Red, "1.500")),
				step(hand("2025-05-06", Red, "1.500", cbwtf)),
				step(hand("2025-05-06", Red, "1.500", cbwtf)), // the same collection, entered twice
				voidStep(3, "the same collection was entered twice", Entry{
					Kind: HandedOver, On: MustParseDate("2025-05-06"), Category: Red, Receiver: cbwtf,
				}),
			},
			want: map[Category]want{
				Yellow:  {generatedKg: "0.000", handedOverKg: "0.000", closingKg: "0.000"},
				Red:     {generatedKg: "1.500", handedOverKg: "1.500", closingKg: "0.000", entries: 1, days: 1},
				White:   {generatedKg: "0.000", handedOverKg: "0.000", closingKg: "0.000"},
				Blue:    {generatedKg: "0.000", handedOverKg: "0.000", closingKg: "0.000"},
				General: {generatedKg: "0.000", handedOverKg: "0.000", closingKg: "0.000"},
			},
			totalGeneratedKg:  "1.500",
			totalHandedOverKg: "1.500",
			voided:            1,
			superseded:        1,
		},
		{
			name:  "a correction chain resolves to its tip and counts once",
			year:  2025,
			basis: CalendarYear,
			script: []scriptStep{
				step(gen("2025-04-01", White, "0.120")),
				correct(1, "first re-weigh", gen("2025-04-01", White, "0.140")),
				correct(2, "second re-weigh on the calibrated scale", gen("2025-04-01", White, "0.135")),
			},
			want: map[Category]want{
				Yellow:  {generatedKg: "0.000", handedOverKg: "0.000", closingKg: "0.000"},
				Red:     {generatedKg: "0.000", handedOverKg: "0.000", closingKg: "0.000"},
				White:   {generatedKg: "0.135", handedOverKg: "0.000", closingKg: "0.135", entries: 1, days: 1},
				Blue:    {generatedKg: "0.000", handedOverKg: "0.000", closingKg: "0.000"},
				General: {generatedKg: "0.000", handedOverKg: "0.000", closingKg: "0.000"},
			},
			totalGeneratedKg:  "0.135",
			totalHandedOverKg: "0.000",
			// One correction stands — the tip of the chain. Two earlier lines
			// were superseded, the original and the first re-weigh, and both
			// are still in the register.
			corrections: 1,
			superseded:  2,
		},
		{
			name:  "the financial year basis puts January in the previous period",
			year:  2024,
			basis: FinancialYear,
			script: []scriptStep{
				step(gen("2024-03-30", Yellow, "9.000")), // FY 2023–24: outside this period
				step(gen("2024-04-01", Yellow, "1.000")), // the first day of FY 2024–25
				step(gen("2025-01-15", Yellow, "2.000")), // still FY 2024–25
				step(gen("2025-04-02", Yellow, "7.000")), // FY 2025–26: outside
			},
			want: map[Category]want{
				Yellow:  {generatedKg: "3.000", handedOverKg: "0.000", closingKg: "12.000", entries: 2, days: 2},
				Red:     {generatedKg: "0.000", handedOverKg: "0.000", closingKg: "0.000"},
				White:   {generatedKg: "0.000", handedOverKg: "0.000", closingKg: "0.000"},
				Blue:    {generatedKg: "0.000", handedOverKg: "0.000", closingKg: "0.000"},
				General: {generatedKg: "0.000", handedOverKg: "0.000", closingKg: "0.000"},
			},
			totalGeneratedKg:  "3.000",
			totalHandedOverKg: "0.000",
		},
		{
			name:              "an empty register returns five noughts, not nothing",
			year:              2025,
			basis:             CalendarYear,
			script:            nil,
			totalGeneratedKg:  "0.000",
			totalHandedOverKg: "0.000",
			want: map[Category]want{
				Yellow:  {generatedKg: "0.000", handedOverKg: "0.000", closingKg: "0.000"},
				Red:     {generatedKg: "0.000", handedOverKg: "0.000", closingKg: "0.000"},
				White:   {generatedKg: "0.000", handedOverKg: "0.000", closingKg: "0.000"},
				Blue:    {generatedKg: "0.000", handedOverKg: "0.000", closingKg: "0.000"},
				General: {generatedKg: "0.000", handedOverKg: "0.000", closingKg: "0.000"},
			},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := build(t, c.script)
			got := l.AnnualReturn(c.year, Params{ReturnPeriod: c.basis})

			if len(got.Lines) != len(Categories()) {
				t.Fatalf("the return carries %d category lines, want all %d", len(got.Lines), len(Categories()))
			}
			for _, line := range got.Lines {
				w, ok := c.want[line.Category]
				if !ok {
					t.Fatalf("no expectation set for %s", line.Label)
				}
				if line.GeneratedKg != w.generatedKg {
					t.Errorf("%s generated = %s kg, want %s kg", line.Label, line.GeneratedKg, w.generatedKg)
				}
				if line.HandedOverKg != w.handedOverKg {
					t.Errorf("%s handed over = %s kg, want %s kg", line.Label, line.HandedOverKg, w.handedOverKg)
				}
				if line.ClosingKg != w.closingKg {
					t.Errorf("%s on premises at period end = %s kg, want %s kg", line.Label, line.ClosingKg, w.closingKg)
				}
				if line.Entries != w.entries {
					t.Errorf("%s generation entries = %d, want %d", line.Label, line.Entries, w.entries)
				}
				if line.Days != w.days {
					t.Errorf("%s days with an entry = %d, want %d", line.Label, line.Days, w.days)
				}
			}
			if got.TotalGeneratedKg != c.totalGeneratedKg {
				t.Errorf("total generated = %s kg, want %s kg", got.TotalGeneratedKg, c.totalGeneratedKg)
			}
			if got.TotalHandedOverKg != c.totalHandedOverKg {
				t.Errorf("total handed over = %s kg, want %s kg", got.TotalHandedOverKg, c.totalHandedOverKg)
			}
			if got.Audit.Corrections != c.corrections {
				t.Errorf("corrections = %d, want %d", got.Audit.Corrections, c.corrections)
			}
			if got.Audit.Superseded != c.superseded {
				t.Errorf("superseded lines = %d, want %d", got.Audit.Superseded, c.superseded)
			}
			if got.Audit.Voided != c.voided {
				t.Errorf("voided lines = %d, want %d", got.Audit.Voided, c.voided)
			}
			if !got.Balances() {
				t.Errorf("opening %s + generated %s − handed over %s ≠ closing %s",
					got.OpeningStockGrams, got.TotalGeneratedGrams, got.TotalHandedOverGrams, got.ClosingStockGrams)
			}
		})
	}
}

// TestReturnIsPureReplay is the property the whole design turns on: the return
// is a function of the entries and of nothing else. Derive it, derive it again
// from a ledger rebuilt line by line from the same entries, and the two have to
// agree to the gram — because if a total were being carried anywhere, the
// second one would not.
func TestReturnIsPureReplay(t *testing.T) {
	original := build(t, []scriptStep{
		step(gen("2025-01-09", Yellow, "1.250")),
		step(gen("2025-01-09", White, "0.045")),
		step(hand("2025-01-10", Yellow, "1.250", cbwtf)),
		step(gen("2025-07-19", Red, "0.800")),
		correct(4, "bag re-weighed", gen("2025-07-19", Red, "0.850")),
		step(gen("2025-11-30", Blue, "0.600")),
	})

	first := original.AnnualReturn(2025, DefaultParams())
	second := original.AnnualReturn(2025, DefaultParams())
	if first.TotalGeneratedGrams != second.TotalGeneratedGrams {
		t.Fatal("deriving the return twice gave two answers")
	}

	// Rebuild from the same lines, in the same order, through the same door.
	rebuilt := &Ledger{Entries: append([]Entry(nil), original.Entries...)}
	third := rebuilt.AnnualReturn(2025, DefaultParams())
	if third.TotalGeneratedGrams != first.TotalGeneratedGrams ||
		third.TotalHandedOverGrams != first.TotalHandedOverGrams ||
		third.ClosingStockGrams != first.ClosingStockGrams {
		t.Fatalf("a rebuilt register derived a different return: %s vs %s generated",
			third.TotalGeneratedGrams, first.TotalGeneratedGrams)
	}
	for i := range first.Lines {
		if first.Lines[i].GeneratedGrams != third.Lines[i].GeneratedGrams {
			t.Errorf("%s: %s vs %s", first.Lines[i].Label,
				first.Lines[i].GeneratedGrams, third.Lines[i].GeneratedGrams)
		}
	}
}

// TestCorrectionEnteredLaterMovesTheEarlierMonth checks the thing a running
// total gets wrong: a correction written in November has to change the March
// figure, not the November one.
func TestCorrectionEnteredLaterMovesTheEarlierMonth(t *testing.T) {
	l := build(t, []scriptStep{
		step(gen("2025-03-11", Yellow, "1.000")),
		step(gen("2025-11-04", Yellow, "1.000")),
		correct(1, "March bag re-weighed from the ward log", gen("2025-03-11", Yellow, "2.500")),
	})
	got := l.AnnualReturn(2025, DefaultParams())

	months := map[string]MonthLine{}
	for _, m := range got.Months {
		months[m.Month] = m
	}
	if len(months) != 2 {
		t.Fatalf("the return shows %d months, want March and November only", len(months))
	}
	if march := months["2025-03"]; march.GeneratedKg != "2.500" {
		t.Errorf("March = %s kg, want 2.500 kg — the correction belongs in the month it corrects", march.GeneratedKg)
	}
	if nov := months["2025-11"]; nov.GeneratedKg != "1.000" {
		t.Errorf("November = %s kg, want 1.000 kg — the correction must not land in the month it was written", nov.GeneratedKg)
	}
}

// TestOpeningStockCarriesOver checks that a register which has been running for
// years opens the period where it actually stood, so the arithmetic on the
// return closes.
func TestOpeningStockCarriesOver(t *testing.T) {
	l := build(t, []scriptStep{
		step(gen("2024-12-29", Blue, "0.400")), // generated in the old year
		step(hand("2025-01-03", Blue, "0.400", cbwtf)),
	})
	got := l.AnnualReturn(2025, DefaultParams())
	if got.OpeningStockGrams != 400 {
		t.Errorf("opening stock = %s, want 0.400 kg carried in from December", got.OpeningStockGrams)
	}
	if got.TotalGeneratedGrams != 0 {
		t.Errorf("nothing was generated in 2025; got %s", got.TotalGeneratedGrams)
	}
	if got.TotalHandedOverGrams != 400 {
		t.Errorf("handed over in 2025 = %s, want 0.400 kg", got.TotalHandedOverGrams)
	}
	if got.ClosingStockGrams != 0 {
		t.Errorf("closing stock = %s, want nought", got.ClosingStockGrams)
	}
	if !got.Balances() {
		t.Error("opening + generated − handed over must equal closing")
	}
}

func TestReceiverSummary(t *testing.T) {
	other := Receiver{Facility: "Nagara CBWTF", Authorisation: "PCB/BMW/2021/88", Vehicle: "KA-05-ZZ-9090"}
	l := build(t, []scriptStep{
		step(gen("2025-02-02", Yellow, "3.000")),
		step(hand("2025-02-03", Yellow, "1.000", cbwtf)),
		step(hand("2025-02-03", Red, "0.500", cbwtf)), // the same visit: one handover, two bags
		step(hand("2025-02-10", Yellow, "2.000", other)),
	})
	got := l.AnnualReturn(2025, DefaultParams())
	if len(got.Receivers) != 2 {
		t.Fatalf("the return lists %d facilities, want 2", len(got.Receivers))
	}
	byName := map[string]ReceiverLine{}
	for _, r := range got.Receivers {
		byName[r.Facility] = r
	}
	if r := byName[cbwtf.Facility]; r.Handovers != 1 || r.WeightKg != "1.500" {
		t.Errorf("%s: %d handovers of %s kg, want 1 of 1.500", r.Facility, r.Handovers, r.WeightKg)
	}
	if r := byName[other.Facility]; r.Handovers != 1 || r.WeightKg != "2.000" {
		t.Errorf("%s: %d handovers of %s kg, want 1 of 2.000", r.Facility, r.Handovers, r.WeightKg)
	}
	if byName[other.Facility].Authorisation != other.Authorisation {
		t.Error("the facility's authorisation number must come back exactly as recorded")
	}
}

func TestDueDate(t *testing.T) {
	l := &Ledger{}

	// Rule 13(1): the annual report goes to the prescribed authority in Form IV
	// on or before the 30th June of every year, for the period from January to
	// December of the preceding year. So the return for calendar 2025 is due on
	// 30 June 2026 — after the period it reports, never inside it.
	got := l.AnnualReturn(2025, DefaultParams())
	if !got.DueKnown || got.DueOn.String() != "2026-06-30" {
		t.Errorf("due date = %q (known %v), want 2026-06-30 from rule 13(1)", got.DueOn, got.DueKnown)
	}
	if DefaultParams().RetentionYears != 5 {
		t.Errorf("retention = %d years, want the five of rule 14(1)", DefaultParams().RetentionYears)
	}

	// Cleared by the occupier, the tool says it does not know rather than
	// printing a date nobody confirmed.
	cleared := Params{ReturnPeriod: CalendarYear}
	got = l.AnnualReturn(2025, cleared)
	if got.DueKnown {
		t.Error("a cleared deadline must not be filled back in")
	}
	if got.DueOn.String() != "" {
		t.Errorf("a cleared due date must stay empty, got %q", got.DueOn)
	}
	if !strings.Contains(dueText(got), "check current rules") {
		t.Errorf("a cleared due date must say so: %q", dueText(got))
	}

	// A financial year 2025–26 closes on 31 March 2026, so a June deadline is
	// June 2026 — the same year the period ended in.
	fy := Params{ReturnPeriod: FinancialYear, ReturnDueDay: 30, ReturnDueMonth: time.June}
	got = l.AnnualReturn(2025, fy)
	if got.DueOn.String() != "2026-06-30" {
		t.Errorf("FY 2025–26 due date = %q, want 2026-06-30", got.DueOn)
	}

	// A deadline in a month that has already gone by when the period closes
	// falls in the year after: a February deadline on a year ending in March.
	feb := Params{ReturnPeriod: FinancialYear, ReturnDueDay: 28, ReturnDueMonth: time.February}
	got = l.AnnualReturn(2025, feb)
	if got.DueOn.String() != "2027-02-28" {
		t.Errorf("FY 2025–26 with a February deadline = %q, want 2027-02-28", got.DueOn)
	}

	// A day that does not exist in the month is refused rather than rolled.
	bad := Params{ReturnPeriod: CalendarYear, ReturnDueDay: 31, ReturnDueMonth: time.June}
	if got = l.AnnualReturn(2025, bad); got.DueKnown {
		t.Errorf("30 June has no 31st; got %q", got.DueOn)
	}
}

func TestYears(t *testing.T) {
	l := build(t, []scriptStep{
		step(gen("2024-02-02", Yellow, "1.000")),
		step(gen("2025-02-02", Yellow, "1.000")),
		step(gen("2025-03-02", Yellow, "1.000")),
	})
	if got := l.Years(CalendarYear); len(got) != 2 || got[0] != 2025 || got[1] != 2024 {
		t.Errorf("calendar years = %v, want [2025 2024]", got)
	}
	// On a financial-year basis, February 2024 belongs to FY 2023–24.
	if got := l.Years(FinancialYear); len(got) != 2 || got[0] != 2024 || got[1] != 2023 {
		t.Errorf("financial years = %v, want [2024 2023]", got)
	}
}
