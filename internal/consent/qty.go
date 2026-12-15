package consent

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Unit is the unit a quantity of hazardous waste is measured in.
//
// There are exactly two, because a manifest carries exactly two kinds of
// figure: a weight and a volume. Spent pickling acid is litres, grinding sludge
// is kilograms, and the two are never added together — a return that says
// "4.250" without saying of what is not a return.
type Unit string

const (
	// Kilograms, written kg.
	Kilograms Unit = "kg"
	// Litres, written L.
	Litres Unit = "L"
)

// Units is the fixed order units appear in, so a total set renders the same way
// every time.
func Units() []Unit { return []Unit{Kilograms, Litres} }

// ParseUnit reads a unit from a form or a hand-edited file. It refuses anything
// it does not know rather than guessing kilograms: a silently-assumed unit on a
// statutory quantity is the bug this type exists to prevent.
func ParseUnit(raw string) (Unit, error) {
	switch strings.TrimSpace(raw) {
	case "kg", "KG", "Kg", "kilogram", "kilograms":
		return Kilograms, nil
	case "L", "l", "litre", "litres", "liter", "liters":
		return Litres, nil
	}
	return "", fmt.Errorf("%q is not a unit this register keeps: use kg for kilograms or L for litres", raw)
}

// Label names the unit in words, for a heading or a worksheet.
func (u Unit) Label() string {
	switch u {
	case Kilograms:
		return "kilograms"
	case Litres:
		return "litres"
	}
	return string(u)
}

// Qty is a quantity of hazardous waste: an exact integer count of thousandths
// of its unit, together with that unit.
//
// WHY THOUSANDTHS AND WHY AN INTEGER. The quantity on a manifest is
// reconciled by a State Pollution Control Board against the treatment facility's
// own weighbridge slip and against the annual return. In binary floating point
// 0.1 + 0.2 is not 0.3, and a financial year of consignments summed as float64
// drifts — the drift lands in the annual return, under a signature. So the
// number is never a float64 at any point, not even while it is being parsed:
// ParseQty splits the typed string on the decimal point and works in integers.
//
// Thousandths of the unit means grams when the unit is kilograms and
// millilitres when it is litres — one gram and one millilitre being finer than
// any weighbridge or dip-stick an MSME will use, so nothing is rounded on the
// way in.
//
// The unit is inside the value, not beside it in a comment. Two quantities in
// different units cannot be added: Add returns an error, and every total in
// this tool is a QtySet, which keeps one running figure per unit.
type Qty struct {
	Thousandths int64 `json:"thousandths"`
	Unit        Unit  `json:"unit"`
}

// decimals is how many places a figure is accepted and printed to. Three is
// exactly one thousandth, which is the resolution of the stored value, so
// nothing is ever rounded off on the way in or out.
const decimals = 3

const thousand = 1000

// MaxThousandths caps a single consignment line at one thousand units — a
// tonne, or a kilolitre. An MSME consignment above that is a figure typed in
// the wrong unit or a stray digit, and a silent extra zero in a statutory
// return is worse than a refused form.
const MaxThousandths int64 = 1000 * thousand

// NewQty builds a quantity from a whole number of units.
func NewQty(units int64, unit Unit) Qty {
	return Qty{Thousandths: units * thousand, Unit: unit}
}

// Zero reports whether nothing was recorded. A quantity of exactly nought in a
// known unit is not zero in this sense — it is a recorded nought.
func (q Qty) Zero() bool { return q.Thousandths == 0 && q.Unit == "" }

// Decimal renders the figure with no unit, as an exact decimal string, with no
// floating point anywhere in the conversion. It is what goes in a CSV cell.
func (q Qty) Decimal() string {
	negative := q.Thousandths < 0
	n := q.Thousandths
	if negative {
		n = -n
	}
	out := strconv.FormatInt(n/thousand, 10) + "." + fmt.Sprintf("%0*d", decimals, n%thousand)
	if negative {
		out = "-" + out
	}
	return out
}

// String renders the figure with its unit, which is the only way it is ever
// shown to a person: a bare number on a statutory record is an invitation to
// read it as the other unit.
func (q Qty) String() string {
	if q.Unit == "" {
		return q.Decimal() + " (unit not recorded)"
	}
	return q.Decimal() + " " + string(q.Unit)
}

// Add returns the sum of two quantities, and refuses to add across units.
func (q Qty) Add(o Qty) (Qty, error) {
	if q.Unit != o.Unit {
		return Qty{}, fmt.Errorf("%s and %s are different units and cannot be added", q, o)
	}
	return Qty{Thousandths: q.Thousandths + o.Thousandths, Unit: q.Unit}, nil
}

// Sub returns the difference, and refuses to subtract across units.
func (q Qty) Sub(o Qty) (Qty, error) {
	if q.Unit != o.Unit {
		return Qty{}, fmt.Errorf("%s and %s are different units and cannot be subtracted", q, o)
	}
	return Qty{Thousandths: q.Thousandths - o.Thousandths, Unit: q.Unit}, nil
}

// Validate refuses a quantity that cannot be what the operator meant.
func (q Qty) Validate() error {
	if _, err := ParseUnit(string(q.Unit)); err != nil {
		return err
	}
	if q.Thousandths < 0 {
		return fmt.Errorf("a quantity cannot be negative; correct a wrong line by superseding it, not by booking %s", q)
	}
	if q.Thousandths > MaxThousandths {
		return fmt.Errorf("%s is above the %s this register accepts on one line; check whether the figure was typed in the wrong unit",
			q, Qty{Thousandths: MaxThousandths, Unit: q.Unit})
	}
	return nil
}

