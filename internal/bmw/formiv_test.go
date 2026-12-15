package bmw

import (
	"strings"
	"testing"
)

func testOccupier() Occupier {
	return Occupier{
		Name:              "Sunrise Clinic",
		AuthorisedPerson:  "Dr A. Rao",
		Designation:       "Proprietor",
		Address:           "14, 4th Main, Jayanagar, Bengaluru 560011",
		FacilityAddress:   "14, 4th Main, Jayanagar, Bengaluru 560011",
		Telephone:         "080 2222 3333",
		Email:             "clinic@example.invalid",
		Ownership:         "Private",
		Authorisation:     "KSPCB/BMW/2023/4412",
		ValidUntil:        MustParseDate("2028-03-31"),
		Beds:              0,
		Category:          "Clinic",
		Authority:         "Karnataka State Pollution Control Board",
		State:             "Karnataka",
		Emergency:         "Dr A. Rao, 14 4th Main Jayanagar, 080 2222 3333",
		ConsentValidUntil: MustParseDate("2027-06-30"),
	}
}

// TestSheetFollowsFormIV checks the worksheet against the prescribed field
// list: twelve numbered items, in order, with item 4's five quantity lines.
func TestSheetFollowsFormIV(t *testing.T) {
	l := build(t, []scriptStep{
		step(gen("2025-01-06", Yellow, "2.400")),
		step(gen("2025-01-06", White, "0.065")),
		step(gen("2025-01-06", General, "5.000")),
		step(hand("2025-01-08", Yellow, "2.400", cbwtf)),
	})
	ret := l.AnnualReturn(2025, DefaultParams())
	sheet := AnnualReportSheet(ret, testOccupier(), DefaultParams())

	// Items 1 to 12, in the form's order.
	wantOrder := []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12"}
	got := make([]string, 0, len(sheet))
	for _, section := range sheet {
		got = append(got, section.Number)
	}
	for i, want := range wantOrder {
		if i >= len(got) || got[i] != want {
			t.Fatalf("section %d is %v, want item %s — the worksheet follows the form's own order", i, got, want)
		}
	}

	byNumber := map[string]FormSection{}
	for _, section := range sheet {
		byNumber[section.Number] = section
	}

	// Item 1 carries the eleven sub-items of "Particulars of the Occupier".
	if n := len(byNumber["1"].Items); n != 11 {
		t.Errorf("item 1 carries %d sub-items, want the eleven of Form IV", n)
	}
	if !strings.Contains(byNumber["1"].Items[0].Label, "authorised person") {
		t.Errorf("item 1(i) is %q, want the authorised person", byNumber["1"].Items[0].Label)
	}

	// Item 4 asks for the four colours and General Solid waste.
	quantities := byNumber["4"]
	if !strings.Contains(quantities.Title, "Kg per annum") {
		t.Errorf("item 4 title is %q", quantities.Title)
	}
	var labels []string
	for _, item := range quantities.Items {
		labels = append(labels, item.Label)
	}
	joined := strings.Join(labels, " | ")
	for _, want := range []string{"Yellow Category", "Red Category", "White (Translucent) Category", "Blue Category", "General Solid waste Category"} {
		if !strings.Contains(joined, want) {
			t.Errorf("item 4 is missing %q; it has %s", want, joined)
		}
	}
	// And the figures are derived, not typed.
	for _, item := range quantities.Items {
		if item.Source != FromRegister {
			t.Errorf("item %s is sourced %q, want the register", item.Number, item.Source)
		}
	}
	if quantities.Items[0].Value != "2.400 kg generated" {
		t.Errorf("yellow generated = %q, want 2.400 kg", quantities.Items[0].Value)
	}

	// Item 3 is the common facility's own section and is marked as such for a
	// clinic rather than being left to look unanswered.
	for _, item := range byNumber["3"].Items {
		if item.Source != NotApplicable {
			t.Errorf("item %s should be marked not applicable to a health care facility", item.Number)
		}
	}
}

func TestSheetSaysWhatItDoesNotHold(t *testing.T) {
	l := &Ledger{}
	sheet := AnnualReportSheet(l.AnnualReturn(2025, DefaultParams()), Occupier{}, DefaultParams())

	var missing, notHeld int
	for _, section := range sheet {
		for _, item := range section.Items {
			if item.Missing {
				missing++
				if !strings.Contains(item.Value, "not supplied") && !strings.Contains(item.Value, "no handover") {
					t.Errorf("item %s is missing but reads %q", item.Number, item.Value)
				}
			}
			if item.Source == NotHeld {
				notHeld++
				if !strings.Contains(item.Value, "prescribed form") {
					t.Errorf("item %s is not held but reads %q", item.Number, item.Value)
				}
			}
			if item.Value == "" {
				t.Errorf("item %s came out blank; every line says something", item.Number)
			}
		}
	}
	if missing == 0 {
		t.Error("an empty occupier record should show missing particulars, not blanks")
	}
	if notHeld == 0 {
		t.Error("the items the register does not hold must say so")
	}
}

