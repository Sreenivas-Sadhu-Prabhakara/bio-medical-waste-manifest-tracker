package bmw

import "strings"

// Schedule IV of the Bio-Medical Waste Management Rules, 2016 — cited on its
// own face as SCHEDULE IV [See rule 8(3) and (5)] — carries two labels. Part A
// is the label for bio-medical waste containers and bags. Part B is the label
// for transporting them, and it is the only prescribed artefact that travels
// with a consignment.
//
// IT IS A LABEL, NOT A MANIFEST. There is no prescribed manifest form under
// these Rules and no prescribed barcode document: rule 4(i), rule 5(c) and
// rule 8(4) require bar-coding and a global positioning system without
// prescribing what the document looks like. So this tool prints two things for
// a handover — the Part B label, whose fields are the Rules' own and are
// reproduced here, and its own itemised handover note, which is labelled as the
// tool's own because nothing prescribes one.
//
// Part B's fields, as printed:
//
//	LABEL FOR TRANSPORTING BIO-MEDICAL WASTE BAGS OR CONTAINERS
//	Day ....Month ....Year ....
//	Date of generation ....
//	Waste category Number ....
//	Sender's Name and Address        Receiver's Name and Address
//	Phone No.                        Phone No.
//	Fax No.                          Fax No.
//	Contact Person                   Contact Person
//	In case of emergency please contact:
//	Name and Address:
//	Phone No.
//	Note: Label shall be non-washable and prominently visible.

// TransportLabelCitation is how Schedule IV cites itself.
const TransportLabelCitation = "Schedule IV Part B [See rule 8(3) and (5)], Bio-Medical Waste Management Rules, 2016"

// TransportLabelNote is the instruction printed at the foot of the label.
const TransportLabelNote = "Label shall be non-washable and prominently visible."

// TransportLabel is one filled-in Part B label for one consignment.
type TransportLabel struct {
	Citation string `json:"citation"`

	Day   int `json:"day"`
	Month int `json:"month"`
	Year  int `json:"year"`

	// DateOfGeneration is the earliest day any waste on this consignment was
	// generated, taken from the register rather than from the person at the
	// gate. A consignment holding several days' bags is labelled with the
	// oldest of them, because that is the date the label is asking about.
	DateOfGeneration Date   `json:"dateOfGeneration"`
	GenerationSpan   string `json:"generationSpan"`

	// Categories is the "Waste category Number" line. The Rules' own categories
	// are colours rather than numbers under the 2016 scheme, so the colours are
	// what is printed, and the form's wording is kept as the field label.
	Categories string `json:"categories"`

	SenderName    string `json:"senderName"`
	SenderAddress string `json:"senderAddress"`
	SenderPhone   string `json:"senderPhone"`
	SenderFax     string `json:"senderFax"`
	SenderContact string `json:"senderContact"`

	ReceiverName    string `json:"receiverName"`
	ReceiverAddress string `json:"receiverAddress"`
	ReceiverPhone   string `json:"receiverPhone"`
	ReceiverFax     string `json:"receiverFax"`
	ReceiverContact string `json:"receiverContact"`

	Emergency string `json:"emergency"`
	Note      string `json:"note"`

	// TotalKg is not a Part B field. It is printed beside the label because the
	// weight is what the occupier and the facility reconcile, and leaving it
	// off a handover note would be perverse. It is marked as an addition.
	TotalKg string `json:"totalKg"`
}

// Label fills in a Schedule IV Part B transport label for a handover.
//
// The sender's details come from the occupier record; the receiver's from what
// was recorded against the handover entries. A field nobody supplied comes back
// empty rather than invented — an empty line on a label is a line to write on,
// and a wrong one is worse.
func (m Manifest) Label(o Occupier, l *Ledger) TransportLabel {
	out := TransportLabel{
		Citation:        TransportLabelCitation,
		Day:             m.On.Day,
		Month:           int(m.On.Month),
		Year:            m.On.Year,
		Categories:      m.categoryLine(),
		SenderName:      o.Name,
		SenderAddress:   firstNonEmpty(o.FacilityAddress, o.Address),
		SenderPhone:     o.Telephone,
		SenderFax:       o.Fax,
		SenderContact:   o.AuthorisedPerson,
		ReceiverName:    m.Receiver.Facility,
		ReceiverContact: m.Receiver.Collector,
		Emergency:       o.Emergency,
		Note:            TransportLabelNote,
		TotalKg:         m.TotalKg,
	}

	// The date of generation is derived: the oldest day whose waste is still on
	// the premises when this consignment leaves is the honest answer, and the
	// register is the only place that knows it.
	earliest, latest, found := l.generationSpan(m)
	if found {
		out.DateOfGeneration = earliest
		if !earliest.Equal(latest) {
			out.GenerationSpan = earliest.String() + " to " + latest.String()
		}
	}
	return out
}

// categoryLine is the "Waste category Number" field: the colours on this
// consignment, in Schedule I order.
func (m Manifest) categoryLine() string {
	parts := make([]string, 0, len(m.Lines))
	for _, line := range m.Lines {
		parts = append(parts, line.Label)
	}
	return strings.Join(parts, ", ")
}

// generationSpan is the range of days the waste on a consignment was generated
// over: every day from the one after the previous handover up to the handover
// itself on which anything was generated in the categories being handed over.
//
// This is an inference, not a record. A clinic that hands over on Friday is
// handing over bags filled since the last collection, and the register knows
// which days those were — but it does not know which bag came from which day,
// so the label carries the span rather than pretending to a single date when
// there was more than one.
func (l *Ledger) generationSpan(m Manifest) (earliest, latest Date, found bool) {
	categories := map[Category]bool{}
	for _, line := range m.Lines {
		categories[line.Category] = true
	}

	// The previous handover to anybody, in any of these categories, bounds the
	// span at the near end.
	var previous Date
	for _, e := range l.Effective() {
		if e.Kind != HandedOver || !categories[e.Category] {
			continue
		}
		if !e.On.Before(m.On) {
			continue
		}
		if previous.Zero() || e.On.After(previous) {
			previous = e.On
		}
	}

	for _, e := range l.Effective() {
		if e.Kind != Generated || !categories[e.Category] {
			continue
		}
		if e.On.After(m.On) {
			continue
		}
		if !previous.Zero() && !e.On.After(previous) {
			continue
		}
		if !found || e.On.Before(earliest) {
			earliest = e.On
		}
		if !found || e.On.After(latest) {
			latest = e.On
		}
		found = true
	}
	return earliest, latest, found
}

func firstNonEmpty(parts ...string) string {
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			return p
		}
	}
	return ""
}
