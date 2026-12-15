package bmw

import (
	"strings"
	"testing"
)

// TestManifestRoundTrip is the handover record's whole job: what the clinic
// typed is what the note says, to the gram and to the character. A manifest is
// signed by two parties and reconciled by a third, so a field that comes back
// trimmed, rounded or re-cased is a defect, not a nicety.
func TestManifestRoundTrip(t *testing.T) {
	receiver := Receiver{
		Facility:      "Shree Common Bio-Medical Waste Treatment Facility",
		Authorisation: "CBWTF/2019/0147",
		Vehicle:       "KA-01-AB-1234",
		Collector:     "R. Shetty",
		ManifestRef:   "SH-2025-00831",
	}
	l := build(t, []scriptStep{
		step(gen("2025-08-11", Yellow, "2.450")),
		step(gen("2025-08-11", White, "0.085")),
		step(hand("2025-08-12", Yellow, "2.450", receiver)),
		step(hand("2025-08-12", White, "0.085", receiver)),
	})

	manifests := l.Manifests(MustParseDate("2025-08-12"), MustParseDate("2025-08-12"))
	if len(manifests) != 1 {
		t.Fatalf("one visit by one vehicle is one manifest; got %d", len(manifests))
	}
	m := manifests[0]

	if m.On.String() != "2025-08-12" {
		t.Errorf("handover date = %q, want 2025-08-12", m.On)
	}
	if m.Receiver != receiver {
		t.Errorf("receiver came back as %+v, want %+v", m.Receiver, receiver)
	}
	if m.TotalGrams != 2535 || m.TotalKg != "2.535" {
		t.Errorf("total = %d g / %q, want 2535 g / \"2.535\"", m.TotalGrams, m.TotalKg)
	}
	if len(m.Lines) != 2 {
		t.Fatalf("the note carries %d category lines, want 2 — only what moved", len(m.Lines))
	}
	// Lines come out in Schedule I order, so yellow before white.
	if m.Lines[0].Category != Yellow || m.Lines[1].Category != White {
		t.Errorf("lines out of order: %s then %s", m.Lines[0].Category, m.Lines[1].Category)
	}
	if m.Lines[0].WeightGrams != 2450 || m.Lines[0].WeightKg != "2.450" {
		t.Errorf("yellow line = %d g / %q, want 2450 g / \"2.450\"", m.Lines[0].WeightGrams, m.Lines[0].WeightKg)
	}
	if m.Lines[1].WeightGrams != 85 || m.Lines[1].WeightKg != "0.085" {
		t.Errorf("white line = %d g / %q, want 85 g / \"0.085\"", m.Lines[1].WeightGrams, m.Lines[1].WeightKg)
	}
	if len(m.EntryIDs) != 2 {
		t.Errorf("the note names %d register entries, want 2", len(m.EntryIDs))
	}
	if m.Corrected {
		t.Error("nothing was corrected on this handover")
	}
}

// TestManifestSplitsByVehicle: two vehicles on the same day from the same
// facility are two handovers and two notes, because each one was signed for
// separately.
func TestManifestSplitsByVehicle(t *testing.T) {
	morning := cbwtf
	afternoon := cbwtf
	afternoon.Vehicle = "KA-01-CD-5678"
	afternoon.ManifestRef = "SH-2025-00832"

	l := build(t, []scriptStep{
		step(hand("2025-08-12", Yellow, "4.000", morning)),
		step(hand("2025-08-12", Red, "1.000", afternoon)),
	})
	manifests := l.Manifests(Date{}, Date{})
	if len(manifests) != 2 {
		t.Fatalf("two vehicles on one day are two notes; got %d", len(manifests))
	}
}

// TestManifestShowsACorrection: a handover figure that was corrected shows the
// corrected weight and is flagged as having been corrected, so the note never
// silently differs from the one the collector signed.
func TestManifestShowsACorrection(t *testing.T) {
	l := build(t, []scriptStep{
		step(hand("2025-08-12", Yellow, "4.000", cbwtf)),
		correct(1, "the facility's weighbridge read 3.820 kg; corrected to theirs", hand("2025-08-12", Yellow, "3.820", cbwtf)),
	})
	m, err := l.Manifest(MustParseDate("2025-08-12"), cbwtf.Facility, cbwtf.Vehicle)
	if err != nil {
		t.Fatal(err)
	}
	if m.TotalKg != "3.820" {
		t.Errorf("manifest total = %s kg, want the corrected 3.820 kg", m.TotalKg)
	}
	if !m.Corrected {
		t.Error("a manifest containing a correction must say so on its face")
	}
	if len(m.EntryIDs) != 1 {
		t.Errorf("the superseded line must not be counted on the note; got entries %v", m.EntryIDs)
	}
}

