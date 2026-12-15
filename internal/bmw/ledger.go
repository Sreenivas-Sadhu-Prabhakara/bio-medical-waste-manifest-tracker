package bmw

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Kind is what an entry records.
type Kind string

const (
	// Generated is a weight of waste put into a colour-coded container on a
	// given day — the daily record the occupier keeps.
	Generated Kind = "generated"
	// HandedOver is a weight of waste given to the common bio-medical waste
	// treatment facility, or to whoever collected it, on a given day. This is
	// the handover side of the manifest.
	HandedOver Kind = "handover"
)

// ParseKind reads a kind from a form or a CSV.
func ParseKind(raw string) (Kind, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "generated", "generation":
		return Generated, nil
	case "handover", "handed-over", "handedover":
		return HandedOver, nil
	}
	return "", fmt.Errorf("%q is not an entry kind: use generated or handover", raw)
}

// Label is the kind in words, for a table or a sheet.
func (k Kind) Label() string {
	switch k {
	case Generated:
		return "Generated"
	case HandedOver:
		return "Handed over"
	}
	return string(k)
}

// Receiver is who took the waste away, recorded against a handover. It is the
// other half of a legally significant handover record: the occupier's copy has
// to say the same thing as the facility's copy, so every one of these fields
// goes in as typed and comes back out byte for byte.
//
// Nothing here is validated against anything. This tool is not connected to any
// pollution control board and cannot confirm that an authorisation number is
// real or current — it records what the collector's own papers said.
type Receiver struct {
	Facility      string `json:"facility"`      // the CBWTF, or whoever collected
	Authorisation string `json:"authorisation"` // their authorisation number, as printed on their papers
	Vehicle       string `json:"vehicle"`       // the vehicle registration number
	Collector     string `json:"collector"`     // the person who signed for it
	ManifestRef   string `json:"manifestRef"`   // the number on the facility's own document, if they gave one
}

// Blank reports whether nothing at all was recorded about the receiver.
func (r Receiver) Blank() bool { return r == Receiver{} }

// Entry is one line of the register, and it is never changed once written.
//
// The two dates are different things and both matter. On is the day the waste
// was generated or handed over — the fact being recorded. RecordedAt is the
// moment the line was written into this file. Writing up Monday's bins on
// Tuesday morning is ordinary clinic practice and is recorded as exactly that:
// On is Monday, RecordedAt is Tuesday, and the register says so. What is not
// possible is making Tuesday's line look as though it was written on Monday —
// the ledger stamps RecordedAt itself from the clock and refuses an entry that
// arrives with one already set.
type Entry struct {
	ID          int       `json:"id"`          // assigned by the ledger, never reused
	RecordedAt  time.Time `json:"recordedAt"`  // stamped by the ledger when the line was written
	Kind        Kind      `json:"kind"`        //
	On          Date      `json:"on"`          // the day being recorded
	Category    Category  `json:"category"`    // one of the four colours
	WeightGrams Grams     `json:"weightGrams"` // whole grams; the field name carries the unit

	// Set on a handover, empty on a generation entry.
	Receiver Receiver `json:"receiver"`

	// A correction. Supersedes names the entry this one replaces; the
	// superseded line stays in the file and in every export, marked as
	// superseded, and stops counting towards any total. Reason is required so
	// the register says why the figure changed, which is the thing an
	// inspector asks. Void marks a correction that withdraws an entry without
	// putting another figure in its place — a line booked twice, or against
	// the wrong clinic.
	Supersedes int    `json:"supersedes"`
	Reason     string `json:"reason"`
	Void       bool   `json:"void"`

	Note string `json:"note"` // free text: a bin number, a ward, an incident
	By   string `json:"by"`   // who wrote it, in their own words
}

// Correction reports whether this entry replaces an earlier one.
func (e Entry) Correction() bool { return e.Supersedes != 0 }

// WrittenUpLate reports whether the line was written on a later day than the
// day it records. Not a fault — it is how a clinic works — but it is shown,
// because a register written up a fortnight after the event is worth seeing.
func (e Entry) WrittenUpLate() bool {
	if e.On.Zero() || e.RecordedAt.IsZero() {
		return false
	}
	return fromTime(e.RecordedAt.Local()).After(e.On)
}

