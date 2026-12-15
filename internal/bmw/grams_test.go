package bmw

import (
	"encoding/json"
	"testing"
)

func TestParseKg(t *testing.T) {
	cases := []struct {
		raw     string
		want    Grams
		wantErr bool
	}{
		{raw: "0", want: 0},
		{raw: "1", want: 1000},
		{raw: "1.25", want: 1250},
		{raw: "1.250", want: 1250},
		{raw: "0.001", want: 1},
		{raw: ".5", want: 500},
		{raw: "5.", want: 5000},
		{raw: " 12.400 ", want: 12400},
		{raw: "0.1", want: 100},
		{raw: "0.2", want: 200},
		{raw: "999.999", want: 999999},
		{raw: "-1.5", want: -1500},
		{raw: "+2.5", want: 2500},
		{raw: "", wantErr: true},
		{raw: "abc", wantErr: true},
		{raw: "1.2345", wantErr: true}, // finer than a gram
		{raw: "1.2.3", wantErr: true},
		{raw: ".", wantErr: true},
		{raw: "1e3", wantErr: true}, // no scientific notation on a statutory record
	}
	for _, c := range cases {
		got, err := ParseKg(c.raw)
		if c.wantErr {
			if err == nil {
				t.Errorf("ParseKg(%q) = %d, want an error", c.raw, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseKg(%q): %v", c.raw, err)
			continue
		}
		if got != c.want {
			t.Errorf("ParseKg(%q) = %d g, want %d g", c.raw, got, c.want)
		}
	}
}

// TestNoFloatDrift is the reason the type exists. In float64, 0.1 + 0.2 is not
// 0.3, and a year of daily entries summed that way lands a few grams out in the
// annual return. In grams it is exact, every time.
func TestNoFloatDrift(t *testing.T) {
	a, _ := ParseKg("0.1")
	b, _ := ParseKg("0.2")
	c, _ := ParseKg("0.3")
	if a+b != c {
		t.Fatalf("0.1 kg + 0.2 kg = %d g, want %d g", a+b, c)
	}

	// Three hundred and sixty-five days of 0.1 kg is exactly 36.5 kg.
	var total Grams
	for i := 0; i < 365; i++ {
		total += a
	}
	if want := Grams(36500); total != want {
		t.Fatalf("365 × 0.1 kg = %d g, want %d g", total, want)
	}
	if got := total.Kg(); got != "36.500" {
		t.Fatalf("365 × 0.1 kg prints as %q, want %q", got, "36.500")
	}
}

func TestGramsKg(t *testing.T) {
	cases := []struct {
		g    Grams
		want string
		full string
	}{
		{g: 0, want: "0.000", full: "0.000 kg"},
		{g: 1, want: "0.001", full: "0.001 kg"},
		{g: 50, want: "0.050", full: "0.050 kg"},
		{g: 1000, want: "1.000", full: "1.000 kg"},
		{g: 12345, want: "12.345", full: "12.345 kg"},
		{g: -250, want: "-0.250", full: "-0.250 kg"},
	}
	for _, c := range cases {
		if got := c.g.Kg(); got != c.want {
			t.Errorf("Grams(%d).Kg() = %q, want %q", c.g, got, c.want)
		}
		if got := c.g.String(); got != c.full {
			t.Errorf("Grams(%d).String() = %q, want %q", c.g, got, c.full)
		}
	}
}

// TestKgRoundTrip is the property that matters for a record a regulator
// reconciles: what goes in comes back out, to the gram.
func TestKgRoundTrip(t *testing.T) {
	for g := Grams(0); g <= 5000; g += 7 {
		back, err := ParseKg(g.Kg())
		if err != nil {
			t.Fatalf("%s: %v", g, err)
		}
		if back != g {
			t.Fatalf("%d g printed as %q parsed back as %d g", g, g.Kg(), back)
		}
	}
}

func TestGramsValidate(t *testing.T) {
	if err := Grams(0).Validate(); err != nil {
		t.Errorf("a nought weight is a legitimate record: %v", err)
	}
	if err := Grams(-1).Validate(); err == nil {
		t.Error("a negative weight must be refused")
	}
	if err := (MaxGrams + 1).Validate(); err == nil {
		t.Error("a weight above the per-entry cap must be refused")
	}
	if err := MaxGrams.Validate(); err != nil {
		t.Errorf("the cap itself must be accepted: %v", err)
	}
}

func TestGramsJSONStaysInteger(t *testing.T) {
	raw, err := json.Marshal(Grams(1250))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "1250" {
		t.Fatalf("grams marshalled as %s, want 1250 — the wire form must be an integer of grams", raw)
	}
	var back Grams
	if err := json.Unmarshal([]byte(`"1.250"`), &back); err != nil {
		t.Fatal(err)
	}
	if back != 1250 {
		t.Fatalf(`unmarshalling "1.250" gave %d g, want 1250 g`, back)
	}
}