func TestManifestVoidedDisappearsFromTheNote(t *testing.T) {
	l := build(t, []scriptStep{
		step(hand("2025-08-12", Yellow, "4.000", cbwtf)),
		voidStep(1, "entered against the wrong clinic", Entry{
			Kind: HandedOver, On: MustParseDate("2025-08-12"), Category: Yellow, Receiver: cbwtf,
		}),
	})
	if got := l.Manifests(Date{}, Date{}); len(got) != 0 {
		t.Fatalf("a wholly voided handover leaves no note; got %d", len(got))
	}
	if _, err := l.Manifest(MustParseDate("2025-08-12"), cbwtf.Facility, ""); err == nil {
		t.Error("asking for a voided manifest must say there is none")
	}
}

func TestManifestWindow(t *testing.T) {
	l := build(t, []scriptStep{
		step(hand("2025-01-05", Yellow, "1.000", cbwtf)),
		step(hand("2025-06-05", Yellow, "1.000", cbwtf)),
		step(hand("2025-12-05", Yellow, "1.000", cbwtf)),
	})
	got := l.Manifests(MustParseDate("2025-02-01"), MustParseDate("2025-11-30"))
	if len(got) != 1 || got[0].On.String() != "2025-06-05" {
		t.Fatalf("the window should hold only the June handover; got %d", len(got))
	}
	// Newest first across the whole register.
	all := l.Manifests(Date{}, Date{})
	if len(all) != 3 || all[0].On.String() != "2025-12-05" {
		t.Fatalf("manifests come back newest first; got %v", all[0].On)
	}
}

func TestManifestCSVCarriesTheFigures(t *testing.T) {
	l := build(t, []scriptStep{
		step(hand("2025-08-12", Yellow, "2.450", cbwtf)),
	})
	m := l.Manifests(Date{}, Date{})[0]
	var sb strings.Builder
	if err := WriteManifestCSV(&sb, m, Occupier{Name: "Sunrise Clinic", Authorisation: "KSPCB/BMW/2023/4412"}); err != nil {
		t.Fatal(err)
	}
	out := sb.String()
	for _, needle := range []string{
		"2025-08-12", "Sunrise Clinic", "KSPCB/BMW/2023/4412",
		cbwtf.Facility, cbwtf.Authorisation, cbwtf.Vehicle, cbwtf.Collector, cbwtf.ManifestRef,
		"Yellow", "2.450", "2450",
	} {
		if !strings.Contains(out, needle) {
			t.Errorf("the handover note does not carry %q", needle)
		}
	}
}

func TestLedgerCSVKeepsSupersededLines(t *testing.T) {
	l := build(t, []scriptStep{
		step(gen("2025-03-11", Yellow, "1.000")),
		correct(1, "re-weighed on the calibrated scale", gen("2025-03-11", Yellow, "2.500")),
	})
	var sb strings.Builder
	if err := WriteLedgerCSV(&sb, l); err != nil {
		t.Fatal(err)
	}
	out := sb.String()
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 3 {
		t.Fatalf("the export has %d lines, want a header and both entries", len(lines))
	}
	if !strings.Contains(out, "superseded by entry 2") {
		t.Error("the superseded line must be in the export, marked")
	}
	if !strings.Contains(out, "re-weighed on the calibrated scale") {
		t.Error("the reason for a correction must be in the export")
	}
	if !strings.Contains(out, "1.000") || !strings.Contains(out, "2.500") {
		t.Error("both the old and the new figure must be in the export")
	}
	// Oldest first: entry 1 before entry 2.
	if strings.Index(out, "2.500") < strings.Index(out, "1.000") {
		t.Error("a register reads oldest first")
	}
}

func TestReturnCSVIsTraceable(t *testing.T) {
	l := build(t, []scriptStep{
		step(gen("2025-03-11", Yellow, "1.000")),
		step(hand("2025-03-12", Yellow, "1.000", cbwtf)),
	})
	ret := l.AnnualReturn(2025, DefaultParams())
	var sb strings.Builder
	if err := WriteReturnCSV(&sb, ret, Occupier{Name: "Sunrise Clinic"}); err != nil {
		t.Fatal(err)
	}
	out := sb.String()
	for _, needle := range []string{
		"Sunrise Clinic", "calendar year 2025", "Yellow", "Red", "White (Translucent)", "Blue",
		"March 2025", cbwtf.Facility, "Entries replayed", "2026-06-30", "General Solid waste",
	} {
		if !strings.Contains(out, needle) {
			t.Errorf("the return export does not carry %q", needle)
		}
	}
}