// Ledger is the append-only register: the entries, in the order they were
// written, and nothing else.
//
// There is deliberately no total stored anywhere in it. Every figure this tool
// reports — a day, a month, a year, a manifest, the annual return — is
// recomputed by replaying these entries. A running total that is updated as
// entries arrive is a second copy of the truth, and the first thing that
// happens to a second copy is that a correction updates one and not the other.
// Replaying a few thousand rows takes microseconds and cannot drift.
type Ledger struct {
	Entries []Entry `json:"entries"`
}

// Append writes a new line. It is the only way an entry enters the ledger:
// there is no update and no delete, here or anywhere above this package.
//
// It validates, stamps the ID and the clock, and appends. A rejected entry
// leaves the ledger exactly as it was.
func (l *Ledger) Append(in Entry) (Entry, error) {
	if !in.RecordedAt.IsZero() {
		return Entry{}, fmt.Errorf("an entry's recorded-at time is stamped by the register, not supplied: it cannot be back-dated")
	}
	if in.ID != 0 {
		return Entry{}, fmt.Errorf("an entry's id is assigned by the register, not supplied")
	}
	in.Reason = strings.TrimSpace(in.Reason)
	in.Note = strings.TrimSpace(in.Note)
	in.By = strings.TrimSpace(in.By)
	in.Receiver = trimReceiver(in.Receiver)

	if _, err := ParseKind(string(in.Kind)); err != nil {
		return Entry{}, err
	}
	if _, err := ParseCategory(string(in.Category)); err != nil {
		return Entry{}, err
	}
	if in.On.Zero() {
		return Entry{}, fmt.Errorf("every entry needs the date it happened on")
	}
	if in.On.After(Today()) {
		return Entry{}, fmt.Errorf("%s is in the future; waste cannot be recorded before it exists", in.On)
	}
	if err := in.WeightGrams.Validate(); err != nil {
		return Entry{}, err
	}
	if in.Kind == Generated && !in.Receiver.Blank() {
		return Entry{}, fmt.Errorf("a generation entry has no receiver; record the receiver on the handover")
	}
	if in.Kind == HandedOver && strings.TrimSpace(in.Receiver.Facility) == "" {
		return Entry{}, fmt.Errorf("a handover needs the name of the facility or collector that took the waste")
	}
	if in.Void && in.Supersedes == 0 {
		return Entry{}, fmt.Errorf("a void withdraws an earlier entry, so it has to name the entry it withdraws")
	}

	if in.Supersedes != 0 {
		original, ok := l.Find(in.Supersedes)
		if !ok {
			return Entry{}, fmt.Errorf("there is no entry %d to correct", in.Supersedes)
		}
		if l.SupersededBy(in.Supersedes) != 0 {
			return Entry{}, fmt.Errorf("entry %d has already been corrected by entry %d; correct that one instead",
				in.Supersedes, l.SupersededBy(in.Supersedes))
		}
		if original.Kind != in.Kind {
			return Entry{}, fmt.Errorf("entry %d is a %s entry and cannot be corrected by a %s one",
				in.Supersedes, strings.ToLower(original.Kind.Label()), strings.ToLower(in.Kind.Label()))
		}
		if in.Reason == "" {
			return Entry{}, fmt.Errorf("a correction has to say why the figure changed")
		}
	}
	if in.Void {
		// A void replaces nothing, so it carries no weight of its own and no
		// receiver. Keeping the fields clear stops a voided line being read
		// as though it still had a figure.
		in.WeightGrams = 0
		in.Receiver = Receiver{}
	}

	in.ID = l.nextID()
	in.RecordedAt = time.Now().UTC().Truncate(time.Second)
	l.Entries = append(l.Entries, in)
	return in, nil
}

func (l *Ledger) nextID() int {
	// Derived from the entries rather than kept as a counter, for the same
	// reason the totals are: one copy of the truth.
	next := 1
	for _, e := range l.Entries {
		if e.ID >= next {
			next = e.ID + 1
		}
	}
	return next
}

