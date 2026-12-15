package bmw

import (
	"testing"
	"time"
)

// gen is a daily generation entry, for brevity in the tables below.
func gen(on string, c Category, kg string) Entry {
	g, err := ParseKg(kg)
	if err != nil {
		panic(err)
	}
	return Entry{Kind: Generated, On: MustParseDate(on), Category: c, WeightGrams: g}
}

// hand is a handover entry to a named facility.
func hand(on string, c Category, kg string, rc Receiver) Entry {
	e := gen(on, c, kg)
	e.Kind = HandedOver
	e.Receiver = rc
	return e
}

var cbwtf = Receiver{
	Facility:      "Shree Common Bio-Medical Waste Treatment Facility",
	Authorisation: "CBWTF/2019/0147",
	Vehicle:       "KA-01-AB-1234",
	Collector:     "R. Shetty",
	ManifestRef:   "SH-2025-00831",
}

func mustAppend(t *testing.T, l *Ledger, e Entry) Entry {
	t.Helper()
	saved, err := l.Append(e)
	if err != nil {
		t.Fatalf("append %s %s on %s: %v", e.Kind, e.Category, e.On, err)
	}
	return saved
}

func TestAppendAssignsIDAndStamp(t *testing.T) {
	l := &Ledger{}
	first := mustAppend(t, l, gen("2025-03-02", Yellow, "1.250"))
	second := mustAppend(t, l, gen("2025-03-02", Red, "0.400"))
	if first.ID != 1 || second.ID != 2 {
		t.Fatalf("ids came out %d and %d, want 1 and 2", first.ID, second.ID)
	}
	if first.RecordedAt.IsZero() {
		t.Fatal("the register must stamp recordedAt itself")
	}
}

// TestAppendRefusesBackDating is the append-only guarantee at the door. A
// caller cannot choose when a line was written, and cannot choose its id, so a
// line cannot be slipped in behind one that is already there.
func TestAppendRefusesBackDating(t *testing.T) {
	l := &Ledger{}
	e := gen("2025-03-02", Yellow, "1.000")
	e.RecordedAt = time.Date(2020, time.January, 1, 0, 0, 0, 0, time.UTC)
	if _, err := l.Append(e); err == nil {
		t.Error("an entry arriving with its own recordedAt must be refused")
	}
	e = gen("2025-03-02", Yellow, "1.000")
	e.ID = 99
	if _, err := l.Append(e); err == nil {
		t.Error("an entry arriving with its own id must be refused")
	}
	if len(l.Entries) != 0 {
		t.Fatalf("a refused entry left %d lines behind; it must leave none", len(l.Entries))
	}
}

func TestAppendValidation(t *testing.T) {
	future := AddDays(Today(), 1)
	cases := []struct {
		name  string
		entry Entry
	}{
		{"no date", Entry{Kind: Generated, Category: Yellow, WeightGrams: 1000}},
		{"future date", Entry{Kind: Generated, On: future, Category: Yellow, WeightGrams: 1000}},
		{"unknown colour", Entry{Kind: Generated, On: Today(), Category: "green", WeightGrams: 1000}},
		{"unknown kind", Entry{Kind: "disposed", On: Today(), Category: Yellow, WeightGrams: 1000}},
		{"negative weight", Entry{Kind: Generated, On: Today(), Category: Yellow, WeightGrams: -1}},
		{"absurd weight", Entry{Kind: Generated, On: Today(), Category: Yellow, WeightGrams: MaxGrams + 1}},
		{"handover with no receiver", Entry{Kind: HandedOver, On: Today(), Category: Yellow, WeightGrams: 1000}},
		{"generation with a receiver", Entry{Kind: Generated, On: Today(), Category: Yellow, WeightGrams: 1000, Receiver: cbwtf}},
		{"void naming nothing", Entry{Kind: Generated, On: Today(), Category: Yellow, Void: true}},
	}
	for _, c := range cases {
		l := &Ledger{}
		if _, err := l.Append(c.entry); err == nil {
			t.Errorf("%s: must be refused", c.name)
		}
	}
}

func TestCorrectionRules(t *testing.T) {
	l := &Ledger{}
	original := mustAppend(t, l, gen("2025-03-02", Yellow, "1.250"))

	// A correction has to name a real entry.
	bad := gen("2025-03-02", Yellow, "2.000")
	bad.Supersedes = 999
	bad.Reason = "mis-weighed"
	if _, err := l.Append(bad); err == nil {
		t.Error("a correction of an entry that does not exist must be refused")
	}

	// A correction has to say why.
	silent := gen("2025-03-02", Yellow, "2.000")
	silent.Supersedes = original.ID
	if _, err := l.Append(silent); err == nil {
		t.Error("a correction with no reason must be refused")
	}

	// A correction cannot change the kind of entry.
	wrongKind := hand("2025-03-02", Yellow, "2.000", cbwtf)
	wrongKind.Supersedes = original.ID
	wrongKind.Reason = "it was a handover"
	if _, err := l.Append(wrongKind); err == nil {
		t.Error("a generation entry must not be correctable by a handover")
	}

	fix := gen("2025-03-02", Yellow, "2.000")
	fix.Supersedes = original.ID
	fix.Reason = "re-weighed on the calibrated scale"
	corrected := mustAppend(t, l, fix)

	// The original is still in the file.
	if _, ok := l.Find(original.ID); !ok {
		t.Fatal("the superseded entry must stay in the register")
	}
	if l.SupersededBy(original.ID) != corrected.ID {
		t.Fatalf("entry %d should be superseded by %d", original.ID, corrected.ID)
	}

	// And it cannot be corrected twice.
	again := gen("2025-03-02", Yellow, "3.000")
	again.Supersedes = original.ID
	again.Reason = "changed my mind"
	if _, err := l.Append(again); err == nil {
		t.Error("correcting an already-corrected entry must be refused and point at the correction")
	}

	// Correcting the correction is allowed, and the chain resolves to the tip.
	chain := gen("2025-03-02", Yellow, "2.100")
	chain.Supersedes = corrected.ID
	chain.Reason = "the scale was 100 g light"
	tip := mustAppend(t, l, chain)

	effective := l.Effective()
	if len(effective) != 1 || effective[0].ID != tip.ID {
		t.Fatalf("a chain of corrections must resolve to its tip; got %d entries standing", len(effective))
	}
	if got := l.Stock(MustParseDate("2025-12-31"))[Yellow]; got != 2100 {
		t.Fatalf("yellow stock = %s, want 2.100 kg", got)
	}
}

