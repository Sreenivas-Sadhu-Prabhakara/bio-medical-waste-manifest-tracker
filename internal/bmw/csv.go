package bmw

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
)

// WriteLedgerCSV writes the whole register, every line of it, oldest first.
//
// A superseded line is in the file, marked as superseded and with the entry
// that replaced it named. Leaving it out would produce a tidier spreadsheet and
// an untrue one: the register's value as a record is that the correction and
// the thing it corrected are both still in it.
//
// Weights go out in kilograms to three decimal places and in whole grams, in
// two columns, because a spreadsheet will reformat a decimal and will not
// reformat an integer — and the grams column is the one to reconcile from.
func WriteLedgerCSV(w io.Writer, l *Ledger) error {
	out := csv.NewWriter(w)
	if err := out.Write([]string{
		"entry_id", "recorded_at_utc", "kind", "on_date", "category", "weight_kg", "weight_grams",
		"status", "supersedes", "superseded_by", "reason", "void",
		"facility", "facility_authorisation", "vehicle", "collector", "manifest_ref",
		"note", "recorded_by", "written_up_late",
	}); err != nil {
		return err
	}
	rows := l.Rows()
	for i := len(rows) - 1; i >= 0; i-- { // Rows() is newest first; a register reads oldest first
		row := rows[i]
		recorded := ""
		if !row.RecordedAt.IsZero() {
			recorded = row.RecordedAt.UTC().Format("2006-01-02 15:04:05")
		}
		if err := out.Write([]string{
			strconv.Itoa(row.ID),
			recorded,
			string(row.Kind),
			row.On.String(),
			row.Category.Label(),
			row.WeightGrams.Kg(),
			strconv.FormatInt(int64(row.WeightGrams), 10),
			row.Status,
			zeroBlank(row.Supersedes),
			zeroBlank(row.SupersededBy),
			row.Reason,
			yesNo(row.Void),
			row.Receiver.Facility,
			row.Receiver.Authorisation,
			row.Receiver.Vehicle,
			row.Receiver.Collector,
			row.Receiver.ManifestRef,
			row.Note,
			row.By,
			yesNo(row.WrittenUpLate()),
		}); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}

// WriteReturnCSV writes the derived annual return: the per-category figures,
// then the month-by-month breakdown it was derived from, then the facilities
// the waste went to, then the audit line. The breakdown is in the same file
// deliberately — a figure in a return that cannot be traced to the months
// behind it is a figure nobody can defend.
func WriteReturnCSV(w io.Writer, r Return, occupier Occupier) error {
	out := csv.NewWriter(w)
	write := func(fields ...string) error { return out.Write(fields) }

	if err := write("Bio-medical waste annual return — figures derived from the daily register"); err != nil {
		return err
	}
	for _, pair := range [][2]string{
		{"Occupier", occupier.Name},
		{"Address", occupier.Address},
		{"Category of institution", occupier.Category},
		{"Occupier authorisation number", occupier.Authorisation},
		{"Authorisation valid until", occupier.ValidUntil.String()},
		{"Number of beds", strconv.Itoa(occupier.Beds)},
		{"Prescribed authority the return is filed with", occupier.Authority},
		{"Reporting period", r.BasisLabel},
		{"Period from", r.From.String()},
		{"Period to", r.To.String()},
		{"Due on", dueText(r)},
	} {
		if err := write(pair[0], pair[1]); err != nil {
			return err
		}
	}
	if err := write(); err != nil {
		return err
	}

	if err := write("Colour category", "Container", "Generated (kg)", "Generated (g)",
		"Handed over (kg)", "Handed over (g)", "On premises at period end (kg)", "Entries", "Days with an entry"); err != nil {
		return err
	}
	for _, line := range r.Lines {
		if err := write(line.Label, line.Container,
			line.GeneratedKg, strconv.FormatInt(int64(line.GeneratedGrams), 10),
			line.HandedOverKg, strconv.FormatInt(int64(line.HandedOverGrams), 10),
			line.ClosingKg, strconv.Itoa(line.Entries), strconv.Itoa(line.Days)); err != nil {
			return err
		}
	}
	if err := write("All categories", "",
		r.TotalGeneratedKg, strconv.FormatInt(int64(r.TotalGeneratedGrams), 10),
		r.TotalHandedOverKg, strconv.FormatInt(int64(r.TotalHandedOverGrams), 10),
		r.ClosingStockGrams.Kg(), "", ""); err != nil {
		return err
	}
	if err := write(); err != nil {
		return err
	}

	if err := write("Month", "Generated (kg)", "Handed over (kg)",
		"Yellow (kg)", "Red (kg)", "White (kg)", "Blue (kg)"); err != nil {
		return err
	}
	for _, m := range r.Months {
		if err := write(m.Label, m.GeneratedKg, m.HandedOverKg,
			m.ByCategory[Yellow].Kg(), m.ByCategory[Red].Kg(),
			m.ByCategory[White].Kg(), m.ByCategory[Blue].Kg()); err != nil {
			return err
		}
	}
	if err := write(); err != nil {
		return err
	}

	if err := write("Facility or collector", "Authorisation number as recorded", "Handovers", "Weight (kg)"); err != nil {
		return err
	}
	for _, rc := range r.Receivers {
		if err := write(rc.Facility, rc.Authorisation, strconv.Itoa(rc.Handovers), rc.WeightKg); err != nil {
			return err
		}
	}
	if err := write(); err != nil {
		return err
	}

	if err := write("How these figures were derived"); err != nil {
		return err
	}
	for _, pair := range [][2]string{
		{"Entries replayed", strconv.Itoa(r.Audit.EntriesReplayed)},
		{"Of which corrections", strconv.Itoa(r.Audit.Corrections)},
		{"Earlier entries superseded", strconv.Itoa(r.Audit.Superseded)},
		{"Entries withdrawn as void", strconv.Itoa(r.Audit.Voided)},
		{"Entries written up after the day they record", strconv.Itoa(r.Audit.WrittenUpLate)},
		{"Opening stock on premises (kg)", r.OpeningStockGrams.Kg()},
		{"Closing stock on premises (kg)", r.ClosingStockGrams.Kg()},
		{"Opening + generated − handed over = closing", yesNo(r.Balances())},
	} {
		if err := write(pair[0], pair[1]); err != nil {
			return err
		}
	}
	if err := write(); err != nil {
		return err
	}
	if err := write("Every figure above is recomputed by replaying the daily entries; none of it is a stored running total."); err != nil {
		return err
	}
	if err := write(formIVWorkingLayoutNotice); err != nil {
		return err
	}

	out.Flush()
	return out.Error()
}

// WriteManifestCSV writes one handover note.
func WriteManifestCSV(w io.Writer, m Manifest, occupier Occupier) error {
	out := csv.NewWriter(w)
	write := func(fields ...string) error { return out.Write(fields) }

	if err := write("Bio-medical waste handover record"); err != nil {
		return err
	}
	for _, pair := range [][2]string{
		{"Handed over on", m.On.String()},
		{"From (occupier)", occupier.Name},
		{"Occupier address", occupier.Address},
		{"Occupier authorisation number", occupier.Authorisation},
		{"To (facility or collector)", m.Receiver.Facility},
		{"Their authorisation number as recorded", m.Receiver.Authorisation},
		{"Vehicle", m.Receiver.Vehicle},
		{"Collected by", m.Receiver.Collector},
		{"Their document reference", m.Receiver.ManifestRef},
		{"Register entries", fmt.Sprint(m.EntryIDs)},
		{"Includes a correction", yesNo(m.Corrected)},
	} {
		if err := write(pair[0], pair[1]); err != nil {
			return err
		}
	}
	if err := write(); err != nil {
		return err
	}
	if err := write("Colour category", "Container", "Weight (kg)", "Weight (g)", "Register entries"); err != nil {
		return err
	}
	for _, line := range m.Lines {
		if err := write(line.Label, line.Container, line.WeightKg,
			strconv.FormatInt(int64(line.WeightGrams), 10), fmt.Sprint(line.EntryIDs)); err != nil {
			return err
		}
	}
	if err := write("Total", "", m.TotalKg, strconv.FormatInt(int64(m.TotalGrams), 10), ""); err != nil {
		return err
	}
	out.Flush()
	return out.Error()
}

func zeroBlank(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func dueText(r Return) string {
	if !r.DueKnown {
		return "not set — check current rules"
	}
	return r.DueOn.String()
}
