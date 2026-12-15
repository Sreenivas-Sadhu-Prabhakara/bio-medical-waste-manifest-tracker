package bmw

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Grams is a weight of bio-medical waste in whole grams.
//
// Every weight in this tool is an integer number of grams and is never a
// float64 at any point, including while it is being parsed. A weight here is a
// quantity a pollution control board reconciles against the common treatment
// facility's own weighbridge: 0.1 kg + 0.2 kg has to come to exactly 0.3 kg,
// and in binary floating point it does not. A year of daily entries summed as
// floats drifts, and the drift lands in the annual return.
//
// Grams, not kilograms, because a clinic weighs sharps in tens of grams and a
// return is filed in kilograms — so the smaller unit is the one that can hold
// both without rounding on the way in.
type Grams int64

// gramsPerKg is the only conversion factor in the tool.
const gramsPerKg = 1000

// kgDecimals is how many decimal places a kilogram figure is accepted and
// printed to. Three is exactly one gram, which is the resolution of the stored
// value, so nothing is ever rounded off on the way in or out.
const kgDecimals = 3

// MaxGrams caps a single entry at one tonne. A clinic or a laboratory does not
// generate a tonne of bio-medical waste in one day in one colour category, so a
// figure above it is a typed-in kilogram where grams were meant, or a stray
// digit — and a silent extra zero in a statutory return is worse than a
// refused form.
const MaxGrams Grams = 1000 * gramsPerKg

// String renders the weight the way the interface and the exports show it:
// kilograms to three places, with the unit, because a bare number on a
// statutory record is an invitation to read it as the other unit.
func (g Grams) String() string { return g.Kg() + " kg" }

// Kg renders the weight as an exact decimal string in kilograms, with no unit
// and no floating point anywhere in the conversion. It is the form written to
// CSV and shown in a table cell.
func (g Grams) Kg() string {
	negative := g < 0
	n := int64(g)
	if negative {
		n = -n
	}
	whole := n / gramsPerKg
	frac := n % gramsPerKg
	out := strconv.FormatInt(whole, 10) + "." + fmt.Sprintf("%03d", frac)
	if negative {
		out = "-" + out
	}
	return out
}

// ParseKg reads a weight typed in kilograms — "1.25", "0.4", "12" — and
// converts it to whole grams exactly, by splitting the string on the decimal
// point and working in integers. strconv.ParseFloat would be shorter and would
// also be the bug this type exists to avoid.
//
// An empty string is not a weight. A weight of exactly nought is, and means a
// day on which that category produced nothing, which is a fact worth recording.
func ParseKg(raw string) (Grams, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, fmt.Errorf("a weight in kilograms is needed; leave it at 0 for a day with no waste in that category")
	}
	negative := false
	switch raw[0] {
	case '-':
		negative, raw = true, raw[1:]
	case '+':
		raw = raw[1:]
	}
	whole, frac, hasPoint := strings.Cut(raw, ".")
	if whole == "" && frac == "" {
		return 0, fmt.Errorf("%q is not a weight in kilograms", raw)
	}
	if whole == "" {
		whole = "0" // ".5" means half a kilogram
	}
	if hasPoint && frac == "" {
		frac = "0" // "5." means five kilograms
	}
	if len(frac) > kgDecimals {
		return 0, fmt.Errorf("%s kg is finer than one gram; this record is kept to three decimal places", raw)
	}
	wholeN, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || wholeN > 1_000_000 {
		return 0, fmt.Errorf("%q is not a weight in kilograms", raw)
	}
	var fracN int64
	if frac != "" {
		// Pad "5" to "500" so the digits land in the right decimal places.
		padded := frac + strings.Repeat("0", kgDecimals-len(frac))
		fracN, err = strconv.ParseInt(padded, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("%q is not a weight in kilograms", raw)
		}
	}
	grams := Grams(wholeN*gramsPerKg + fracN)
	if negative {
		grams = -grams
	}
	return grams, nil
}

// Validate refuses a weight that cannot be what the person meant. Negative is
// refused outright: a day cannot generate minus two kilograms, and a mistake is
// corrected here by superseding the entry, never by booking a negative one.
func (g Grams) Validate() error {
	if g < 0 {
		return fmt.Errorf("a weight cannot be negative; correct a wrong entry by superseding it, not by booking %s", g)
	}
	if g > MaxGrams {
		return fmt.Errorf("%s is above the %s this tool accepts in one entry; check whether grams were typed where kilograms were meant", g, MaxGrams)
	}
	return nil
}

// MarshalJSON and UnmarshalJSON keep the wire form an integer count of grams,
// so the data file never holds a decimal that a JSON reader would turn into a
// float64 and hand back a gram short. The field names in the structs that carry
// a Grams all end in "Grams" for the same reason: the unit travels with the
// number.
func (g Grams) MarshalJSON() ([]byte, error) { return json.Marshal(int64(g)) }

// UnmarshalJSON accepts an integer of grams, and also a string in kilograms so
// a hand-edited data file or a form field can carry "1.250".
func (g *Grams) UnmarshalJSON(raw []byte) error {
	var n int64
	if err := json.Unmarshal(raw, &n); err == nil {
		*g = Grams(n)
		return nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return fmt.Errorf("could not read a weight from %s", string(raw))
	}
	parsed, err := ParseKg(s)
	if err != nil {
		return err
	}
	*g = parsed
	return nil
}
