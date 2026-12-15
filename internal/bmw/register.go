package bmw

import "strings"

// Register is everything the tool stores: who the occupier is, the few figures
// they have had to supply because the tool will not assert them, and the
// append-only ledger of entries.
//
// It is the whole data file. There is no total, no cached report and no second
// copy of anything in it.
type Register struct {
	Occupier Occupier `json:"occupier"`
	Params   Params   `json:"params"`
	Ledger   Ledger   `json:"ledger"`
}

// New starts an empty register.
func New() *Register {
	return &Register{Params: DefaultParams()}
}

// Normalise repairs a hand-edited data file as far as it can without changing
// anybody's figures. It never touches an entry's weight, dates or receiver: a
// line that was written is the record, and if it is unreadable the tool says so
// rather than quietly mending it.
func (r *Register) Normalise() {
	r.Params.Normalise()
	r.Occupier.Name = strings.TrimSpace(r.Occupier.Name)
	r.Occupier.Authority = strings.TrimSpace(r.Occupier.Authority)
	if r.Occupier.Beds < 0 {
		r.Occupier.Beds = 0
	}
}

// Append adds an entry to the ledger. It is the only mutating operation the
// register has — there is no edit and no delete, by design.
func (r *Register) Append(in Entry) (Entry, error) { return r.Ledger.Append(in) }

// Return derives the annual return for a year using the register's own
// parameters.
func (r *Register) Return(year int) Return { return r.Ledger.AnnualReturn(year, r.Params) }

// Facilities lists the common facilities and collectors that appear on past
// handovers, so the handover form can offer them instead of asking the clinic
// to retype an authorisation number every week. The most recent recording of a
// facility wins, because a facility whose authorisation was renewed should
// carry the new number.
func (r *Register) Facilities() []Receiver {
	seen := map[string]int{}
	out := []Receiver{}
	for _, e := range r.Ledger.Entries {
		if e.Kind != HandedOver || e.Receiver.Facility == "" {
			continue
		}
		if at, ok := seen[e.Receiver.Facility]; ok {
			out[at] = e.Receiver
			continue
		}
		seen[e.Receiver.Facility] = len(out)
		out = append(out, e.Receiver)
	}
	return out
}