// Find returns the entry with an id.
func (l *Ledger) Find(id int) (Entry, bool) {
	for _, e := range l.Entries {
		if e.ID == id {
			return e, true
		}
	}
	return Entry{}, false
}

// SupersededBy returns the id of the entry that corrected this one, or 0 if it
// still stands.
func (l *Ledger) SupersededBy(id int) int {
	for _, e := range l.Entries {
		if e.Supersedes == id {
			return e.ID
		}
	}
	return 0
}

// Effective returns the entries that count, replayed from the file: an entry
// that has been superseded drops out, a void contributes nothing, and the last
// line of a correction chain carries the figure. This is the one place the
// question "which figures stand?" is answered, and every report goes through
// it.
func (l *Ledger) Effective() []Entry {
	superseded := make(map[int]bool, len(l.Entries))
	for _, e := range l.Entries {
		if e.Supersedes != 0 {
			superseded[e.Supersedes] = true
		}
	}
	out := make([]Entry, 0, len(l.Entries))
	for _, e := range l.Entries {
		if superseded[e.ID] || e.Void {
			continue
		}
		out = append(out, e)
	}
	return out
}

// Rows is the whole register for display or export, newest first, each line
// carrying whether it still stands and what corrected it. Nothing is hidden:
// a superseded line is shown struck through, not removed, because removing it
// would be exactly the silent edit this register exists to make impossible.
type Row struct {
	Entry
	Stands       bool   `json:"stands"`
	SupersededBy int    `json:"supersededBy"`
	Status       string `json:"status"`
	WeightKg     string `json:"weightKg"`
}

// Rows renders the register newest first.
func (l *Ledger) Rows() []Row {
	out := make([]Row, 0, len(l.Entries))
	for _, e := range l.Entries {
		by := l.SupersededBy(e.ID)
		row := Row{Entry: e, SupersededBy: by, WeightKg: e.WeightGrams.Kg()}
		switch {
		case by != 0:
			row.Status = fmt.Sprintf("superseded by entry %d", by)
		case e.Void:
			row.Status = fmt.Sprintf("void — withdraws entry %d", e.Supersedes)
		case e.Supersedes != 0:
			row.Stands = true
			row.Status = fmt.Sprintf("correction of entry %d", e.Supersedes)
		default:
			row.Stands = true
			row.Status = "stands"
		}
		out = append(out, row)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out
}

// Stock is what is still on the premises at the end of a day: everything
// generated up to and including that day, less everything handed over up to and
// including it, by category.
//
// This is the reconciliation an inspector does on the spot — the register says
// eleven kilograms of yellow waste are in the store, so there should be about
// eleven kilograms of yellow waste in the store. A negative figure means more
// has been booked out than was ever booked in, which is a bookkeeping error and
// is reported as one rather than clamped to nought.
func (l *Ledger) Stock(upTo Date) map[Category]Grams {
	out := map[Category]Grams{}
	for _, c := range Categories() {
		out[c] = 0
	}
	for _, e := range l.Effective() {
		if !upTo.Zero() && e.On.After(upTo) {
			continue
		}
		switch e.Kind {
		case Generated:
			out[e.Category] += e.WeightGrams
		case HandedOver:
			out[e.Category] -= e.WeightGrams
		}
	}
	return out
}

// DayTotals is what was generated and handed over on one day, by category.
func (l *Ledger) DayTotals(on Date) (generated, handedOver map[Category]Grams) {
	generated, handedOver = map[Category]Grams{}, map[Category]Grams{}
	for _, c := range Categories() {
		generated[c], handedOver[c] = 0, 0
	}
	for _, e := range l.Effective() {
		if !e.On.Equal(on) {
			continue
		}
		if e.Kind == Generated {
			generated[e.Category] += e.WeightGrams
		} else {
			handedOver[e.Category] += e.WeightGrams
		}
	}
	return generated, handedOver
}

func trimReceiver(r Receiver) Receiver {
	return Receiver{
		Facility:      strings.TrimSpace(r.Facility),
		Authorisation: strings.TrimSpace(r.Authorisation),
		Vehicle:       strings.TrimSpace(r.Vehicle),
		Collector:     strings.TrimSpace(r.Collector),
		ManifestRef:   strings.TrimSpace(r.ManifestRef),
	}
}