func TestVoidWithdrawsWithoutReplacing(t *testing.T) {
	l := &Ledger{}
	first := mustAppend(t, l, gen("2025-03-02", Red, "0.500"))
	duplicate := mustAppend(t, l, gen("2025-03-02", Red, "0.500"))

	void := Entry{Kind: Generated, On: MustParseDate("2025-03-02"), Category: Red,
		WeightGrams: 0, Supersedes: duplicate.ID, Void: true,
		Reason: "the same bag was booked twice"}
	saved := mustAppend(t, l, void)
	if saved.WeightGrams != 0 {
		t.Fatal("a void carries no weight of its own")
	}

	effective := l.Effective()
	if len(effective) != 1 || effective[0].ID != first.ID {
		t.Fatalf("after a void only the first entry stands; got %d", len(effective))
	}
	if got := l.Stock(MustParseDate("2025-03-02"))[Red]; got != 500 {
		t.Fatalf("red stock = %s, want 0.500 kg", got)
	}
	// Both the duplicate and the void are still in the file.
	if len(l.Entries) != 3 {
		t.Fatalf("the register holds %d lines, want all 3 — nothing is removed", len(l.Entries))
	}
}

func TestStockAndDayTotals(t *testing.T) {
	l := &Ledger{}
	mustAppend(t, l, gen("2025-03-02", Yellow, "1.250"))
	mustAppend(t, l, gen("2025-03-02", White, "0.080"))
	mustAppend(t, l, gen("2025-03-03", Yellow, "0.750"))
	mustAppend(t, l, hand("2025-03-04", Yellow, "2.000", cbwtf))

	if got := l.Stock(MustParseDate("2025-03-03"))[Yellow]; got != 2000 {
		t.Errorf("yellow stock on the 3rd = %s, want 2.000 kg", got)
	}
	if got := l.Stock(MustParseDate("2025-03-04"))[Yellow]; got != 0 {
		t.Errorf("yellow stock after the handover = %s, want 0.000 kg", got)
	}
	if got := l.Stock(MustParseDate("2025-03-04"))[Blue]; got != 0 {
		t.Errorf("blue never moved; stock = %s, want 0.000 kg", got)
	}

	generated, handedOver := l.DayTotals(MustParseDate("2025-03-02"))
	if generated[Yellow] != 1250 || generated[White] != 80 {
		t.Errorf("day totals on the 2nd: yellow %s white %s", generated[Yellow], generated[White])
	}
	if handedOver[Yellow] != 0 {
		t.Errorf("nothing was handed over on the 2nd, got %s", handedOver[Yellow])
	}
	// Every category appears, including the ones with nothing in them.
	if len(generated) != len(Categories()) {
		t.Errorf("day totals cover %d categories, want all %d", len(generated), len(Categories()))
	}
}

func TestRowsShowEveryLine(t *testing.T) {
	l := &Ledger{}
	original := mustAppend(t, l, gen("2025-03-02", Yellow, "1.000"))
	fix := gen("2025-03-02", Yellow, "1.400")
	fix.Supersedes = original.ID
	fix.Reason = "re-weighed"
	mustAppend(t, l, fix)

	rows := l.Rows()
	if len(rows) != 2 {
		t.Fatalf("Rows() returned %d, want both lines", len(rows))
	}
	if rows[0].ID != 2 || !rows[0].Stands {
		t.Errorf("newest row should be the correction and should stand: %+v", rows[0])
	}
	if rows[1].Stands || rows[1].SupersededBy != 2 {
		t.Errorf("the original should be marked superseded by 2: %+v", rows[1])
	}
	if rows[1].Status == "" || rows[0].Status == "" {
		t.Error("every row carries a status in words")
	}
}

func TestWrittenUpLate(t *testing.T) {
	l := &Ledger{}
	yesterday := mustAppend(t, l, gen(AddDays(Today(), -3).String(), Yellow, "1.000"))
	if !yesterday.WrittenUpLate() {
		t.Error("a line recording a day three days ago was written up late and should say so")
	}
	today := mustAppend(t, l, gen(Today().String(), Yellow, "1.000"))
	if today.WrittenUpLate() {
		t.Error("a line recording today was not written up late")
	}
}
