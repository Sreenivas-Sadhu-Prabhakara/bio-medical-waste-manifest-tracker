package bmw

import (
	"fmt"
	"sort"
)

// Manifest is one handover: everything given to one collector, on one day,
// under one vehicle and one signature. It is not stored. It is derived by
// replaying the handover entries and grouping them, so the document the clinic
// prints and the register it keeps can never disagree — there is only one set
// of numbers and the manifest is a view of it.
//
// A manifest is a legally significant handover record: the occupier's copy and
// the facility's copy are meant to say the same thing, and a figure that moves
// after it was signed for is the problem. What was handed over is therefore
// whatever the entries say, corrections included and visibly marked, rather
// than a separate document anybody can edit.
type Manifest struct {
	On         Date           `json:"on"`
	Receiver   Receiver       `json:"receiver"`
	Lines      []ManifestLine `json:"lines"`
	TotalGrams Grams          `json:"totalGrams"`
	TotalKg    string         `json:"totalKg"`
	EntryIDs   []int          `json:"entryIds"`
	Corrected  bool           `json:"corrected"`
}

// ManifestLine is one colour-coded category on a handover. Every category that
// moved appears; a category that did not is left off a handover note, because
// it was not handed over.
type ManifestLine struct {
	Category    Category `json:"category"`
	Label       string   `json:"label"`
	Container   string   `json:"container"`
	WeightGrams Grams    `json:"weightGrams"`
	WeightKg    string   `json:"weightKg"`
	EntryIDs    []int    `json:"entryIds"`
}

// Manifests returns every handover in a date window, newest first. An empty
// from or to is unbounded.
func (l *Ledger) Manifests(from, to Date) []Manifest {
	type key struct {
		on Date
		rc Receiver
	}
	grouped := map[key]*Manifest{}
	byLine := map[key]map[Category]*ManifestLine{}

	// Walk the register in id order so the entry ids on a manifest come out in
	// the order they were written, which is the order the clinic recorded the
	// bags in.
	entries := append([]Entry(nil), l.Effective()...)
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].ID < entries[j].ID })

	corrected := map[key]bool{}
	for _, e := range entries {
		if e.Kind != HandedOver {
			continue
		}
		if !from.Zero() && e.On.Before(from) {
			continue
		}
		if !to.Zero() && e.On.After(to) {
			continue
		}
		k := key{on: e.On, rc: e.Receiver}
		if grouped[k] == nil {
			grouped[k] = &Manifest{On: e.On, Receiver: e.Receiver}
			byLine[k] = map[Category]*ManifestLine{}
		}
		m := grouped[k]
		m.TotalGrams += e.WeightGrams
		m.EntryIDs = append(m.EntryIDs, e.ID)
		if e.Correction() {
			corrected[k] = true
		}
		line := byLine[k][e.Category]
		if line == nil {
			line = &ManifestLine{
				Category:  e.Category,
				Label:     e.Category.Label(),
				Container: e.Category.Container(),
			}
			byLine[k][e.Category] = line
		}
		line.WeightGrams += e.WeightGrams
		line.EntryIDs = append(line.EntryIDs, e.ID)
	}

	out := make([]Manifest, 0, len(grouped))
	for k, m := range grouped {
		for _, c := range Categories() {
			if line := byLine[k][c]; line != nil {
				line.WeightKg = line.WeightGrams.Kg()
				m.Lines = append(m.Lines, *line)
			}
		}
		m.TotalKg = m.TotalGrams.Kg()
		m.Corrected = corrected[k]
		out = append(out, *m)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].On.Equal(out[j].On) {
			return out[j].On.Before(out[i].On)
		}
		if out[i].Receiver.Facility != out[j].Receiver.Facility {
			return out[i].Receiver.Facility < out[j].Receiver.Facility
		}
		return out[i].Receiver.Vehicle < out[j].Receiver.Vehicle
	})
	return out
}

// Manifest returns the single handover for a day and a facility, for printing
// the note the collector signs. The facility name has to match the one on the
// entries exactly, because that is what was recorded.
func (l *Ledger) Manifest(on Date, facility, vehicle string) (Manifest, error) {
	for _, m := range l.Manifests(on, on) {
		if m.Receiver.Facility != facility {
			continue
		}
		if vehicle != "" && m.Receiver.Vehicle != vehicle {
			continue
		}
		return m, nil
	}
	return Manifest{}, fmt.Errorf("no waste was recorded as handed over to %q on %s", facility, on)
}