// ParseQty reads a quantity typed as a decimal in its unit — "1.25", "0.4",
// "12" — and converts it to exact thousandths by splitting the string on the
// decimal point. strconv.ParseFloat would be shorter and would also be the bug
// this type exists to avoid.
func ParseQty(raw string, unit Unit) (Qty, error) {
	if _, err := ParseUnit(string(unit)); err != nil {
		return Qty{}, err
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Qty{}, fmt.Errorf("a quantity in %s is needed; record a nought explicitly if that is the figure", unit.Label())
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
		return Qty{}, fmt.Errorf("%q is not a quantity in %s", raw, unit.Label())
	}
	if whole == "" {
		whole = "0" // ".5" means half a unit
	}
	if hasPoint && frac == "" {
		frac = "0" // "5." means five units
	}
	if len(frac) > decimals {
		return Qty{}, fmt.Errorf("%s %s is finer than one thousandth; this register keeps three decimal places", raw, unit)
	}
	// ParseUint, not ParseInt: the sign was taken off above, so a second one
	// here — "--2", "-+2" — is not a quantity, and ParseInt would read it as
	// one and let the two signs cancel.
	wholeN, err := strconv.ParseUint(whole, 10, 63)
	if err != nil || wholeN > 1_000_000 {
		return Qty{}, fmt.Errorf("%q is not a quantity in %s", raw, unit.Label())
	}
	var fracN uint64
	if frac != "" {
		// Pad "5" to "500" so the digits land in the right decimal places.
		padded := frac + strings.Repeat("0", decimals-len(frac))
		if fracN, err = strconv.ParseUint(padded, 10, 63); err != nil {
			return Qty{}, fmt.Errorf("%q is not a quantity in %s", raw, unit.Label())
		}
	}
	thousandths := int64(wholeN)*thousand + int64(fracN)
	if negative {
		thousandths = -thousandths
	}
	return Qty{Thousandths: thousandths, Unit: unit}, nil
}

// QtySet is a total across quantities that may be in different units: one
// running figure per unit, never one number.
//
// It is the return type of every total in this tool. A caller that wants "the
// total" has to say which unit, which is the point — "4.250" is not an answer
// to how much hazardous waste went to the facility.
type QtySet struct {
	byUnit map[Unit]int64
}

// NewQtySet starts an empty total.
func NewQtySet() *QtySet { return &QtySet{byUnit: map[Unit]int64{}} }

// Add folds a quantity in, under its own unit.
func (s *QtySet) Add(q Qty) {
	if s.byUnit == nil {
		s.byUnit = map[Unit]int64{}
	}
	if q.Unit == "" {
		return
	}
	s.byUnit[q.Unit] += q.Thousandths
}

// Sub folds a quantity out, under its own unit.
func (s *QtySet) Sub(q Qty) {
	if s.byUnit == nil {
		s.byUnit = map[Unit]int64{}
	}
	if q.Unit == "" {
		return
	}
	s.byUnit[q.Unit] -= q.Thousandths
}

// Of is the running figure for one unit, which is a recorded nought when
// nothing in that unit has been seen.
func (s QtySet) Of(unit Unit) Qty {
	if s.byUnit == nil {
		return Qty{Unit: unit}
	}
	return Qty{Thousandths: s.byUnit[unit], Unit: unit}
}

// Empty reports whether nothing at all has been folded in — which is NOT the
// same as every unit summing to nought, and the callers that report on a return
// period depend on the difference.
func (s QtySet) Empty() bool { return len(s.byUnit) == 0 }

// Lines renders the total, one line per unit that has anything in it, in the
// fixed unit order. An empty set renders as no lines at all, and the caller
// says in words that there is nothing — it never prints "0.000" for a period
// nobody recorded anything in.
func (s QtySet) Lines() []Qty {
	if len(s.byUnit) == 0 {
		return nil
	}
	out := make([]Qty, 0, len(s.byUnit))
	seen := map[Unit]bool{}
	for _, u := range Units() {
		if _, ok := s.byUnit[u]; ok {
			out = append(out, s.Of(u))
			seen[u] = true
		}
	}
	// A unit from a hand-edited file that this build does not list still shows,
	// rather than disappearing out of a total.
	extra := make([]Unit, 0)
	for u := range s.byUnit {
		if !seen[u] {
			extra = append(extra, u)
		}
	}
	sort.Slice(extra, func(i, j int) bool { return extra[i] < extra[j] })
	for _, u := range extra {
		out = append(out, s.Of(u))
	}
	return out
}

// Text renders the whole total on one line, for a table cell or a worksheet.
func (s QtySet) Text() string {
	lines := s.Lines()
	if len(lines) == 0 {
		return ""
	}
	parts := make([]string, 0, len(lines))
	for _, q := range lines {
		parts = append(parts, q.String())
	}
	return strings.Join(parts, " + ")
}

// MarshalJSON writes the set as an array of quantities, so the wire form can
// never be mistaken for a single number.
func (s QtySet) MarshalJSON() ([]byte, error) {
	lines := s.Lines()
	if lines == nil {
		lines = []Qty{}
	}
	return json.Marshal(lines)
}

// UnmarshalJSON reads that array back, so a set survives a round trip through
// the API as the set it was. An empty array is an empty set, which is not the
// same as a set holding a nought.
func (s *QtySet) UnmarshalJSON(raw []byte) error {
	var lines []Qty
	if err := json.Unmarshal(raw, &lines); err != nil {
		return fmt.Errorf("could not read a quantity total from %s", string(raw))
	}
	s.byUnit = map[Unit]int64{}
	for _, line := range lines {
		if line.Unit == "" {
			return fmt.Errorf("a quantity in a total has no unit: %s", line.Decimal())
		}
		s.byUnit[line.Unit] += line.Thousandths
	}
	return nil
}
