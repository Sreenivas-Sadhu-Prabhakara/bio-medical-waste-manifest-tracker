package bmw

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Category is a reporting bucket on the annual report.
//
// Four of the five are the colour-coded categories that Schedule I of the
// Bio-Medical Waste Management Rules, 2016 segregates bio-medical waste into at
// the point it is generated: Yellow, Red, White (Translucent) and Blue. Those
// colours are the Rules' own. They are not this tool's categories and they are
// not editable, because the whole point of the scheme is that the yellow bag
// means the same thing in every clinic in the country and arrives at the common
// facility meaning it.
//
// The fifth, General, is not a colour-coded category and is not bio-medical
// waste at all. It is here because item 4 of Form IV asks for "General Solid
// waste" alongside the four colours, and a return that leaves the line blank is
// an incomplete return. It is labelled as what it is everywhere it appears.
//
// Schedule I is cited on its own face as: SCHEDULE I [See rules 3 (e), 4(b),
// 7(1), 7(2), 7(5), 7 (6) and 8(2)], Part-1, "Biomedical wastes categories and
// their segregation, collection, treatment, processing and disposal options".
// The descriptions below are shortened for someone standing at a bin; the
// schedule itself is where a disputed item is settled.
type Category string

// The four colour-coded categories of Schedule I, and the general solid waste
// line that Form IV item 4 asks for beside them.
const (
	Yellow  Category = "yellow"
	Red     Category = "red"
	White   Category = "white"
	Blue    Category = "blue"
	General Category = "general"
)

// Categories is every reporting bucket, in the order Form IV item 4 lists them:
// the four colours of Schedule I, then general solid waste.
//
// Every report in this tool walks this slice rather than the keys of a map, so
// a category that produced nothing all year still appears as a nought instead
// of vanishing — a missing line in a return reads as an omission, and a nought
// reads as a fact.
func Categories() []Category { return []Category{Yellow, Red, White, Blue, General} }

// Colours is just the four colour-coded categories of Schedule I, for the
// places that are about segregation rather than about the return.
func Colours() []Category { return []Category{Yellow, Red, White, Blue} }

// Colour reports whether this is one of Schedule I's four colour-coded
// categories, as against the general solid waste line.
func (c Category) Colour() bool { return c != General && c != "" }

// Label is the category as the Rules and the form name it.
func (c Category) Label() string {
	switch c {
	case Yellow:
		return "Yellow"
	case Red:
		return "Red"
	case White:
		return "White (Translucent)"
	case Blue:
		return "Blue"
	case General:
		return "General Solid waste"
	}
	return string(c)
}

// Container is the bag or container Schedule I calls for. Two of these were
// substituted by the Bio-Medical Waste Management (Amendment) Rules, 2018
// (G.S.R. 234(E), 16 March 2018) and the amended wording is what is shown.
func (c Category) Container() string {
	switch c {
	case Yellow:
		return "Yellow coloured non-chlorinated plastic bags. Microbiology and laboratory waste goes into autoclave-, microwave- or hydroclave-safe plastic bags or containers; chemical liquid waste goes to a separate collection system leading to the effluent treatment system."
	case Red:
		return "Red coloured non-chlorinated plastic bags or containers. Schedule I notes that plastic waste should not be sent to landfill sites."
	case White:
		return "Puncture proof, leak proof, tamper proof containers."
	case Blue:
		return "Puncture proof and leak proof boxes or containers with blue coloured marking (substituted by the 2018 amendment; the 2016 original said cardboard boxes with blue coloured marking)."
	case General:
		return "Not a colour-coded container. General solid waste is kept out of the bio-medical waste stream; Form IV asks for the quantity separately."
	}
	return ""
}

// Contains is a short description of the waste that belongs in this category.
func (c Category) Contains() string {
	switch c {
	case Yellow:
		return "Human anatomical waste; animal anatomical waste; soiled waste (dressings, plaster casts, cotton swabs and bags with residual or discarded blood and blood components); expired or discarded medicines, including cytotoxic drugs and anything contaminated with them; chemical waste; chemical liquid waste; discarded linen, mattresses and bedding contaminated with blood or body fluid, and routine mask and gown; and microbiology, biotechnology and other clinical laboratory waste."
	case Red:
		return "Contaminated recyclable waste from disposable items: tubing, bottles, intravenous tubes and sets, catheters, urine bags, syringes without needles and fixed-needle syringes, and vacutainers with their needles cut, and gloves."
	case White:
		return "Waste sharps including metals: needles, syringes with fixed needles, needles from a needle-tip cutter or burner, scalpels, blades, and any other contaminated sharp object that may cause puncture or cuts — used, discarded and contaminated metal sharps."
	case Blue:
		return "Glassware: broken or discarded and contaminated glass including medicine vials and ampoules, except those contaminated with cytotoxic waste; and metallic body implants."
	case General:
		return "Waste from the premises that is not bio-medical waste: office paper, packaging, kitchen and canteen waste. It is recorded here only because Form IV item 4 asks for the figure."
	}
	return ""
}

// Treatment is what Schedule I provides may be done with the category. It is
// shown so the person filling the register can see why the segregation matters;
// this tool does not treat anything and does not check that the facility did.
func (c Category) Treatment() string {
	switch c {
	case Yellow:
		return "Incineration, plasma pyrolysis or deep burial, by the route Schedule I gives for each waste type. Chemical liquid waste is pre-treated before it is mixed with other effluent."
	case Red:
		return "Autoclaving, microwaving or hydroclaving, then mutilation or shredding, and on to a registered or authorised recycler."
	case White:
		return "Autoclaving or dry-heat sterilisation, then shredding or mutilation; or encapsulation or a concrete sharps pit."
	case Blue:
		return "Disinfection by soaking in a sodium hypochlorite solution (1% to 2%, as substituted by the 2018 amendment) or autoclaving, microwaving or hydroclaving, and then on for recycling."
	case General:
		return "Handled under the municipal solid waste route, not through the common bio-medical waste treatment facility."
	}
	return ""
}

// Hex is the colour the interface paints the category, so a table row looks
// like the bag it describes. Dark enough to carry white text in both themes.
func (c Category) Hex() string {
	switch c {
	case Yellow:
		return "#b45309"
	case Red:
		return "#b91c1c"
	case White:
		return "#4b5563"
	case Blue:
		return "#1d4ed8"
	case General:
		return "#0f766e"
	}
	return "#6b7280"
}

// ParseCategory reads a category from a form or a CSV, case-insensitively, and
// accepts "white (translucent)" and "general solid waste" in full.
func ParseCategory(raw string) (Category, error) {
	key := strings.ToLower(strings.TrimSpace(raw))
	key = strings.TrimSpace(strings.TrimSuffix(key, "(translucent)"))
	key = strings.TrimSpace(strings.TrimSuffix(key, "solid waste"))
	switch key {
	case "yellow":
		return Yellow, nil
	case "red":
		return Red, nil
	case "white", "translucent":
		return White, nil
	case "blue":
		return Blue, nil
	case "general":
		return General, nil
	}
	return "", fmt.Errorf("%q is not a category this register keeps: the four colour-coded categories are yellow, red, white and blue, and general solid waste is recorded as general", raw)
}

// UnmarshalJSON parses through ParseCategory, so a data file cannot carry a
// colour no part of the Rules recognises.
func (c *Category) UnmarshalJSON(raw []byte) error {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return fmt.Errorf("could not read a category from %s", string(raw))
	}
	parsed, err := ParseCategory(s)
	if err != nil {
		return err
	}
	*c = parsed
	return nil
}
