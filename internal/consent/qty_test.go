package consent

import "testing"

func TestParseQtyIsExact(t *testing.T) {
	cases := []struct {
		raw  string
		unit Unit
		want int64
	}{
		{"1", Kilograms, 1000},
		{"1.25", Kilograms, 1250},
		{"0.001", Kilograms, 1},
		{".5", Litres, 500},
		{"5.", Litres, 5000},
		{"0", Kilograms, 0},
		{"1000", Kilograms, 1_000_000},
		{"12.340", Litres, 12340},
	}
	for _, c := range cases {
		got, err := ParseQty(c.raw, c.unit)
		if err != nil {
			t.Fatalf("ParseQty(%q, %s): %v", c.raw, c.unit, err)
		}
		if got.Thousandths != c.want {
			t.Errorf("ParseQty(%q, %s) = %d thousandths, want %d", c.raw, c.unit, got.Thousandths, c.want)
		}
		if got.Unit != c.unit {
			t.Errorf("ParseQty(%q, %s) lost its unit: %q", c.raw, c.unit, got.Unit)
		}
	}
}

func TestParseQtyRefusesNonsense(t *testing.T) {
	for _, raw := range []string{"", "   ", "abc", "1.2345", "1,250", "1 kg", "--2"} {
		if _, err := ParseQty(raw, Kilograms); err == nil {
			t.Errorf("ParseQty(%q) was accepted; it should not be", raw)
		}
	}
	if _, err := ParseQty("1", Unit("MT")); err == nil {
		t.Error("a unit this register does not keep was accepted")
	}
}

// A year of 0.1 kg entries has to come to exactly 36.500 kg. In binary floating
// point it does not, which is the whole reason this type exists.
func TestSummingDoesNotDrift(t *testing.T) {
	daily, err := ParseQty("0.1", Kilograms)
	if err != nil {
		t.Fatal(err)
	}
	total := Qty{Unit: Kilograms}
	for i := 0; i < 365; i++ {
		total, err = total.Add(daily)
		if err != nil {
			t.Fatal(err)
		}
	}
	if total.Decimal() != "36.500" {
		t.Errorf("365 x 0.1 kg = %s, want 36.500", total.Decimal())
	}
	if total.Thousandths != 36500 {
		t.Errorf("365 x 0.1 kg = %d thousandths, want 36500", total.Thousandths)
	}
}

func TestUnitsNeverMix(t *testing.T) {
	kg := Qty{Thousandths: 1000, Unit: Kilograms}
	litres := Qty{Thousandths: 1000, Unit: Litres}
	if _, err := kg.Add(litres); err == nil {
		t.Fatal("kilograms and litres were added together")
	}
	if _, err := kg.Sub(litres); err == nil {
		t.Fatal("litres were subtracted from kilograms")
	}
	set := NewQtySet()
	set.Add(kg)
	set.Add(litres)
	if got := set.Of(Kilograms).Decimal(); got != "1.000" {
		t.Errorf("kilogram total = %s, want 1.000", got)
	}
	if got := set.Of(Litres).Decimal(); got != "1.000" {
		t.Errorf("litre total = %s, want 1.000", got)
	}
	if got := set.Text(); got != "1.000 kg + 1.000 L" {
		t.Errorf("total reads %q, want both units named", got)
	}
}

// An empty total is not a total of nought: a period nobody recorded anything in
// must not print "0.000".
func TestEmptySetIsNotZero(t *testing.T) {
	empty := NewQtySet()
	if !empty.Empty() {
		t.Fatal("a set with nothing in it does not report empty")
	}
	if empty.Text() != "" {
		t.Errorf("an empty set renders as %q; it should render as nothing at all", empty.Text())
	}
	recordedNought := NewQtySet()
	recordedNought.Add(Qty{Thousandths: 0, Unit: Kilograms})
	if recordedNought.Empty() {
		t.Fatal("a recorded nought reports as empty; the two are different facts")
	}
	if recordedNought.Text() != "0.000 kg" {
		t.Errorf("a recorded nought renders as %q", recordedNought.Text())
	}
}

func TestQtyValidate(t *testing.T) {
	if err := (Qty{Thousandths: -1, Unit: Kilograms}).Validate(); err == nil {
		t.Error("a negative quantity was accepted")
	}
	if err := (Qty{Thousandths: MaxThousandths + 1, Unit: Kilograms}).Validate(); err == nil {
		t.Error("a quantity above the cap was accepted")
	}
	if err := (Qty{Thousandths: 1000}).Validate(); err == nil {
		t.Error("a quantity with no unit was accepted")
	}
	if err := (Qty{Thousandths: 0, Unit: Litres}).Validate(); err != nil {
		t.Errorf("a recorded nought was refused: %v", err)
	}
}

func TestQtyAlwaysShowsItsUnit(t *testing.T) {
	if got := (Qty{Thousandths: 1250, Unit: Kilograms}).String(); got != "1.250 kg" {
		t.Errorf("String() = %q, want the unit on the end", got)
	}
	if got := (Qty{Thousandths: 1250}).String(); got != "1.250 (unit not recorded)" {
		t.Errorf("a quantity with no unit renders as %q; it must say so", got)
	}
}