func TestMonthlyAverageIsExact(t *testing.T) {
	// 12 kg across a calendar year is exactly 1 kg a month.
	l := build(t, []scriptStep{step(gen("2025-05-05", Yellow, "12.000"))})
	ret := l.AnnualReturn(2025, DefaultParams())
	sheet := AnnualReportSheet(ret, testOccupier(), DefaultParams())
	var line string
	for _, section := range sheet {
		for _, item := range section.Items {
			if strings.Contains(item.Label, "Monthly average") {
				line = item.Value
			}
		}
	}
	if !strings.HasPrefix(line, "1.000 kg per month over 12 months") {
		t.Errorf("monthly average = %q, want 1.000 kg per month over 12 months", line)
	}
}

// TestLabelFollowsScheduleIVPartB checks the transport label against the only
// prescribed artefact that travels with a consignment.
func TestLabelFollowsScheduleIVPartB(t *testing.T) {
	occupier := testOccupier()
	l := build(t, []scriptStep{
		step(gen("2025-08-09", Yellow, "1.000")),
		step(gen("2025-08-10", Yellow, "1.450")),
		step(gen("2025-08-11", White, "0.085")),
		step(hand("2025-08-12", Yellow, "2.450", cbwtf)),
		step(hand("2025-08-12", White, "0.085", cbwtf)),
	})
	m := l.Manifests(Date{}, Date{})[0]
	label := m.Label(occupier, l)

	if label.Citation != TransportLabelCitation {
		t.Errorf("citation = %q", label.Citation)
	}
	if label.Day != 12 || label.Month != 8 || label.Year != 2025 {
		t.Errorf("day/month/year = %d/%d/%d, want 12/8/2025", label.Day, label.Month, label.Year)
	}
	// The oldest day still unhanded is the date of generation, and the span is
	// shown because there was more than one day on the consignment.
	if label.DateOfGeneration.String() != "2025-08-09" {
		t.Errorf("date of generation = %q, want 2025-08-09", label.DateOfGeneration)
	}
	if label.GenerationSpan != "2025-08-09 to 2025-08-11" {
		t.Errorf("generation span = %q", label.GenerationSpan)
	}
	if label.Categories != "Yellow, White (Translucent)" {
		t.Errorf("waste category line = %q", label.Categories)
	}
	if label.SenderName != occupier.Name || label.SenderAddress != occupier.FacilityAddress {
		t.Errorf("sender = %q / %q", label.SenderName, label.SenderAddress)
	}
	if label.ReceiverName != cbwtf.Facility || label.ReceiverContact != cbwtf.Collector {
		t.Errorf("receiver = %q / %q", label.ReceiverName, label.ReceiverContact)
	}
	if label.Emergency != occupier.Emergency {
		t.Errorf("emergency contact = %q", label.Emergency)
	}
	if label.Note != TransportLabelNote {
		t.Errorf("note = %q", label.Note)
	}
	if label.TotalKg != "2.535" {
		t.Errorf("total = %q kg, want 2.535", label.TotalKg)
	}
}

// TestLabelSpanStopsAtTheLastCollection: waste generated before the previous
// handover is not on this consignment, so the date of generation does not reach
// back past it.
func TestLabelSpanStopsAtTheLastCollection(t *testing.T) {
	l := build(t, []scriptStep{
		step(gen("2025-08-01", Yellow, "1.000")),
		step(hand("2025-08-05", Yellow, "1.000", cbwtf)),
		step(gen("2025-08-07", Yellow, "1.200")),
		step(hand("2025-08-12", Yellow, "1.200", cbwtf)),
	})
	manifests := l.Manifests(Date{}, Date{})
	if len(manifests) != 2 {
		t.Fatalf("two collections, got %d", len(manifests))
	}
	label := manifests[0].Label(testOccupier(), l) // newest first
	if label.DateOfGeneration.String() != "2025-08-07" {
		t.Errorf("date of generation = %q, want 2025-08-07 — the 1 August bag went on the earlier collection",
			label.DateOfGeneration)
	}
	if label.GenerationSpan != "" {
		t.Errorf("one day of waste needs no span, got %q", label.GenerationSpan)
	}
}

func TestLabelLeavesUnsuppliedFieldsEmpty(t *testing.T) {
	l := build(t, []scriptStep{
		step(hand("2025-08-12", Yellow, "1.000", Receiver{Facility: "Nagara CBWTF"})),
	})
	label := l.Manifests(Date{}, Date{})[0].Label(Occupier{}, l)
	if label.SenderName != "" || label.Emergency != "" || label.ReceiverContact != "" {
		t.Errorf("an unsupplied label field must stay empty, not be invented: %+v", label)
	}
	if label.ReceiverName != "Nagara CBWTF" {
		t.Errorf("receiver = %q", label.ReceiverName)
	}
}

func TestFormIVSourcingIsDeclared(t *testing.T) {
	if !FormIVLayoutSourced {
		t.Error("the field list follows the prescribed form, so this must say so")
	}
	for _, needle := range []string{"worksheet", "not a facsimile", "rule 13", "transcribe"} {
		if !strings.Contains(FormIVWorkingLayoutNotice, needle) {
			t.Errorf("the notice must say %q: %q", needle, FormIVWorkingLayoutNotice)
		}
	}
	if !strings.Contains(FormIVCitation, "rule 13") {
		t.Errorf("citation = %q", FormIVCitation)
	}
}
